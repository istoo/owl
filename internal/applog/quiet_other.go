//go:build !unix

package applog

import (
	"io"
	"os"
)

// QuietStderr is QuietStderr (quiet_unix.go): this system has no dup2 in
// the standard library to do it with, so stderr is left as it is. The
// crash file still has the trace, and the next start masks and replays it;
// the runtime's copy on stderr goes where it went before.
func QuietStderr() (io.Writer, func()) { return os.Stderr, func() {} }
