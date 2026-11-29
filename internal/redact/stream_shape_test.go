package redact

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// A stream's bytes are the bytes that came, except what a value stands
// for: a comment goes out as it comes, an event split across writes is
// put back whole, and an event with its data over more than one line is
// put back too. Both line endings, LF and CRLF, end an event.
//
// This is the baseline for moving the splitter: the writer must read the
// same stream the same way before and after its eventEnd, commentLines
// and splitEvent become internal/sse's.
func TestWriterStreamKeepsShapeAcrossLineEndingsAndWrites(t *testing.T) {
	Forget()
	t.Cleanup(Forget)
	const secret = "abcDEF123ghiJKL"
	p := placeholder("SECRET", secret)
	stream := ": keepalive\n" +
		"event: content_block_delta\r\n" +
		`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"use ` + p + ` now"}}` + "\r\n\r\n" +
		": ping\r\n" +
		"event: content_block_delta\n" +
		`data: {"type":"content_block_delta","delta":` + "\n" +
		`data: {"type":"text_delta","text":"and ` + p + `"}}` + "\n\n" +
		"data: [DONE]\n\n"
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "text/event-stream")
	w := NewWriter(rec)
	w.WriteHeader(200)
	// every 3 bytes: through comments, between an event's name and its
	// data, inside a line ending and inside an event
	for i := 0; i < len(stream); i += 3 {
		if _, err := w.Write([]byte(stream[i:min(i+3, len(stream))])); err != nil {
			t.Fatal(err)
		}
	}
	w.Finish()
	want := strings.ReplaceAll(stream, p, secret)
	got := rec.Body.String()
	if got != want {
		t.Fatalf("stream differs at byte %d:\n got %q\nwant %q", firstDiff(got, want), got, want)
	}
}

func firstDiff(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// The one space SSE removes after data: is not every space: the rest is
// the value's, and JSON allows it before the JSON. A value in such an
// event is put back like any other, and the bytes that came are the bytes
// that go.
func TestWriterRestoresValueAfterLeadingWhitespace(t *testing.T) {
	Forget()
	t.Cleanup(Forget)
	const secret = "abcDEF123ghiJKL"
	p := placeholder("SECRET", secret)
	for _, c := range []struct{ name, lead string }{
		{"a tab", "\t"},
		{"two spaces", "  "},
	} {
		t.Run(c.name, func(t *testing.T) {
			ev := "data:" + c.lead + `{"type":"x","text":"use ` + p + `"}` + "\n\n"
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "text/event-stream")
			w := NewWriter(rec)
			w.WriteHeader(200)
			w.Write([]byte(ev))
			w.Finish()
			want := strings.ReplaceAll(ev, p, secret)
			if got := rec.Body.String(); got != want {
				t.Fatalf("stream differs at byte %d:\n got %q\nwant %q", firstDiff(got, want), got, want)
			}
		})
	}
}
