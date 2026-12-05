package gateway

import (
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/usage"
)

// zzProbeBurstPaused is kimiBurst with every write after the 21st held back
// by pause, as a paused machine or network holds them (#63).
func zzProbeBurstPaused(end, pause time.Duration) []kimiStep {
	s := kimiBurst(end, false)
	for i := 21; i < len(s); i++ {
		s[i].at += pause
	}
	return s
}

func TestZZProbeHeldBurstSplitByAPauseTellsNoSpeed(t *testing.T) {
	const first, end = 500 * time.Millisecond, 1136 * time.Millisecond
	const pause = 1700 * time.Millisecond
	const out, reasoning = 550, 22
	steps := kimiThought(first)
	steps = append(steps, kimiStep{first + 200*time.Millisecond, []string{kimiChunk(`{"content":"I'll write the file."}`)}})
	steps = append(steps, zzProbeBurstPaused(end, pause)...)
	steps = append(steps, kimiStep{end + pause, kimiEnd("tool_calls", out, reasoning)})
	f := firstToken{}
	for _, s := range steps {
		f.start = time.Now().Add(-s.at)
		f.see([]byte(strings.Join(s.events, "\n\n") + "\n\n"))
	}
	ttft, text := f.ms()
	flow := f.flowFor(reasoning)
	n, w := usage.DecodeOf(out, reasoning, (end + pause).Milliseconds(), ttft, text, flow)
	if n != 0 || w != 0 {
		t.Errorf("%d tokens in %d ms read %.0f tok/s (ttft %d, first text %d, flow %d); want none",
			n, w, float64(n)*1000/float64(w), ttft, text, flow)
	}
}
