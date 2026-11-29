package middleware

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// A middleware's stream is read the same way before and after the event
// splitter moves: a comment goes out as it came, an event written over
// several chunks is still one event, and every line ending ends a line.
// An event whose data is over more than one data: line isn't a JSON
// object a hook can take, so it goes as it came; one that a hook took is
// written back with its ending, unfinished at Finish included.
func TestStreamKeepsShapeAcrossLineEndingsAndWrites(t *testing.T) {
	use(t, file(t, `
export const events = ["content_block_delta"];
export function onEvent(ev) { ev.seen = true; return ev; }`))
	r := Begin(info())
	defer r.End()
	stream := ": keepalive\r\n" +
		"event: content_block_delta\r\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"one\"}}\r\n\r\n" +
		": ping\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\ndata: \"delta\":{\"text\":\"two\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"three\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"four\"}}\n"
	rec := httptest.NewRecorder()
	w, done := r.Wrap(rec)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(200)
	for i := 0; i < len(stream); i += 4 {
		w.Write([]byte(stream[i:min(i+4, len(stream))]))
	}
	done()
	got := rec.Body.String()
	// the multi-line event is no object to a hook: it goes as it came
	multi := "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\ndata: \"delta\":{\"text\":\"two\"}}\n\n"
	if strings.Count(got, multi) != 1 {
		t.Fatalf("the multi-line data event changed: %q", got)
	}
	for _, c := range []string{": keepalive\r\n", ": ping\n"} {
		if strings.Count(got, c) != 1 {
			t.Fatalf("comment %q in %q", c, got)
		}
	}
	if n := strings.Count(got, `"seen":true`); n != 3 {
		t.Fatalf("hooks took %d events, want 3: %q", n, got)
	}
	// the CRLF event keeps its ending; the last one, unfinished at
	// Finish, goes after it
	if !strings.Contains(got, "\r\n\r\n: ping\n") {
		t.Fatalf("the CRLF event lost its ending: %q", got)
	}
	if !strings.HasSuffix(got, "\n") || strings.Count(got, `"text":"four"`) != 1 {
		t.Fatalf("the unfinished last event: %q", got)
	}
}

// A data: line's value keeps every space after the one the protocol
// removes, and JSON allows whitespace before the value. An event whose
// data begins with a tab, or with two spaces, is still the object a hook
// takes; read by its first byte it was no event, and the hook never saw
// it.
func TestStreamEventJSONAfterLeadingWhitespace(t *testing.T) {
	use(t, file(t, `
export const events = ["content_block_delta"];
export function onEvent(ev) { ev.seen = true; return ev; }`))
	for _, c := range []struct{ name, in string }{
		{"a tab after data:", "event: content_block_delta\ndata:\t{\"type\":\"content_block_delta\",\"delta\":{\"text\":\"a\"}}\n\n"},
		{"two spaces after data:", "event: content_block_delta\ndata:  {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"b\"}}\n\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := Begin(info())
			defer r.End()
			rec := httptest.NewRecorder()
			w, done := r.Wrap(rec)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			w.Write([]byte(c.in))
			done()
			got := rec.Body.String()
			lines := strings.SplitN(got, "\n", 2)
			if len(lines) < 2 {
				t.Fatalf("no data line in %q", got)
			}
			payload, ok := strings.CutPrefix(lines[1], "data:")
			if !ok {
				t.Fatalf("no data line in %q", got)
			}
			var v struct {
				Seen bool `json:"seen"`
			}
			if err := json.Unmarshal([]byte(payload), &v); err != nil || !v.Seen {
				t.Fatalf("the hook did not take the event: %q: %v", got, err)
			}
		})
	}
}
