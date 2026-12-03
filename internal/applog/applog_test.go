package applog

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/appdir"
	"github.com/istoo/owl/internal/testenv"
)

const (
	// crashChild starts this test binary as the app whose crash is replayed.
	crashChild = "OWL_APPLOG_CRASH_CHILD"
	// crashKey is a key redact's API_KEY rule masks: what a panic's value
	// may carry and the crash file holds as written.
	crashKey = "sk-ant-api03-abcdefghijklmnopqrstuv"
)

func TestMain(m *testing.M) {
	switch os.Getenv(crashChild) {
	case "":
		os.Exit(testenv.RunIn(m, nil))
	case "app":
		// The test binary started again by TestCrashFileIsReplayedMasked,
		// in its sandbox: the app that crashes before the next start.
		if os.Getenv(testenv.Marker) == "" {
			os.Exit(2)
		}
		if _, err := Start("0.1.test", "crash child"); err != nil {
			os.Exit(3)
		}
	case "serve":
		// `owl serve` crash child: stderr is the pipe this test's parent
		// reads, as a file stderr is redirected into, and QuietStderr keeps
		// the runtime's copy out of it.
		if os.Getenv(testenv.Marker) == "" {
			os.Exit(2)
		}
		stderr, _ := QuietStderr()
		UseLog(stderr)
		if _, err := StartCrash(ServeCrashName, Scrubbed(stderr)); err != nil {
			os.Exit(3)
		}
	default:
		os.Exit(2)
	}
	panic("token " + crashKey)
}

// opened is openOld for a test, closed with the runtime's copy of it let go
// after the test: Windows removes no folder with a file open in it.
func opened(t *testing.T, path string, limit int64) *file {
	t.Helper()
	w, err := openOld(path, Name, OldName, limit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		w.Close()
	})
	return w
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What the app logs goes to app.log in the system's logs folder, as well
// as to stderr: the app opened from the Finder had no terminal, and a
// user asked for its log had none (rayem1w on X).
func TestStartWritesTheLog(t *testing.T) {
	t.Cleanup(Stop)
	path, err := Start("0.1.test", "app")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(appdir.Logs(), Name); path != want || Current() != want {
		t.Fatalf("Start wrote %q (Current %q), want %q", path, Current(), want)
	}
	log.Println("gateway: a line the app logged")
	got := read(t, path)
	for _, want := range []string{"owl 0.1.test started (app, pid", "this log: " + path, "gateway: a line the app logged"} {
		if !strings.Contains(got, want) {
			t.Errorf("the log has no %q:\n%s", want, got)
		}
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if os.PathSeparator == '/' && fi.Mode().Perm() != 0o600 {
		t.Errorf("the log is %v, want 0600: it is the user's alone", fi.Mode().Perm())
	}

	// a second Start (the app opened again in this process) goes on in the
	// same file
	if _, err := Start("0.1.test", "panel"); err != nil {
		t.Fatal(err)
	}
	log.Println("after the second start")
	if got := read(t, path); !strings.Contains(got, "gateway: a line the app logged") || !strings.Contains(got, "after the second start") {
		t.Errorf("the second start lost a line:\n%s", got)
	}

	Stop()
	log.Println("after Stop")
	if Current() != "" || strings.Contains(read(t, path), "after Stop") {
		t.Errorf("after Stop the log is still written (Current %q)", Current())
	}
}

// The log goes to stderr as well, as before, with what looks like a key
// masked there too: stderr is a terminal, a file or journald, not only the
// app's own file. A stderr that fails (the app opened from Explorer
// has none) never keeps a line from the file.
func TestStderrToo(t *testing.T) {
	dir := t.TempDir()
	w := opened(t, filepath.Join(dir, Name), Limit)
	var errOut bytes.Buffer
	l := log.New(io.MultiWriter(quiet{Scrubbed(&errOut)}, w), "", 0)
	l.Println("both", "Authorization: Bearer abcdefghijklmnop1234")
	l2 := log.New(io.MultiWriter(quiet{Scrubbed(failing{})}, w), "", 0)
	l2.Println("stderr gone")
	if got := errOut.String(); !strings.Contains(got, "both") || strings.Contains(got, "abcdefghijklmnop1234") {
		t.Errorf("stderr got %q, want the line with its token masked", got)
	}
	if got := read(t, filepath.Join(dir, Name)); !strings.Contains(got, "both") || !strings.Contains(got, "stderr gone") || strings.Contains(got, "abcdefghijklmnop1234") {
		t.Errorf("the file got %q", got)
	}
}

// TestScrubbedWritesWholeLines: a token split between two writes is
// masked once its line is whole, and a write holding several lines masks
// each of them.
func TestScrubbedWritesWholeLines(t *testing.T) {
	var out bytes.Buffer
	w := Scrubbed(&out)
	if _, err := w.Write([]byte("first: sk-ant-api03-abcd")); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("a line without its newline was written already: %q", out.String())
	}
	if _, err := w.Write([]byte("efghijklmnopqrstuv\nsecond: clean\n")); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Contains(got, "abcdefghijklmnopqrstuv") {
		t.Errorf("a token split across writes was not masked: %q", got)
	}
	if !strings.Contains(got, "second: clean") {
		t.Errorf("the second line is missing: %q", got)
	}
	if n := strings.Count(got, "\n"); n != 2 {
		t.Errorf("wrote %d lines, want 2: %q", n, got)
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, os.ErrClosed }

// At its limit the log becomes app.old.log, over the one before, and a
// new one starts: two files at most, each about the limit.
func TestRotates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Name)
	w := opened(t, path, 100)
	line := strings.Repeat("x", 39) + "\n" // 40 bytes
	for i := 0; i < 10; i++ {
		if n, err := w.Write([]byte(line)); err != nil || n != len(line) {
			t.Fatalf("write %d: %d, %v", i, n, err)
		}
	}
	for _, p := range []string{path, filepath.Join(dir, OldName)} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(p), err)
		}
		if fi.Size() > 100 || fi.Size() == 0 {
			t.Errorf("%s is %d bytes, want 1..100", filepath.Base(p), fi.Size())
		}
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 {
		t.Errorf("the folder has %d files, want 2", len(ents))
	}
}

