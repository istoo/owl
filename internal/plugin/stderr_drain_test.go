package plugin

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/lograte"
)

// The test binary stands in for a plugin's child when OWL_STDERR_CHILD is
// set: 8 MiB to stderr with no newline, then a marker line, then it exits.
// OWL_STDERR_FLOOD writes 10,000 lines instead, as a plugin that logs on
// every event would.
func init() {
	switch {
	case os.Getenv("OWL_STDERR_CHILD") == "1":
		chunk := strings.Repeat("x", 64<<10)
		for range 128 {
			os.Stderr.WriteString(chunk)
		}
		os.Stderr.WriteString("\nMARKER\n")
		os.Exit(0)
	case os.Getenv("OWL_STDERR_FLOOD") == "1":
		var b strings.Builder
		pad := strings.Repeat("z", 300) // past any pipe buffer: a reader that stops blocks the child
		for i := range 10000 {
			fmt.Fprintf(&b, "spam %d %s\n", i, pad)
		}
		b.WriteString("MARKER\n")
		os.Stderr.WriteString(b.String())
		os.Exit(0)
	}
}

// A plugin's console.log of one line over 4 MiB stopped the drain, and nothing
// read the child's stderr after that, so the child blocked on its next write.
func TestDrainStderrKeepsTheChildGoing(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })

	cmd := exec.Command(os.Args[0], "-test.run=^TestDrainStderrKeepsTheChildGoing$")
	cmd.Env = append(os.Environ(), "OWL_STDERR_CHILD=1")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	drained := make(chan struct{})
	go func() {
		drainStderr(stderr, "the test's plugin")
		close(drained)
	}()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case <-exited:
	case <-time.After(15 * time.Second):
		cmd.Process.Kill()
		<-exited
		<-drained
		t.Fatal("the child is still blocked writing stderr after a line over 4 MiB")
	}
	<-drained
	if !strings.Contains(logs.String(), "stderr is dropped from here on") {
		t.Fatalf("the log doesn't say the plugin's stderr stopped being logged:\n%.300s", logs.String())
	}
}

// A plugin that logs on every event writes at most its minute's lines,
// whatever it writes, and the clocks the limit reads are given: 10,000
// lines split over a minute boundary log the first minute's 60 and the
// next minute's first, which says how many were held back.
func TestDrainStderrHoldsALineAMinute(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })

	var in strings.Builder
	for i := range 10000 {
		fmt.Fprintf(&in, "line %d\n", i)
	}
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	calls := 0
	now := func() time.Time {
		calls++
		if calls < 10000 {
			return base
		}
		return base.Add(time.Minute)
	}
	drainStderrAt(strings.NewReader(in.String()), "spam", now)

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if want := lograte.LinesAMinute + 1; len(lines) != want {
		t.Fatalf("10,000 lines over a minute boundary wrote %d lines, want %d:\n%.400s", len(lines), want, logs.String())
	}
	if want := "plugin spam: line 0"; !strings.Contains(lines[0], want) {
		t.Errorf("the first line is %q, want %q in it", lines[0], want)
	}
	if want := "and 9939 times more like it since the last line"; !strings.Contains(lines[lograte.LinesAMinute], want) {
		t.Errorf("the line after the minute doesn't say %q: %q", want, lines[lograte.LinesAMinute])
	}
}

// A child that writes 10,000 lines still exits: the lines held back are not
// logged, and everything is read from the pipe.
func TestDrainStderrReadsAFloodsLines(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })

	cmd := exec.Command(os.Args[0], "-test.run=^TestDrainStderrReadsAFloodsLines$")
	cmd.Env = append(os.Environ(), "OWL_STDERR_FLOOD=1")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	drained := make(chan struct{})
	go func() {
		drainStderr(stderr, "spam")
		close(drained)
	}()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case <-exited:
	case <-time.After(15 * time.Second):
		cmd.Process.Kill()
		<-exited
		<-drained
		t.Fatal("the child is still blocked writing a flood to stderr")
	}
	<-drained

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	// a minute boundary inside the flood allows one more minute's lines at
	// most; the test's own 15s wait rules out a second
	if most := 2 * lograte.LinesAMinute; len(lines) > most {
		t.Fatalf("10,000 lines wrote %d log lines, want at most %d", len(lines), most)
	}
	if want := "plugin spam: spam 0"; !strings.Contains(lines[0], want) {
		t.Errorf("the first line is %q, want %q in it", lines[0], want)
	}
}
