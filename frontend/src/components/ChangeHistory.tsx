import { For, Show, onCleanup, onMount } from "solid-js";
import { Portal } from "solid-js/web";
import Icon from "./icons";
import { ChangeField, type ChangeGroup } from "../../bindings/olxnative/internal/appcore/models";

/**
 * The ad change-history popup of the listing detail, opened from the
 * provenance line ("Anunț kZiyu · din cache, preluat la …"). One glass
 * dialog, same shape as the seller-reviews popup, listing the locally
 * recorded change groups newest first: one group per observation moment
 * that changed something, with one row per changed field.
 *
 * Honesty rules (AGENTS.md): every row comes from the app's own
 * snapshot history (no network); the moment is when the app observed
 * the new state, and the popup says so; an ad without recorded history
 * never opens this popup at all (the link only renders with groups).
 */

const whenFmt = new Intl.DateTimeFormat("ro-RO", {
  day: "2-digit",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});

const fieldLabel: Record<string, string> = {
  [ChangeField.FieldPrice]: "Preț",
  [ChangeField.FieldTitle]: "Titlu",
  [ChangeField.FieldDescription]: "Descriere",
};

// --- word-by-word diff -------------------------------------------------------

interface DiffSeg {
  op: "eq" | "del" | "add";
  text: string;
}

interface Tok {
  // key is the word itself (no surrounding whitespace): only a whole,
  // identical word can anchor the diff — spaces, commas, periods,
  // newlines never split a group of changed words.
  key: string;
  // text is the word plus the whitespace glued after it, so the plain
  // text keeps its spacing and the groups absorb any separators.
  text: string;
}

const wordRe = /\S+\s*/g;
const trailRe = /\s*$/;

function wordToks(s: string): { lead: string; toks: Tok[] } {
  const lead = s.match(/^\s+/)?.[0] ?? "";
  const toks: Tok[] = [];
  for (const m of s.slice(lead.length).matchAll(wordRe)) {
    toks.push({ key: m[0].replace(trailRe, ""), text: m[0] });
  }
  return { lead, toks };
}

/** LCS diff at word level only: consecutive changed words merge into
 *  one colored group each, whatever separators (space, comma, period,
 *  newline) sit between them, until the next fully common word. */
function diffWords(oldText: string, newText: string): DiffSeg[] {
  const a = wordToks(oldText).toks;
  const b = wordToks(newText).toks;
  const n = a.length;
  const m = b.length;
  // Safety valve for pathological descriptions: past this size the DP
  // table would be huge; showing both full texts still tells the truth.
  if (n * m > 4_000_000) {
    const segs: DiffSeg[] = [];
    if (oldText) segs.push({ op: "del", text: oldText });
    if (newText) segs.push({ op: "add", text: newText });
    return segs;
  }

  // dp[i][j] = LCS length of a[i:], b[j:]
  const w = m + 1;
  const dp = new Uint16Array((n + 1) * w);
  for (let i = n - 1; i >= 0; i--) {
    const row = i * w;
    const below = (i + 1) * w;
    for (let j = m - 1; j >= 0; j--) {
      dp[row + j] = a[i].key === b[j].key ? dp[below + j + 1] + 1 : Math.max(dp[below + j], dp[row + j + 1]);
    }
  }

  const segs: DiffSeg[] = [];
  const push = (op: DiffSeg["op"], text: string) => {
    const prev = segs[segs.length - 1];
    if (prev && prev.op === op) prev.text += text;
    else segs.push({ op, text });
  };
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (a[i].key === b[j].key) {
      push("eq", a[i].text);
      // The new side may carry trailing whitespace the old side didn't
      // (e.g. a word that gained a trailing newline): keep it plain.
      const at = trailRe.exec(a[i].text)?.[0] ?? "";
      const bt = trailRe.exec(b[j].text)?.[0] ?? "";
      if (bt.length > at.length && bt.startsWith(at)) push("eq", bt.slice(at.length));
      i++;
      j++;
    } else if (dp[(i + 1) * w + j] >= dp[i * w + j + 1]) {
      push("del", a[i].text);
      i++;
    } else {
      push("add", b[j].text);
      j++;
    }
  }
  while (i < n) push("del", a[i++].text);
  while (j < m) push("add", b[j++].text);
  return segs;
}

