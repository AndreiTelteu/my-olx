# Stage 6 — performance & packaging findings

Date: 2026-11-29. Machine: AMD Ryzen 9 7950X3D, AMD Radeon RX 7900 XTX
(Vulkan driver 26.10.1.261008), Windows 11, Go 1.26.6, CGO_ENABLED=0.
All measurements are single-machine observations, recorded honestly as
such; the numbers below are order-of-magnitude anchors, not lab
benchmarks.

## 1. The "gg: falling back to CPU rendering" messages — root cause

The stage-5 smoke log showed repeated lines:

```
desktop: FlushGPUWithView boundary 1: gg: falling back to CPU rendering
```

Investigation (sources: gogpu/ui v0.1.55 `desktop/desktop.go`
flushBoundaryToTexture; gg v0.52.6 `context.go` FlushGPUWithView,
`ensureGPUCtx`; gg v0.52.6 `gpu/gpu.go`):

- The message is `gg.ErrFallbackToCPU` returned by
  `FlushGPUWithView`. That happens when the gg `Context` has **no
  per-context GPU ops and no global accelerator registered**
  (`ensureGPUCtx` needs `Accelerator()` non-nil; it is registered only
  by the blank import of `github.com/gogpu/gg/gpu`).
- gogpu/ui's own examples and `desktop/doc.go` document the requirement
  ("If github.com/gogpu/gg/gpu is imported via blank import, GPU SDF
  acceleration is active").
- **OLX Native never imported it.** Consequence: with a perfectly
  capable GPU selected (the log showed the Vulkan adapter picking the
  RX 7900 XTX), the whole UI was still rasterized on the CPU — not a
  per-operation fallback, the entire rendering path.
- Fix: blank import `_ "github.com/gogpu/gg/gpu"` in
  `cmd/olx-native/main.go` (one line, no new module — gg v0.52.6 was
  already pinned via gogpu/ui).

Measured effect (first ~8 s of a live run, restored search tab, cached
page, identical conditions):

| build | CPU-seconds (first 8 s) | fallback lines |
|-------|------------------------:|---------------:|
| before (CPU rendering) | 0.33 | 9 |
| after (GPU accelerator) | 0.20 | 0 |

Idle behavior is unchanged and good: both builds settle at ~0 CPU when
idle (framework-managed frame skip). The saving grows with rendering
activity; the startup phase alone shows a ~40% reduction. Log noise
(9 warning lines per session) is gone.

## 2. Trigger conditions of CPU rendering (current, after the fix)

CPU rendering is now intentional in exactly these conditions:

1. **No Vulkan/DX12 device available** (or GPU init fails): the gg/gpu
   accelerator silently skips registration and rendering falls back to
   CPU (documented in gg `gpu/gpu.go`; "silently skipped", no error
   spam).
2. **`GOGPU_GRAPHICS_API=software`** is set: gogpu forces the software
   adapter. Verified on the produced binary: adapter selected = "Software
   Renderer", backend=Empty, type=CPU, app fully functional, no
   fallback warnings (CPU *is* the intended path).

Guidance documented for users in README ("Limitări cunoscute"):
`GOGPU_GRAPHICS_API=dx12` (or `vulkan`) forces a preferred backend;
`software` is the honest plan B. If "gg: falling back to CPU rendering"
reappears on a capable machine, it is a packaging regression (the
`gg/gpu` import was dropped from the build) or a genuine GPU-init
failure, not a per-draw quirk.

Software rendering measured (same 8 s probe): 2.78 CPU-seconds (~14×
the GPU path) with a smaller working set (145 MB vs 290 MB — GPU
pipelines/textures add memory).

## 3. Memory with images enabled (realistic result page)

Live run: restored tab with a real search ("bicicleta"), the app
fetched the real results page and its thumbnails (5 CDN images cached
on disk, ~32 KB — the live page's cards carry small CDN variants).

- Working set ~294 MB, private ~560 MB, flat over 60 s (12 samples,
  zero drift) — no growth, no leak signal.
- The private number is dominated by the Go runtime heap target plus
  wgpu/graphics reserved pools; it is stable and does not scale with
  runtime duration.

## 4. Offline benchmarks (pure parts, `go test -bench`)

Added: `internal/imgcache/bench_test.go`,
`internal/olx/parser/bench_test.go` (all offline, no network).

| benchmark | result (this machine) |
|-----------|----------------------:|
| ParseSearchGolden (312 KB real page) | ~4.7 ms, 66.7 MB/s, 3.28 MB allocs, 45k allocs/op |
| ParseFiltersGolden (same page) | ~4.2 ms, 74.3 MB/s |
| DecodeJPEG (~50 KB) | ~2.4 ms, 632 KB allocs, 9 allocs/op |
| ScaleFitThumb (512² → 192×112 cover, CatmullRom) | ~3.3 ms |
| ScaleFitGallery (1024² → 720×450 contain) | ~20 ms |
| DiskWriteBurst (40 writes + maintenance) | ~70 ms total (~1.8 ms/write) |
| DiskCleanupScan (one full scan, 40 files) | ~0.11 ms |

Reading:

- The whole parse of a real results page costs ~5 ms on a worker
  goroutine — negligible before any UI thread involvement. Not a
  hotspot; no changes made.
- The per-image worker job is dominated by decode+scale (5–6 ms for
  thumbnails, ~22 ms for gallery variants), all off the UI thread with
  a bounded pool of 4. A page of ~40 thumbnails ≈ 230 ms of worker CPU
  spread over 4 workers ≈ ~60 ms wall — imperceptible next to network
  latency. The CatmullRom filter is the most expensive part of the
  scale; we keep it (thumbnail quality) because it is off-frame and the
  measured cost is not a bottleneck — changing it for speed alone would
  be a speculative optimization.
- The disk-cap maintenance after every single write was O(n) per write
  (a full directory scan), i.e. O(n²) per burst of n writes. Measured
  per-scan cost at 40 files: 0.11 ms — small today, but it grows linearly
  toward the 128 MB cap (≈1,300 files ⇒ ~3.5 ms per scan ⇒ ~140 ms of
  pure maintenance per page burst). **Fix applied:** the full scan now
  runs every 24th write (bounded overshoot of the cap by at most 24
  files); the startup cleanup still runs unconditionally.

## 5. Repaint-storm audit

- `listview` caches visible item widgets between frames (gogpu/ui
  v0.1.55 `core/listview/cache.go`); rows are rebuilt only when the
  visible range changes, not per frame. Image requests are deduplicated
  by URL+box (memory LRU hit = one map lookup + one pump closure per
  re-armed row). No per-frame widget churn found in our row builder.
- `pageView.onScrollChanged` publishes the tab mirror on every scroll
  event. Measured cost per publish is a small snapshot allocation over
  1–3 tabs; left as-is (throttling it would risk a stale mirror at the
  exit save for a real, if small, fidelity trade — judged not worth it
  without evidence of a real cost).

## 6. Packaging outcome

- `scripts/build.ps1` (PowerShell, no Make): runs gofmt/vet/test gates,
  then `go build -trimpath -ldflags "-X olxnative/internal/app.Version=<v> -s -w"`
  into `bin/olx-native.exe`, `CGO_ENABLED=0` enforced; `olx-native.exe
  -version` prints the stamped version (feeds the honest User-Agent and
  the startup log line too).
- Smoke on the produced exe (0.6.0-stage6): launch → restore seeded
  workspace (tab, exact query, title) → WM_CLOSE → `workspace saved
  tabs=3` → document round-trips; corrupt document → backup
  `workspace.json.corrupt-1795959598.json` (clean name, no
  "corrupt-corrupt") → defaults → clean save; `GOGPU_GRAPHICS_API=software`
  launch works.
- Windows exe icon (Explorer): **not possible honestly with gogpu
  v0.54.1** — `Config.WithIcon` is a no-op on Windows by design (gogpu
  CHANGELOG: icons come from app resources on Windows/macOS), and the
  Win32 window class is registered with no icon. A real exe icon
  requires PE resource embedding (RT_GROUP_ICON via a `.syso`), i.e. a
  resource-compiler dependency (rsrc / goversioninfo) or a hand-rolled
  COFF writer. Per AGENTS.md ("no new dependencies unless justified")
  this is documented, not faked; escalated as a manager decision.
- Installer: skipped (documented) — a portable single exe needs no
  registry, services, or admin rights; an installer only makes sense
  for a wider distribution and is recorded as a manager decision.

## 7. What was verified vs what remains

Verified on this machine (automated or real-exe smoke):
GPU accelerator active (messages gone), software renderer launch,
corrupt recovery with clean backup naming, launch/restore/save cycle on
the produced exe, offline gates green.

Remaining manual/residual (listed honestly in ROADMAP): physical
launch on a genuinely clean machine (no Go) and Authenticode signing
(needs a certificate).
