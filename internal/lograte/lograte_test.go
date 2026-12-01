package lograte

import (
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/testenv"
)

// The package's tests run in a home of their own, and its source meets the
// per-package checks when they are done (testenv.Run).
func TestMain(m *testing.M) { testenv.Main(m) }

// A source may log LinesAMinute lines in one minute; the rest are held,
// and the first line of the next minute says how many.
func TestAllowBoundsOneMinute(t *testing.T) {
	l := &Limiter{PerMinute: LinesAMinute, MaxBytes: LineBytes}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	kept := 0
	for i := range 1000 {
		if _, ok := l.Allow(now.Add(time.Duration(i) * time.Millisecond)); ok {
			kept++
		}
	}
	if kept != LinesAMinute {
		t.Fatalf("kept %d lines in one minute, want %d", kept, LinesAMinute)
	}
	dropped, ok := l.Allow(now.Add(time.Minute))
	if !ok {
		t.Fatal("the first line of the next minute was held")
	}
	if want := 1000 - LinesAMinute; dropped != want {
		t.Fatalf("the next minute's first line says %d lines were held, want %d", dropped, want)
	}
	if dropped, ok := l.Allow(now.Add(time.Minute + time.Second)); !ok || dropped != 0 {
		t.Fatalf("a line after the first of the minute: dropped %d, ok %v; want 0, true", dropped, ok)
	}
}

// Clip keeps a line within the bound byte for byte, and a shorter one as
// it is.
func TestClipKeepsTheBound(t *testing.T) {
	l := &Limiter{PerMinute: LinesAMinute, MaxBytes: LineBytes}
	short := strings.Repeat("a", LineBytes-1)
	if got := l.Clip(short); got != short {
		t.Fatalf("a line within the bound was changed: %d bytes, want %d", len(got), len(short))
	}
	exact := strings.Repeat("b", LineBytes)
	if got := l.Clip(exact); got != exact {
		t.Fatalf("a line at the bound was changed: %d bytes, want %d", len(got), len(exact))
	}
	long := strings.Repeat("c", LineBytes+500)
	got := l.Clip(long)
	if want := strings.Repeat("c", LineBytes) + "…"; got != want {
		t.Fatalf("a long line was kept as %d bytes, want %q", len(got), want[len(want)-3:])
	}
}