// Another owl that rotated the log already (an update's new process
// beside the old) leaves this one to open the new file, not to rotate it
// again over the old one.
func TestRotatedByAnother(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("Windows moves no file another process has open")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, Name)
	w := opened(t, path, 100)
	w.Write([]byte(strings.Repeat("a", 80) + "\n"))
	// the other process: closes nothing of ours, moves the file and starts
	// its own
	if err := os.Rename(path, filepath.Join(dir, OldName)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(strings.Repeat("b", 40) + "\n"))
	if got := read(t, filepath.Join(dir, OldName)); strings.Contains(got, "other") || strings.Contains(got, "b") {
		t.Errorf("app.old.log was rotated over: %q", got)
	}
	if got := read(t, path); !strings.HasPrefix(got, "other\n") || !strings.Contains(got, "bbbb") {
		t.Errorf("app.log %q, want the other's line, then ours", got)
	}
}

// What looks like a key or token is masked in the log, its first
// characters kept; the rest of the line is as written.
func TestScrub(t *testing.T) {
	for in, want := range map[string]string{
		"Authorization: Bearer abcdefghijklmnop1234":                                  "Authorization: [REDACTED:SECRET]",
		"GET https://x.example/v1/models?key=AIzaSyAbc123&alt=sse":                    "GET https://x.example/v1/models?key=[REDACTED:SECRET]",
		"refresh https://auth.example/t?refresh_token=rt.abcdef done":                 "refresh https://auth.example/t?refresh_token=[REDACTED:SECRET] done",
		"upstream said: invalid key sk-ant-api03-abcdefghijklmnopqrstuv":              "upstream said: invalid key [REDACTED:API_KEY]",
		"key sk-proj-abcdefghijklmnopqrstuvwx refused":                                "key [REDACTED:API_KEY] refused",
		"google AIzaSyA1234567890abcdefghijklmnopq":                                   "google [REDACTED:API_KEY]",
		"github gho_abcdefghijklmnopqrstuvwxyz0123 expired":                           "github [REDACTED:API_KEY] expired",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N": "jwt [REDACTED:TOKEN]",
		"gateway: claude/claude-sonnet-4-5 200 in 1.2s (codex, 3 tries)":              "gateway: claude/claude-sonnet-4-5 200 in 1.2s (codex, 3 tries)",
		"provider: sk-short is not a key":                                             "provider: sk-short is not a key",
	} {
		if got := string(scrub([]byte(in))); got != want {
			t.Errorf("scrub(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCrashFileIsReplayedMasked: the runtime writes a panic's trace to
// crash.log with the app's code no longer running, so the key in its value
// is there as written; the next start adds it to app.log with each line
// masked and removes it. The app's own log never holds the raw trace, and
// neither does stderr, which a launch agent or a redirection can make a
// file.
func TestCrashFileIsReplayedMasked(t *testing.T) {
	t.Cleanup(func() { _ = os.RemoveAll(CrashPath()) })
	t.Cleanup(Stop)
	_ = os.Remove(CrashPath())
	_ = os.Remove(Path())

	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), crashChild+"=app")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("the crashing child ended with %v, want a panic's exit 2", err)
	}
	if exit.ExitCode() != 2 {
		t.Fatalf("the crashing child exited %d, want 2 (its output: %s)", exit.ExitCode(), out)
	}

	raw := read(t, CrashPath())
	if !strings.Contains(raw, crashKey) {
		t.Fatalf("crash.log doesn't hold the panic's value as written:\n%s", raw)
	}
	if !strings.Contains(raw, "panic: token "+crashKey) {
		t.Errorf("crash.log isn't the panic's trace:\n%s", raw)
	}
	if fi, err := os.Stat(CrashPath()); err != nil {
		t.Fatal(err)
	} else if os.PathSeparator == '/' && fi.Mode().Perm() != 0o600 {
		t.Errorf("crash.log is %v, want 0600: it is the user's alone", fi.Mode().Perm())
	}
	if got := read(t, Path()); strings.Contains(got, crashKey) || strings.Contains(got, "panic:") {
		t.Errorf("app.log holds the crash before it was replayed: %q", got)
	}

	// the next start
	if _, err := Start("0.1.test", "next"); err != nil {
		t.Fatal(err)
	}
	log.Println("after the replay")
	got := read(t, Path())
	if strings.Contains(got, crashKey) {
		t.Errorf("app.log holds the key after the replay:\n%s", got)
	}
	for _, want := range []string{"the previous run crashed; its trace, masked:", "[REDACTED:API_KEY]", "after the replay"} {
		if !strings.Contains(got, want) {
			t.Errorf("app.log has no %q:\n%s", want, got)
		}
	}
	// the old trace is gone; the file that is here is the empty one this
	// run's own crash would go in
	if fi, err := os.Stat(CrashPath()); err != nil {
		t.Errorf("the crash file: %v", err)
	} else if fi.Size() != 0 {
		t.Errorf("crash.log still holds %d bytes, so the trace was added again", fi.Size())
	}
}

// TestServeCrashStaysOutOfStderr: `owl serve` keeps its panic's trace from
// the file stderr can be (serve.log under an older launch agent, a
// redirection). The runtime writes the trace to stderr as well as the crash
// file, so serve sends stderr to the null device where no person reads it;
// the gateway's own lines go to the stderr that was there, which the test's
// pipe stands in for. The next start replays the crash file, masked, into
// that log.
func TestServeCrashStaysOutOfStderr(t *testing.T) {
	t.Cleanup(func() { _ = os.RemoveAll(ServeCrashPath()) })
	t.Cleanup(Stop)
	_ = os.Remove(ServeCrashPath())
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), crashChild+"=serve")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("the crashing serve ended with %v, want a panic's exit 2 (its output: %s)", err, out)
	}
	if strings.Contains(string(out), crashKey) {
		t.Errorf("the crash went to the pipe a file stderr goes to: %s", out)
	}
	raw := read(t, ServeCrashPath())
	if !strings.Contains(raw, crashKey) {
		t.Fatalf("the serve crash file doesn't hold the panic:\n%s", raw)
	}
	var replay bytes.Buffer
	if _, err := StartCrash(ServeCrashName, &replay); err != nil {
		t.Fatal(err)
	}
	got := replay.String()
	if strings.Contains(got, crashKey) {
		t.Errorf("serve's log got the key: %q", got)
	}
	for _, want := range []string{"the previous run crashed; its trace, masked:", "[REDACTED:API_KEY]"} {
		if !strings.Contains(got, want) {
			t.Errorf("serve's log has no %q: %q", want, got)
		}
	}
}

