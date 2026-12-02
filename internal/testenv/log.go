package testenv

import (
	"bytes"
	"log"
	"sync"
	"testing"
)

// LogBuffer holds what a test's logs wrote. Writes and reads share a lock:
// a goroutine the test started may log while the test reads.
type LogBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *LogBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *LogBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func (l *LogBuffer) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Len()
}

func (l *LogBuffer) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b.Reset()
}

// CaptureLog sends the standard logger's output to a new LogBuffer until
// the test ends, and gives it back. The flags go to 0, as a line's own
// text is what tests check; they are put back with the output. The output
// is one process-wide value, so a test that captures it does not run in
// parallel, and a goroutine that outlives its test must not log: it would
// write into the next test's buffer.
func CaptureLog(t *testing.T) *LogBuffer {
	t.Helper()
	was, flags := log.Writer(), log.Flags()
	out := &LogBuffer{}
	log.SetOutput(out)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetFlags(flags)
		log.SetOutput(was)
	})
	return out
}
