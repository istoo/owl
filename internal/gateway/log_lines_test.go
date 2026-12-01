package gateway

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// TestDebugLineNamesTheCallOnceAndClipsError: OWL_DEBUG's line used to say
// the provider twice and write the whole error, which can be a vendor's
// page. It names the model and its provider once, and cuts the error.
func TestDebugLineNamesTheCallOnceAndClipsError(t *testing.T) {
	var buf bytes.Buffer
	was, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(was)
		log.SetFlags(flags)
	})

	s := New()
	s.debug = true
	s.record(Call{Model: "m", Provider: "p", From: provider.Chat, To: provider.Chat, Status: 500, Error: strings.Repeat("x", 400)})
	got := buf.String()
	if !strings.Contains(got, "m p (chat→chat) 500 0ms ") {
		t.Errorf("the debug line reads %q, want model and provider once", got)
	}
	if strings.Contains(got, "p p") {
		t.Errorf("the debug line names the provider twice: %q", got)
	}
	if strings.Contains(got, strings.Repeat("x", 301)) {
		t.Errorf("the debug line kept more than 300 characters of error: %q", got)
	}
	if !strings.Contains(got, strings.Repeat("x", 300)+"…") {
		t.Errorf("the debug line cut the error somewhere else: %q", got)
	}
}

func TestURLForLogKeepsHostAndPath(t *testing.T) {
	for in, want := range map[string]string{
		"https://bucket.s3.amazonaws.com/a.png?X-Amz-Signature=deadbeef&X-Amz-Expires=60": "bucket.s3.amazonaws.com/a.png",
		"https://ims.example/v1/images/abc?token=secret":                                  "ims.example/v1/images/abc",
		"https://ims.example": "ims.example",
		"not a URL":           "(a URL that doesn't parse)",
		"/relative/path":      "(a URL that doesn't parse)",
	} {
		if got := urlForLog(in); got != want {
			t.Errorf("urlForLog(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLogClipCutsAtACharacter(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"abcdef", 3, "abc…"},
		{"abc", 3, "abc"},
		{strings.Repeat("密", 5), 2, "密密…"},
	} {
		if got := logClip(c.in, c.n); got != c.want {
			t.Errorf("logClip(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}