// TestUnreadableCrashFileIsKept: a crash file that can't be read is never
// removed, and the reason is in the log. A directory is a file no read
// can give bytes from, on every OS.
func TestUnreadableCrashFileIsKept(t *testing.T) {
	t.Cleanup(func() { _ = os.RemoveAll(CrashPath()) })
	t.Cleanup(Stop)
	_ = os.RemoveAll(CrashPath())
	_ = os.Remove(Path())
	if err := os.Mkdir(CrashPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(CrashPath(), "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Start("0.1.test", "unreadable"); err != nil {
		t.Fatal(err)
	}
	got := read(t, Path())
	for _, want := range []string{"the crash file", "isn't readable, so it is kept"} {
		if !strings.Contains(got, want) {
			t.Errorf("app.log has no %q:\n%s", want, got)
		}
	}
	if fi, err := os.Stat(CrashPath()); err != nil || !fi.IsDir() {
		t.Errorf("the crash file was taken away: %v (%v)", fi, err)
	}
	if _, err := os.Stat(filepath.Join(CrashPath(), "keep")); err != nil {
		t.Errorf("what the crash file held was taken away: %v", err)
	}
}

// TestReplayBigCrashReadsBothEnds: a goroutine dump of many MB is read at
// its beginning and end alone, each line masked, and the middle is said to
// be left out. The file is removed once the trace is in the log.
func TestReplayBigCrashReadsBothEnds(t *testing.T) {
	const tailKey = "sk-ant-api03-tttttttttttttttttttttttt"
	path := filepath.Join(t.TempDir(), "crash.log")
	var b strings.Builder
	b.WriteString("panic: token " + crashKey + "\n")
	for b.Len() < crashKept+100 {
		b.WriteString(strings.Repeat("m", 99) + "\n")
	}
	for b.Len() < 3*crashKept {
		b.WriteString(strings.Repeat("q", 99) + "\n")
	}
	b.WriteString("tail: " + tailKey + "\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	replayCrash(path, &out)
	got := out.String()
	for _, want := range []string{
		"the previous run crashed; its trace, masked:",
		"[REDACTED:API_KEY]",
		"bytes left out of the middle of the crash file",
		"tail: [REDACTED:API_KEY]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the replay has no %q: %d bytes", want, len(got))
		}
	}
	for _, raw := range []string{crashKey, tailKey} {
		if strings.Contains(got, raw) {
			t.Errorf("the replay left %q", raw)
		}
	}
	if len(got) > 2*crashKept+1000 {
		t.Errorf("the replay is %d bytes, more than the two parts read", len(got))
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the crash file is still there: %v", err)
	}
}

