package crash

// Offline tests of the crash-report policy: the report is written with
// the panic value, the stack and the recent actions, and the process
// still exits with the panic exit code (no swallowing).

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestTraceRing(t *testing.T) {
	var tr Trace
	if got := tr.snapshot(); len(got) != 0 {
		t.Fatalf("empty trace snapshot = %v", got)
	}
	for i := 0; i < traceCapacity+5; i++ {
		tr.Note("action")
	}
	if got := tr.snapshot(); len(got) != traceCapacity {
		t.Errorf("ring must cap at %d entries: %d", traceCapacity, len(got))
	}
	tr.Note("")
	if got := tr.snapshot(); len(got) != traceCapacity {
		t.Errorf("empty notes must be ignored: %d", len(got))
	}
	// nil trace is a no-op.
	var nilTrace *Trace
	nilTrace.Note("nothing")
	if got := nilTrace.snapshot(); got != nil {
		t.Errorf("nil trace snapshot = %v", got)
	}
}

func TestTraceOrderOldestFirst(t *testing.T) {
	var tr Trace
	for i := 0; i < traceCapacity; i++ {
		tr.Note(string(rune('a' + i)))
	}
	tr.Note("newest")
	got := tr.snapshot()
	if got[0] != "b" || got[len(got)-1] != "newest" {
		t.Errorf("snapshot order wrong: first=%q last=%q", got[0], got[len(got)-1])
	}
}

// TestGuardWritesReportAndRepanics pins the main-goroutine policy:
// Guard writes the crash file, then re-panics so the Go runtime still
// prints the panic and exits with the panic exit code. Nothing is
// swallowed.
func TestGuardWritesReportAndRepanics(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(dir, "0.0-test", "hotfix")
	r.Note("gesture: middle-click row 0")
	r.Note("open listing in new tab (background)")

	recovered := func() (rec any) {
		defer func() { rec = recover() }() // test harness: catch the re-panic
		defer r.Guard()
		panic("boom: strip index out of range")
	}()
	if recovered != "boom: strip index out of range" {
		t.Fatalf("Guard must re-panic with the original value, recovered=%v", recovered)
	}

	entries, err := os.ReadDir(filepath.Join(dir, "crash"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("exactly one crash report expected: %v %v", entries, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "crash", entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	report := string(b)
	for _, want := range []string{
		"OLX Native crash report",
		"version=0.0-test stage=hotfix",
		"panic=boom: strip index out of range",
		"gesture: middle-click row 0",
		"open listing in new tab (background)",
		"--- stack ---",
		"--- all goroutines ---",
		"olxnative/internal/crash",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q:\n%s", want, report)
		}
	}
	if !strings.Contains(entries[0].Name(), "crash-") {
		t.Errorf("report file must be timestamped: %s", entries[0].Name())
	}
}

// TestGuardNoPanicIsNoop: Guard without a panic writes nothing.
func TestGuardNoPanicIsNoop(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(dir, "v", "s")
	func() { defer r.Guard() }()
	if _, err := os.Stat(filepath.Join(dir, "crash")); !os.IsNotExist(err) {
		t.Error("no crash dir must exist without a panic")
	}
}

// TestGoReportsAndExits pins the worker-goroutine policy: a panicking
// worker writes the report and the process exits with the panic exit
// code (2) — the same outcome an unwrapped goroutine panic already
// has, minus the report.
func TestGoReportsAndExits(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(dir, "v", "s")
	r.Note("bounds-watcher started")

	exitCh := make(chan int, 1)
	savedExit, savedNow := exit, now
	defer func() { exit, now = savedExit, savedNow }()
	exit = func(code int) { exitCh <- code }
	now = func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }

	r.Go("worker-test", func() {
		panic("worker boom")
	})
	// exit runs only after the report was written inside the same
	// deferred recover, so receiving here means the report exists.
	if code := <-exitCh; code != 2 {
		t.Fatalf("worker panic must exit with the panic exit code 2: %d", code)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "crash", "crash-20261202-100000*.log"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("one timestamped report expected: %v %v", matches, err)
	}
	b, _ := os.ReadFile(matches[0])
	if !strings.Contains(string(b), "panic=worker boom") || !strings.Contains(string(b), "bounds-watcher started") {
		t.Errorf("report incomplete:\n%s", b)
	}
}

// TestGoWithoutReporterIsPlainGoroutine: an empty data dir disables
// writing but the panic still exits the process.
func TestGoWithoutReporterWritesNothing(t *testing.T) {
	r := NewReporter("", "v", "s") // no data dir: reports disabled
	exitCh := make(chan int, 1)
	savedExit := exit
	defer func() { exit = savedExit }()
	exit = func(code int) { exitCh <- code }

	r.Go("worker", func() {
		panic("x")
	})
	if code := <-exitCh; code != 2 {
		t.Fatalf("exit policy must hold even without a report location: %d", code)
	}
}

// TestWriteFailureNeverMasksPanic: an unwritable crash dir must not
// panic inside the reporter (the original panic must stay the cause).
func TestWriteFailureNeverMasksPanic(t *testing.T) {
	// A file where the crash directory should be forces MkdirAll to fail.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "crash")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewReporter(dir, "v", "s")

	recovered := func() (rec any) {
		defer func() { rec = recover() }()
		defer r.Guard()
		panic("original")
	}()
	if recovered != "original" {
		t.Fatalf("the original panic must survive a broken reporter: %v", recovered)
	}
}

// TestReportFileNameShape pins the timestamped-name format used in the
// README documentation.
func TestReportFileNameShape(t *testing.T) {
	re := regexp.MustCompile(`^crash-\d{8}-\d{6}\.\d{3}\.log$`)
	dir := t.TempDir()
	r := NewReporter(dir, "v", "s")
	func() {
		defer func() { _ = recover() }()
		defer r.Guard()
		panic("shape")
	}()
	entries, _ := os.ReadDir(filepath.Join(dir, "crash"))
	if len(entries) != 1 || !re.MatchString(entries[0].Name()) {
		t.Errorf("unexpected report name(s): %v", entries)
	}
}

// TestReporterImplementsUIActionTracer pins the internal/ui wiring seam.
func TestReporterImplementsUIActionTracer(t *testing.T) {
	// Avoid an import cycle: assert the method set shape.
	r := NewReporter(t.TempDir(), "v", "s")
	m, ok := reflect.TypeOf(r).MethodByName("Note")
	if !ok || m.Type.NumIn() != 2 {
		t.Fatalf("Reporter.Note must take exactly one string argument: %v", m)
	}
}
