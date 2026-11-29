// Package sse reads a server-sent event stream: where an event ends, the
// whole comment and blank lines before it, and the one JSON data line of
// an event.
//
// A stream is what the HTML standard's server-sent events section says:
// a line ends with LF, CRLF or CR, and a blank line (two line endings)
// ends an event. The callers here split an event's lines on LF, so CR
// alone is no line ending to them; the blank lines read here are LF twice,
// CRLF twice, and the two mixed, which is what every vendor's stream
// sends.
package sse

import (
	"bytes"
	"strings"
)

// CommentLines is how long the whole comment lines (": keepalive") and
// blank lines at the start of b are: b starts where an event does, so
// none of them is part of one.
func CommentLines(b []byte) int {
	n := 0
	for n < len(b) && (b[n] == ':' || b[n] == '\n' || b[n] == '\r') {
		i := bytes.IndexByte(b[n:], '\n')
		if i < 0 || b[n] == '\r' && i != 1 {
			break
		}
		n += i + 1
	}
	return n
}

// EventEnd is where the first whole event in b ends, or -1: at the blank
// line that ends it, two line endings, LF or CRLF or one of each.
func EventEnd(b []byte) int {
	for i := 0; i+1 < len(b); i++ {
		if b[i] != '\n' {
			continue
		}
		if b[i+1] == '\n' {
			return i + 2
		}
		if b[i+1] == '\r' && i+2 < len(b) && b[i+2] == '\n' {
			return i + 3
		}
	}
	return -1
}

// SplitEvent finds the one data line of an event that has JSON in it:
// what comes before the JSON, the JSON, and what comes after it. JSON is
// an object or an array; a caller that takes objects only checks the
// value's first byte itself.
func SplitEvent(ev []byte) (name string, data, pre, post []byte, ok bool) {
	lines := bytes.SplitAfter(ev, []byte("\n"))
	at := -1
	off := 0
	for i, l := range lines {
		t := bytes.TrimRight(l, "\r\n")
		switch {
		case bytes.HasPrefix(t, []byte("event:")):
			name = strings.TrimSpace(string(t[6:]))
		case bytes.HasPrefix(t, []byte("data:")):
			if at >= 0 {
				return "", nil, nil, nil, false // data over more than one line
			}
			at = i
		}
		if at < 0 {
			off += len(l)
		}
	}
	if at < 0 {
		return "", nil, nil, nil, false
	}
	l := lines[at]
	t := bytes.TrimRight(l, "\r\n")
	start := 5
	if len(t) > 5 && t[5] == ' ' {
		start = 6
	}
	d := t[start:]
	// SSE removes one space after the colon, not every one: what is left
	// before the value belongs to it, and JSON allows whitespace there.
	v := bytes.TrimLeft(d, " \t")
	if len(v) == 0 || v[0] != '{' && v[0] != '[' {
		return "", nil, nil, nil, false
	}
	return name, d, ev[:off+start], ev[off+len(t):], true
}
