// Package crash writes honest crash reports before a panic takes the
// process down.
//
// The application runs as a windowed executable: an unrecovered Go
// panic prints to stderr that nobody captures and the runtime exits
// with code 2, which Windows records as a normal exit (no WER entry).
// The report below is the only trace the user can send back.
//
// Policy (no band-aids, no swallowing):
//
//   - Guard is deferred on the main goroutine (startup, the Wails
//     application run and the final save happen there). On a panic it
//     writes the crash file and then re-panics, so the Go runtime
//     still prints the panic and exits with the panic exit code (2).
//     Nothing continues.
//   - Go wraps worker-goroutine bodies: a panic there writes the crash
//     file and exits the process with code 2 — the same outcome an
//     unrecovered goroutine panic already has, minus the report.
//   - The report itself must never crash: writing is wrapped in its
//     own recovery with a plain fallback attempt.
//
// The report contains the panic value, the full goroutine dump and the
// last user-visible actions recorded through Note (plain text only:
// gestures and tab operations — never fetched URLs, never credentials).
package crash

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// traceCapacity bounds the recent-actions ring buffer.
const traceCapacity = 32

// exitCode is the exit code the Go runtime uses for an unrecovered
// panic; reusing it keeps the crash exit status honest.
const exitCode = 2

// exit is swappable for tests (a real os.Exit in a test kills the test
// binary).
var exit = os.Exit

// now is swappable for tests.
var now = time.Now

// Trace is the bounded ring of recent actions for one process run.
// Safe for concurrent use; a nil *Trace is a valid no-op.
type Trace struct {
	mu      sync.Mutex
	entries [traceCapacity]string
	next    int
	wrap    bool
}

// Note records one action. Empty strings are ignored.
func (t *Trace) Note(action string) {
	if t == nil || action == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries[t.next] = action
	t.next++
	if t.next >= traceCapacity {
		t.next = 0
		t.wrap = true
	}
}

// snapshot returns the recorded actions, oldest first.
func (t *Trace) snapshot() []string {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	if t.wrap {
		out = append(out, t.entries[t.next:]...)
	}
	out = append(out, t.entries[:t.next]...)
	return out
}

// Reporter owns the crash report of one application run: the recent
// actions trace and the crash directory. Create it once at startup
// (internal/app), defer Guard on the main goroutine and route worker
// goroutines through Go.
type Reporter struct {
	// dataDir is the application data directory; reports go into its
	// crash subdirectory. "" (unresolvable at startup) disables writing.
	dataDir string
	// version/stage identify the build in the report header.
	version string
	stage   string

	trace Trace
}

// NewReporter creates the run's reporter. dir is the application data
// directory (empty disables file writing; the re-panic/exit policy of
// Guard/Go still applies).
func NewReporter(dir, version, stage string) *Reporter {
	return &Reporter{dataDir: dir, version: version, stage: stage}
}

// Note records one recent action for the next crash report.
func (r *Reporter) Note(action string) { r.trace.Note(action) }

// Guard is deferred on the main goroutine. On a panic it writes the
// crash report and re-panics so the Go runtime prints the panic and
// exits with the panic exit code. It never swallows.
func (r *Reporter) Guard() {
	rec := recover()
	if rec == nil {
		return
	}
	r.write("main", rec, debug.Stack())
	panic(rec)
}

// Go runs fn in a new goroutine. A panic there writes the crash report
// and exits the process with the panic exit code — the same outcome an
// unwrapped goroutine panic already has, minus the report.
func (r *Reporter) Go(name string, fn func()) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				r.write(name, rec, debug.Stack())
				exit(exitCode)
			}
		}()
		fn()
	}()
}

// write renders one crash report to <dataDir>/crash/. Failures inside
// the reporter itself must never take priority over the original
// panic, so the whole write is recovered with a plain fallback.
func (r *Reporter) write(origin string, rec any, stack []byte) {
	defer func() {
		_ = recover() // the report must never mask the original panic
	}()
	if r == nil || r.dataDir == "" {
		return
	}
	dir := filepath.Join(r.dataDir, "crash")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := "crash-" + now().Format("20060102-150405.000") + ".log"
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return
	}
	defer f.Close()

	fmt.Fprintf(f, "My OLX crash report\n")
	fmt.Fprintf(f, "version=%s stage=%s go=%s os=%s arch=%s\n",
		r.version, r.stage, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(f, "time=%s origin=%s\n", now().Format(time.RFC3339Nano), origin)
	fmt.Fprintf(f, "panic=%v\n", rec)

	if actions := r.trace.snapshot(); len(actions) > 0 {
		fmt.Fprintf(f, "\n--- last actions (oldest first) ---\n")
		for _, a := range actions {
			fmt.Fprintln(f, a)
		}
	}
	fmt.Fprintf(f, "\n--- stack ---\n")
	f.Write(stack)
	// All goroutines: a worker panic or a deadlocked UI thread is only
	// visible here. This never fails hard; errors are ignored on
	// purpose (the report is best effort by design).
	f.WriteString("\n--- all goroutines ---\n")
	buf := make([]byte, 1<<20)
	f.Write(buf[:runtime.Stack(buf, true)])
}
