// Package lograte bounds how much one noisy source writes to owl's log: a
// middleware, a plugin host's stderr and an agent plugin's console each
// get a Limiter. Without one, a plugin that logs on every event fills
// app.log and its rotation pushes the useful history out.
package lograte

import (
	"sync"
	"time"

	"github.com/istoo/owl/internal/textcut"
)

const (
	// LinesAMinute is how many lines one source may log a minute. It is
	// the budget a middleware plugin has had since middleware plugins
	// existed; a plugin that logs every event still gets a full page of
	// lines, and a source in a loop writes at most 86,400 lines a day.
	LinesAMinute = 60
	// LineBytes is how much of one line is kept. A vendor's error or a
	// plugin's JSON.stringify can be a whole document; 2000 bytes hold
	// what a person reads in app.log, and bound a flood of long lines as
	// well as the count above.
	LineBytes = 2000
)

// Limiter bounds one source's log lines. Its fields are read without the
// lock, so set them before it is used.
type Limiter struct {
	PerMinute int // lines allowed a minute; 0 allows none
	MaxBytes  int // bytes kept of one line; 0 keeps all of it

	mu      sync.Mutex
	minute  int64 // the clock's minute the count is for
	lines   int   // lines allowed this minute
	dropped int   // lines held back since the last line allowed
}

// Allow reports whether a line may be logged at now, and how many lines
// of the same source were held back since the last line that was. The
// first line of a new minute carries the count of the minute before.
func (l *Limiter) Allow(now time.Time) (dropped int, ok bool) {
	minute := now.Unix() / 60
	l.mu.Lock()
	defer l.mu.Unlock()
	if minute != l.minute {
		l.minute, l.lines = minute, 0
	}
	if l.lines >= l.PerMinute {
		l.dropped++
		return 0, false
	}
	l.lines++
	dropped, l.dropped = l.dropped, 0
	return dropped, true
}

// Clip is s as one log line may keep it: at most MaxBytes bytes, with an
// ellipsis saying what was cut. A line within the bound comes back as it
// is, and so does one with MaxBytes unset.
func (l *Limiter) Clip(s string) string {
	if l.MaxBytes <= 0 {
		return s
	}
	return textcut.Clip(s, l.MaxBytes, "…")
}
