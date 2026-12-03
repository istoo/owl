package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"
)

// A page's uncaught error or unhandled rejection goes to owl's log
// through POST /api/page-error: the WebView's console is not a file a
// user can send, so a report of "it broke" had nothing to look at. The
// page keeps the two listeners (assets/pageerrors.js) and sends at most
// one report for a place and ten in a minute; this route reads a bounded
// body, checks what it is, and writes one line the log's own scrub masks
// (applog.Scrubbed). It changes nothing, so held's Changed passes it by
// as it does a page-away.
const (
	pageErrorBodyMax    = 48 << 10 // bytes of JSON; a longer body is refused (6296 characters, each up to 6 bytes escaped)
	pageErrorMessageMax = 2000     // characters of the message kept
	pageErrorSourceMax  = 200      // characters of the asset's name kept
	pageErrorStackMax   = 4096     // characters of the stack kept
)

// pageErrorIn is what assets/pageerrors.js sends.
type pageErrorIn struct {
	Kind    string `json:"kind"` // "error" or "rejection"
	Message string `json:"message"`
	Source  string `json:"source"` // the asset's name, no origin or query
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	Stack   string `json:"stack"`
}

func pageError(rw http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(rw, r.Body, pageErrorBodyMax)
	var in pageErrorIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		var too *http.MaxBytesError
		if errors.As(err, &too) {
			http.Error(rw, "the report is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(rw, "the report is not JSON", http.StatusBadRequest)
		return
	}
	if in.Kind != "error" && in.Kind != "rejection" {
		http.Error(rw, `kind is "error" or "rejection"`, http.StatusBadRequest)
		return
	}
	if in.Line < 0 || in.Col < 0 {
		http.Error(rw, "line and col start at 0", http.StatusBadRequest)
		return
	}
	// One line: a body is untrusted input, and a newline in it would let
	// a page forge a log line of its own.
	msg := oneLogLine(clipRunes(in.Message, pageErrorMessageMax))
	source := oneLogLine(clipRunes(in.Source, pageErrorSourceMax))
	stack := oneLogLine(clipRunes(in.Stack, pageErrorStackMax))
	if stack != "" {
		log.Printf("page: %s at %s:%d:%d: %s | %s", in.Kind, source, in.Line, in.Col, msg, stack)
	} else {
		log.Printf("page: %s at %s:%d:%d: %s", in.Kind, source, in.Line, in.Col, msg)
	}
	rw.WriteHeader(http.StatusNoContent)
}

// clipRunes cuts s to n characters, not bytes, so a multi-byte character
// is never cut in two.
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// oneLogLine escapes what would end or forge a log line: \r, \n and the
// other C0 controls, as text.
func oneLogLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
