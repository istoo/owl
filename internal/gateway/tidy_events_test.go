package gateway

import "testing"

// tidyEvents hands each whole event in buf to event and keeps the part of
// one that hasn't ended for the next write. A blank line ends an event,
// whichever line endings make it: LF twice, CRLF twice, and the two
// mixed. This is the baseline for gateway's eventEnd becoming
// internal/sse's.
func TestTidyEventsReadsEveryBlankLineEnding(t *testing.T) {
	keep := func(ev []byte) []byte { return ev }
	for _, c := range []struct {
		name, in, out, rest string
	}{
		{"LF", "data: a\n\ndata: b\n\n", "data: a\n\ndata: b\n\n", ""},
		{"CRLF", "data: a\r\n\r\ndata: b\r\n\r\n", "data: a\r\n\r\ndata: b\r\n\r\n", ""},
		{"LF then CRLF", "data: a\n\r\ndata: b\r\n\n", "data: a\n\r\ndata: b\r\n\n", ""},
		{"comment", ": keepalive\n\ndata: a\n\n", ": keepalive\n\ndata: a\n\n", ""},
		{"half a CRLF event", "data: a\r\n\r\ndata: b\r\n", "data: a\r\n\r\n", "data: b\r\n"},
		{"half an event", "data: a\n\ndata: b", "data: a\n\n", "data: b"},
		{"no event yet", "data: a", "", "data: a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, rest := tidyEvents([]byte(c.in), keep)
			if string(out) != c.out || string(rest) != c.rest {
				t.Fatalf("out %q rest %q, want out %q rest %q", out, rest, c.out, c.rest)
			}
		})
	}
}