// serve.log rotates into serve.old.log, never into the app's app.old.log.
func TestServeLogRotatesToItsOwnOldName(t *testing.T) {
	dir := t.TempDir()
	w, err := openOld(filepath.Join(dir, ServeName), ServeName, ServeOldName, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.Write([]byte(strings.Repeat("a", 80))); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(strings.Repeat("b", 80))); err != nil { // past the limit
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, ServeOldName)); !strings.HasPrefix(got, "aaa") {
		t.Errorf("serve.old.log has no first write: %q", got)
	}
	if got := read(t, filepath.Join(dir, ServeName)); !strings.HasPrefix(got, "bbb") {
		t.Errorf("serve.log has no second write: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, OldName)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("serve's rotation wrote app.old.log: %v", err)
	}
}

// The serve.log an older owl's launch agent appended to (the same path, never
// rotated) is rotated on the first line serve writes, not kept growing: the
// size open reads from the file is enough to trigger it.
func TestAHugeOldServeLogRotatesOnTheFirstWrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ServeName)
	if err := os.WriteFile(p, []byte(strings.Repeat("o", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := openOld(p, ServeName, ServeOldName, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if w.size != 200 {
		t.Fatalf("open read size %d, want the file's 200", w.size)
	}
	if _, err := w.Write([]byte("a new line\n")); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, ServeOldName)); got != strings.Repeat("o", 200) {
		t.Errorf("the old file wasn't kept whole as serve.old.log: %q", got)
	}
	if got := read(t, p); got != "a new line\n" {
		t.Errorf("serve.log has %q, want the new line alone", got)
	}
}

// StartServe writes serve.log in appdir.Logs as well as the stderr it is
// given, and leaves app.log alone.
func TestStartServeWritesServeLog(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "")
	_ = os.Remove(Path()) // earlier tests in this home wrote one
	_ = os.Remove(ServePath())
	t.Cleanup(func() { os.Remove(ServePath()); os.Remove(ServeOldPath()) })
	t.Cleanup(Stop)
	var stderr bytes.Buffer
	path, err := StartServe(&stderr, "0.1.test", "serve")
	if err != nil {
		t.Fatal(err)
	}
	if path != ServePath() || Current() != path {
		t.Fatalf("StartServe wrote %q (Current %q), want %q", path, Current(), ServePath())
	}
	log.Println("serve: a line the gateway logged")
	got := read(t, path)
	for _, want := range []string{"owl 0.1.test started (serve, pid", "this log: " + path, "serve: a line the gateway logged"} {
		if !strings.Contains(got, want) {
			t.Errorf("serve.log has no %q:\n%s", want, got)
		}
	}
	if !strings.Contains(stderr.String(), "serve: a line the gateway logged") {
		t.Errorf("stderr lost the line: %q", stderr.String())
	}
	if _, err := os.Stat(Path()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("serve wrote app.log: %v", err)
	}
}

// Under systemd journald keeps and rotates serve's log: StartServe writes
// the given stderr alone and opens no file.
func TestStartServeUnderJournaldWritesNoFile(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "9:1234")
	_ = os.Remove(ServePath())
	t.Cleanup(func() { os.Remove(ServePath()); os.Remove(ServeOldPath()) })
	t.Cleanup(Stop)
	var journal bytes.Buffer
	path, err := StartServe(&journal, "0.1.test", "serve")
	if err != nil || path != "" {
		t.Fatalf("StartServe = %q, %v; want no file", path, err)
	}
	log.Println("serve: a line journald keeps")
	if _, err := os.Stat(ServePath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("systemd's log wrote a file: %v", err)
	}
	if !strings.Contains(journal.String(), "serve: a line journald keeps") {
		t.Errorf("journald lost the line: %q", journal.String())
	}
}
