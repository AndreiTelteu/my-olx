import { AppService } from "../bindings/olxnative/cmd/olx-native";

/**
 * Frontend half of the crash wiring (ADR-012 G1, decided: yes).
 *
 * Uncaught page errors and unhandled promise rejections are routed into
 * the Go crash trace through the TraceNote binding, so a broken or dead
 * webview still leaves a trace in the next crash report. The trace rule
 * is plain text only: the Go side strips URLs and truncates — here we
 * additionally never send stack/file payloads that could carry URLs.
 *
 * Tracing must never break the page: every failure to reach the binding
 * is swallowed after one console line.
 */
function report(kind: string, detail: unknown): void {
  const message = `${kind}: ${typeof detail === "string" ? detail : String(detail)}`;
  try {
    void AppService.TraceNote(message);
  } catch (err) {
    console.warn("trace binding unavailable", err);
  }
}

window.addEventListener("error", (e) => {
  // Script loading failures carry URLs; the Go side strips them as well.
  report("eroare", e.message || "eveniment error fără mesaj");
});

window.addEventListener("unhandledrejection", (e) => {
  report("promisiune respinsă", e.reason);
});
