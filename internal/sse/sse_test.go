package sse

import "testing"

// A comment line, a blank line or two at the start of a buffer is not
// part of the event after it: each goes out as it came while the event is
// still held.
func TestCommentLines(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		want int
	}{
		{"none", "data: a\n\n", 0},
		{"a comment", ": keepalive\n", len(": keepalive\n")},
		{"a comment and a blank line", ": keepalive\n\n", len(": keepalive\n\n")},
		{"a CRLF comment", ": keepalive\r\n", len(": keepalive\r\n")},
		{"a blank line", "\n", 1},
		{"a CRLF blank line", "\r\n", 2},
		{"a mixed blank line", "\n\r\n", 3},
		{"two blank lines", "\n\n", 2},
		{"only a colon", ":\n", 2},
		{"an unfinished comment", ": keep", 0},
		{"an event", "data: a\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := CommentLines([]byte(c.in)); got != c.want {
				t.Fatalf("CommentLines(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

// An event ends at a blank line: two line endings, LF or CRLF or one of
// each. A lone newline is no blank line, and the callers' line readers
// take no CR alone, so a CR-only blank line is not read here either.
func TestEventEnd(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		want int
	}{
		{"one LF event", "data: a\n\n", len("data: a\n\n")},
		{"one CRLF event", "data: a\r\n\r\n", len("data: a\r\n\r\n")},
		{"LF then CRLF", "data: a\n\r\n", len("data: a\n\r\n")},
		{"CRLF then LF", "data: a\r\n\n", len("data: a\r\n\n")},
		{"the first of two", "data: a\n\ndata: b\r\n\r\n", len("data: a\n\n")},
		{"blank at the start", "\n\ndata: a\n\n", 2},
		{"an event still coming", "data: a", -1},
		{"a lone newline", "data: a\n", -1},
		{"half a CRLF", "data: a\r\n", -1},
		{"half a mixed blank line", "data: a\n\r", -1},
		{"CR alone", "data: a\r\r", -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := EventEnd([]byte(c.in)); got != c.want {
				t.Fatalf("EventEnd(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

// SplitEvent takes an event's one data line apart only when its value is
// JSON: an object, or an array (a caller restoring values reads either),
// after any whitespace the protocol leaves in the value. Everything else,
// a data line over more than one line included, is one piece with nothing
// to split.
func TestSplitEvent(t *testing.T) {
	type want struct {
		name            string
		data, pre, post []byte
		ok              bool
	}
	whole := func(name string, data, pre, post []byte, ok bool) want {
		return want{name, data, pre, post, ok}
	}
	for _, c := range []struct {
		name string
		in   string
		want want
	}{
		{
			name: "object with its name",
			in:   "event: message\ndata: {\"a\":1}\n\n",
			want: whole("message", []byte(`{"a":1}`), []byte("event: message\ndata: "), []byte("\n\n"), true),
		},
		{
			name: "no space after data:",
			in:   "data:{\"a\":1}\n",
			want: whole("", []byte(`{"a":1}`), []byte("data:"), []byte("\n"), true),
		},
		{
			name: "CRLF",
			in:   "event: message\r\ndata: {\"a\":1}\r\n\r\n",
			want: whole("message", []byte(`{"a":1}`), []byte("event: message\r\ndata: "), []byte("\r\n\r\n"), true),
		},
		{
			name: "an array",
			in:   "data: [1,2]\n",
			want: whole("", []byte("[1,2]"), []byte("data: "), []byte("\n"), true),
		},
		{
			name: "the chat end marker",
			in:   "data: [DONE]\n",
			want: whole("", []byte("[DONE]"), []byte("data: "), []byte("\n"), true),
		},
		{
			name: "an unfinished event",
			in:   "data: {\"a\":1}",
			want: whole("", []byte(`{"a":1}`), []byte("data: "), nil, true),
		},
		{
			name: "a tab after data:",
			in:   "data:\t{\"a\":1}\n",
			want: whole("", []byte("\t{\"a\":1}"), []byte("data:"), []byte("\n"), true),
		},
		{
			name: "a second space after data:",
			in:   "data:  {\"a\":1}\n",
			want: whole("", []byte(" {\"a\":1}"), []byte("data: "), []byte("\n"), true),
		},
		{
			name: "data over two lines",
			in:   "data: {\"a\":\ndata: 1}\n\n",
			want: whole("", nil, nil, nil, false),
		},
		{
			name: "no data",
			in:   "event: ping\n\n",
			want: whole("", nil, nil, nil, false),
		},
		{
			name: "not JSON",
			in:   "data: hello\n\n",
			want: whole("", nil, nil, nil, false),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			name, data, pre, post, ok := SplitEvent([]byte(c.in))
			if name != c.want.name || string(data) != string(c.want.data) || string(pre) != string(c.want.pre) || string(post) != string(c.want.post) || ok != c.want.ok {
				t.Fatalf("SplitEvent(%q) = %q %q %q %q %v, want %q %q %q %q %v",
					c.in, name, data, pre, post, ok, c.want.name, c.want.data, c.want.pre, c.want.post, c.want.ok)
			}
		})
	}
}
