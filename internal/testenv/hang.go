package testenv

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sync"
	"time"
)

// hangEvery is how long a test binary runs before its goroutines are
// written out. A package that hangs has no failing test to print them,
// and one ended from outside is killed before its -timeout's panic does
// (on 12-02 internal/provider sat at 0% CPU from 1771s and was ended by
// hand at 45m, with no stacks; #55). Five minutes leaves a dump within
// one interval of a hang, and a package running that long is rare enough
// that the write costs nothing.
const hangEvery = 5 * time.Minute

// WatchHang writes every goroutine's stack to
// dir/owl-test-goroutines-<pid>.txt every interval, saying so on stderr,
// until stop is called. The file is written aside and renamed over, so a
// reader never gets half of one, and it is left behind when the process
// is killed: stop removes it, and a killed process makes no stop. The
// stacks name the test each goroutine runs for, which a run without -v
// otherwise leaves out.
func WatchHang(dir string, interval time.Duration) (stop func()) {
	if dir == "" || interval <= 0 {
		return func() {}
	}
	path := filepath.Join(dir, fmt.Sprintf("owl-test-goroutines-%d.txt", os.Getpid()))
	start := time.Now()
	stopCh := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-t.C:
				writeGoroutines(path, time.Since(start))
			}
		}
	}()
	return func() {
		once.Do(func() { close(stopCh) })
		<-done
		os.Remove(path)
	}
}

// writeGoroutines puts the process's goroutines in path, headed with how
// long the binary has run, and says where they went.
func writeGoroutines(path string, run time.Duration) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "testenv: this test binary has run for %s and not ended; its goroutines follow\n", run.Round(time.Second))
	if err := pprof.Lookup("goroutine").WriteTo(&b, 2); err != nil {
		fmt.Fprintf(&b, "testenv: writing goroutines: %v\n", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "testenv: a test binary running %s could not write its goroutines: %v\n", run.Round(time.Second), err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		fmt.Fprintf(os.Stderr, "testenv: a test binary running %s could not write its goroutines: %v\n", run.Round(time.Second), err)
		return
	}
	fmt.Fprintf(os.Stderr, "testenv: this test binary has run for %s; its goroutines are in %s\n", run.Round(time.Second), path)
}
