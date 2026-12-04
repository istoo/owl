package plugin

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/istoo/owl/internal/proc"
)

// onStartTimeout runs with the host child's pid when a start runs out of
// time before its init answer, before the host is stopped: a test hook,
// nil in owl's own runs, that says where the child stuck (#53). On 12-02
// two packages started a host in the same wall-clock window and both
// failed at 62s on "starting plugins: context deadline exceeded"; the
// message said nothing about the host it gave up on, and whether the
// child had run at all.
var onStartTimeout func(pid int)

// WatchStartTimeoutsForTest makes a host start that runs out of time log
// where it stuck to w, and returns a function that stops watching. It
// writes the process's goroutines, and on macOS the child's ps and its
// sample, each under its own timeout so neither holds the caller. The
// package tests install it from TestMain, so a slow start names its own
// cause; owl's runs leave onStartTimeout nil.
func WatchStartTimeoutsForTest(w io.Writer) (restore func()) {
	was := onStartTimeout
	onStartTimeout = func(pid int) {
		fmt.Fprintf(w, "plugin: a host start ran out of time; the host's pid is %d\n", pid)
		if runtime.GOOS == "darwin" {
			p := strconv.Itoa(pid)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			out, err := proc.CommandContext(ctx, "ps", "-o", "pid,stat,wchan,etime,command", "-p", p).CombinedOutput()
			cancel()
			fmt.Fprintf(w, "plugin: host %s stuck, ps (%v):\n%s", p, err, out)
			ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
			out, err = proc.CommandContext(ctx, "sample", p, "1").CombinedOutput()
			cancel()
			fmt.Fprintf(w, "plugin: host %s stuck, sample (%v):\n%s", p, err, out)
		}
		fmt.Fprintln(w, "plugin: goroutines of the test process:")
		if err := pprof.Lookup("goroutine").WriteTo(w, 2); err != nil {
			fmt.Fprintf(w, "plugin: writing goroutines: %v\n", err)
		}
	}
	return func() { onStartTimeout = was }
}
