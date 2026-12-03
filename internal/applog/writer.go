package applog

import (
	"bytes"
	"io"
	"log"
	"sync"

	"github.com/istoo/owl/internal/redact"
)

// UseLog sends the standard logger's output to w, masking each line's
// secrets (Scrubbed). A process that logs before app.log exists (`owl
// serve`, `owl tui`) calls it; nothing outside this package sets the
// logger's output, so a surface that logs without masking is a compile
// or guard test away.
func UseLog(w io.Writer) { log.SetOutput(Scrubbed(w)) }

// Scrubbed is w with each line's secrets masked (redact.ScrubLog). It
// writes only whole lines: a line is scrubbed once its newline has
// arrived, so a token split between two writes is still masked, and a
// tail without a newline waits for the next write. The standard logger
// ends every line it writes with a newline.
//
// Every surface a process logs to before app.log exists — `owl serve`'s
// stderr (a terminal, a file it was redirected into, journald under
// systemd), the TUI's, and the log a `owl tui` leaves in the background —
// goes through it, so a vendor's error carrying a key or a signed URL is
// masked wherever it lands, not only in the app's log file.
func Scrubbed(w io.Writer) io.Writer { return &scrubbed{w: w} }

// scrubbed masks a line at a time. Write is called by one goroutine at a
// time in practice, but log's output is shared, so its buffer is locked.
type scrubbed struct {
	mu  sync.Mutex
	w   io.Writer
	buf []byte // the part of a line seen so far, no newline yet
}

func (s *scrubbed) Write(p []byte) (int, error) {
	n := len(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			s.buf = append(s.buf, p...)
			break
		}
		line := p[:i+1]
		if len(s.buf) > 0 {
			line = append(s.buf, line...)
			s.buf = s.buf[:0]
		}
		if _, err := io.WriteString(s.w, redact.ScrubLog(string(line))); err != nil {
			return n, err
		}
		p = p[i+1:]
	}
	return n, nil
}
