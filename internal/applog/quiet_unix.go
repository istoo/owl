//go:build unix

package applog

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// QuietStderr sends the process's standard error to the null device when
// nothing human reads it, and answers the writer that keeps what stderr
// was, for the process's own (already scrubbed) lines, with a function
// that puts stderr back. A panic's trace goes to the crash file and, the
// runtime's own copy, to stderr (debug.SetCrashOutput); under a launch
// agent an older owl wrote, or a shell's redirection, stderr is serve.log,
// so without this the trace would be there raw. A terminal is left alone:
// a person running `owl serve` sees the crash, and the crash file has it
// for the next start either way. A new launch agent sends stderr to
// /dev/null, which is left alone as a terminal is.
func QuietStderr() (io.Writer, func()) {
	fi, err := os.Stderr.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return os.Stderr, func() {}
	}
	saved, err := unix.Dup(2)
	if err != nil {
		return os.Stderr, func() {}
	}
	null, err := unix.Open(os.DevNull, unix.O_WRONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		unix.Close(saved)
		return os.Stderr, func() {}
	}
	err = unix.Dup2(null, 2)
	unix.Close(null)
	if err != nil {
		unix.Close(saved)
		return os.Stderr, func() {}
	}
	w := fdWriter(saved)
	return w, func() {
		_ = unix.Dup2(int(w), 2)
		unix.Close(int(w))
	}
}

// fdWriter writes to a file descriptor itself. os.NewFile would put a pipe
// in non-blocking mode, which the descriptor shares with the stderr it was
// copied from; a line that then can't be written at once is lost.
type fdWriter int

func (w fdWriter) Write(p []byte) (int, error) {
	for n := 0; ; {
		m, err := unix.Write(int(w), p[n:])
		n += m
		switch {
		case err == unix.EINTR:
			continue
		case err != nil:
			return n, err
		case n == len(p):
			return n, nil
		case m == 0:
			return n, io.ErrShortWrite
		}
	}
}