// Colored groups must look like word groups: whitespace glued to the
// edges of a del/add run stays plain text.
function normalize(segs: DiffSeg[]): DiffSeg[] {
  const out: DiffSeg[] = [];
  const plain = (text: string) => {
    if (text) out.push({ op: "eq", text });
  };
  for (const s of segs) {
    if (s.op === "eq") {
      plain(s.text);
      continue;
    }
    const lead = s.text.match(/^\s+/)?.[0] ?? "";
    const trail = s.text.match(/\s+$/)?.[0] ?? "";
    const core = s.text.slice(lead.length, s.text.length - trail.length);
    plain(lead);
    if (core) out.push({ op: s.op, text: core });
    plain(trail);
  }
  return out;
}

/** One old→new text pair rendered as an inline word diff. */
function DiffText(props: { oldValue: string; newValue: string }) {
  const segs = () => normalize(diffWords(props.oldValue, props.newValue));
  return (
    <span class="chg-text">
      <For each={segs()}>
        {(s) => (
          <Show when={s.op !== "eq"} fallback={s.text}>
            <span class={s.op === "del" ? "diff-del" : "diff-add"}>{s.text}</span>
          </Show>
        )}
      </For>
    </span>
  );
}

/** One changed-field row: the price reads old → new with a colored
 *  diagonal arrow; title and description render the word diff. */
function ChangeRow(props: { ch: ChangeGroup["changes"] extends (infer T)[] | null ? T : never }) {
  const c = () => props.ch;
  return (
    <div class="chg-row">
      <span class="chg-field">{fieldLabel[c().field] ?? c().field}</span>
      <Show
        when={c().field === ChangeField.FieldPrice}
        fallback={<DiffText oldValue={c().oldValue} newValue={c().newValue} />}
      >
        <span class="chg-price-old">{c().oldValue || "—"}</span>
        {/* Arrow only when both numeric prices exist and differ; buyers'
            colors: the price dropping is the good direction. */}
        <Show
          when={(() => {
            const o = c().oldPrice ?? 0;
            const n = c().newPrice ?? 0;
            if (o <= 0 || n <= 0 || o === n) return null;
            return n > o ? "chg-trend chg-trend-up" : "chg-trend chg-trend-down";
          })()}
        >
          {(cls) => <Icon name="trend" size={16} class={cls()} />}
        </Show>
        <span class="chg-price-new">{c().newValue || "—"}</span>
      </Show>
    </div>
  );
}

export default function ChangeHistoryPopup(props: { label: string; groups: ChangeGroup[]; onClose: () => void }) {
  // Newest observation first, like a log.
  const groups = () => [...props.groups].reverse();

  let ref: HTMLDivElement | undefined;
  onMount(() => {
    ref?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") props.onClose();
    };
    window.addEventListener("keydown", onKey);
    onCleanup(() => window.removeEventListener("keydown", onKey));
  });

  return (
    <Portal>
      <div class="popup-scrim" onClick={() => props.onClose()}>
        <div
          ref={(el) => (ref = el)}
          class="reviews-popup history-popup glass"
          role="dialog"
          aria-modal="true"
          aria-label={`Istoricul modificărilor anunțului ${props.label}`}
          tabIndex={-1}
          onClick={(e) => e.stopPropagation()}
        >
          <header class="reviews-head">
            <div>
              <h2>Istoric modificări — {props.label}</h2>
              <p class="reviews-sub">
                Aplicația memorează local stările anunțurilor din favorite, de fiecare dată când le
                re-verifică. Fiecare grup arată ce s-a schimbat la momentul observării — nu momentul în
                care OLX a aplicat schimbarea.
              </p>
            </div>
            <button type="button" class="reviews-close" aria-label="Închide" onClick={() => props.onClose()}>
              <Icon name="close" size={16} />
            </button>
          </header>

          <div class="reviews-list">
            <For each={groups()}>
              {(g) => (
                <article class="chg-group">
                  <header class="chg-when">
                    <time dateTime={g.at}>{whenFmt.format(new Date(g.at))}</time>
                  </header>
                  <For each={g.changes ?? []}>{(c) => <ChangeRow ch={c} />}</For>
                </article>
              )}
            </For>
          </div>
        </div>
      </div>
    </Portal>
  );
}
