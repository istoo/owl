package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/istoo/owl/internal/applog"
	"github.com/istoo/owl/internal/tui"
	"github.com/istoo/owl/internal/update"
)

// logOut runs `owl log` with args and returns what it printed.
func logOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	err = run(append([]string{"log"}, args...))
	w.Close()
	os.Stdout = old
	out := <-done
	r.Close()
	return out, err
}

func writeLog(t *testing.T, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(applog.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(applog.Path(), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(applog.Path()) })
}

// `owl log` says where the app's log is, there or not yet; --path
// prints the path alone, for a script or a reply to paste it in.
func TestLogSaysWhere(t *testing.T) {
	os.Remove(applog.Path())
	out, err := logOut(t)
	if err != nil || !strings.HasPrefix(out, applog.Path()+"\n") || !strings.Contains(out, "nothing yet") {
		t.Fatalf("owl log, no log yet: %v\n%s", err, out)
	}
	writeLog(t, "one\n")
	if out, err = logOut(t); err != nil || !strings.Contains(out, "Settings › About › Log") {
		t.Errorf("owl log: %v\n%s", err, out)
	}
	if out, err = logOut(t, "--path"); err != nil || out != applog.Path()+"\n" {
		t.Errorf("owl log --path: %v, %q, want the path alone", err, out)
	}
}

// The log the relaunch writes is listed from the file its writer names,
// and only while it is there.
func TestLogListsRelaunchLog(t *testing.T) {
	relaunch := update.RelaunchLogPath()
	if relaunch == "" {
		t.Fatal("no relaunch log path in this home")
	}
	if err := os.MkdirAll(filepath.Dir(relaunch), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(relaunch, []byte("open try 1: exit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(relaunch) })
	out, err := logOut(t)
	if err != nil || !strings.Contains(out, relaunch) || !strings.Contains(out, "restart's tries") {
		t.Fatalf("owl log without the relaunch log: %v\n%s", err, out)
	}
	os.Remove(relaunch)
	if out, err = logOut(t); err != nil || strings.Contains(out, relaunch) {
		t.Errorf("owl log lists a relaunch log that isn't there: %v\n%s", err, out)
	}
}

// `owl log` names serve's own log, the one before it, and the old place a
// owl tui used to keep it, each only while it is there.
func TestLogListsServeLog(t *testing.T) {
	serve := applog.ServePath()
	if err := os.MkdirAll(filepath.Dir(serve), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(serve, []byte("serve line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := applog.ServeOldPath()
	if err := os.WriteFile(old, []byte("older\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy := tui.LegacyBackgroundLog()
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("legacy\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(serve); os.Remove(old); os.Remove(legacy) })
	out, err := logOut(t)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{serve, "owl serve's log", old, "before it", legacy, "old place"} {
		if !strings.Contains(out, want) {
			t.Errorf("owl log has no %q:\n%s", want, out)
		}
	}
	os.Remove(serve)
	os.Remove(old)
	os.Remove(legacy)
	if out, err = logOut(t); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{serve, old, legacy} {
		if strings.Contains(out, gone) {
			t.Errorf("owl log lists %s that isn't there:\n%s", gone, out)
		}
	}
}

// -n prints the app log's last lines.
func TestLogLastLines(t *testing.T) {
	writeLog(t, "one\ntwo\nthree\nfour\n")
	for n, want := range map[string]string{"2": "three\nfour\n", "0": "", "9": "one\ntwo\nthree\nfour\n"} {
		if out, err := logOut(t, "-n", n); err != nil || out != want {
			t.Errorf("owl log -n %s: %v, %q, want %q", n, err, out, want)
		}
	}
	os.Remove(applog.Path())
	if _, err := logOut(t, "-n", "5"); err == nil || !strings.Contains(err.Error(), "isn't there yet") {
		t.Errorf("owl log -n with no log: %v", err)
	}
}

// A flag or value it doesn't know is refused, never taken for something.
func TestLogRefusesWhatItDoesntKnow(t *testing.T) {
	for _, args := range [][]string{{"--bogus"}, {"-n"}, {"-n", "many"}, {"-n", "-3"}, {"--path", "-f"}, {"app.log"}} {
		if out, err := logOut(t, args...); err == nil {
			t.Errorf("owl log %v: no error\n%s", args, out)
		}
	}
	if !strings.Contains(helpFor([]string{"log", "--help"}), "usage: owl log") {
		t.Errorf("owl log --help: %q", helpFor([]string{"log", "--help"}))
	}
}

// -f prints what is written after, and a log rotated meanwhile is read
// from its start.
func TestLogFollows(t *testing.T) {
	writeLog(t, "old\n")
	var mu syncBuf
	stop := make(chan struct{})
	done := make(chan error)
	go func() { done <- tailLog(&mu, applog.Path(), 1, true, stop) }()
	until(t, &mu, "old\n")
	f, err := os.OpenFile(applog.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("appended\n")
	f.Close()
	until(t, &mu, "old\nappended\n")
	os.Rename(applog.Path(), filepath.Join(filepath.Dir(applog.Path()), applog.OldName))
	t.Cleanup(func() { os.Remove(filepath.Join(filepath.Dir(applog.Path()), applog.OldName)) })
	os.WriteFile(applog.Path(), []byte("rotated\n"), 0o600)
	until(t, &mu, "old\nappended\nrotated\n")
	close(stop)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// until waits for b to read want, the state the test is about.
func until(t *testing.T, b *syncBuf, want string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for b.String() != want {
		if time.Now().After(deadline) {
			t.Fatalf("followed %q, want %q", b.String(), want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
