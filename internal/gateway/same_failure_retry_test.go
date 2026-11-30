package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// A relay may answer a 5xx with the reply frame itself, or with an error
// whose message carries the frame it could not read: ghcp, a Copilot
// relay, answered 502 {"error":{"type":"upstream_error","message":"Copilot
// gave no error message; raw upstream frame: {…\"finish_reason\":\"error\"…}"}}
// (11-30, the reporter's ~/.config/owl/usage.jsonl at 19:12).
const (
	relayFrameInMessage = `{"error":{"type":"upstream_error","message":"Copilot gave no error message; raw upstream frame: {\"choices\":[{\"finish_reason\":\"error\",\"index\":0,\"message\":{\"role\":\"assistant\",\"content\":\"\"}}],\"usage\":{\"completion_tokens\":2092,\"prompt_tokens\":216323,\"total_tokens\":218415}}"}}`
	relayFrameAsBody    = `{"choices":[{"finish_reason":"error","index":0,"message":{"role":"assistant","content":""}}],"usage":{"completion_tokens":2092,"prompt_tokens":216323,"total_tokens":218415}}`
	relayFinishFailed   = `{"error":{"type":"api_error","message":"relay: the reply ended with finish_reason \"error\""}}`
	plain502Body        = `{"error":{"message":"down"}}`
	emptyReplyBody      = `{"error":{"message":"relay: ` + emptyReply + `"}}`
)

// relayProvider saves one custom provider of a key, answered on Chat
// Completions by u, as the reporter's ghcp is: a Claude Code request to
// /v1/messages is translated to /chat/completions.
func relayProvider(t *testing.T, u *busyUpstream, patience int) *Server {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(u)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "relay", Key: "k", Models: []string{"m"}, Chat: up.URL + "/v1", Patience: patience}); err != nil {
		t.Fatal(err)
	}
	return New()
}

func relayAsk(model string, stream bool) string {
	s := "false"
	if stream {
		s = "true"
	}
	return `{"model":"` + model + `","max_tokens":10,"stream":` + s + `,"messages":[{"role":"user","content":"hi"}]}`
}

// relayGroup saves providers a and b as an ordered group, each answered by
// its own upstream.
func relayGroup(t *testing.T, a, b *busyUpstream) {
	t.Helper()
	fresh(t)
	for id, u := range map[string]*busyUpstream{"a": a, "b": b} {
		up := httptest.NewServer(u)
		t.Cleanup(up.Close)
		if err := provider.Save(provider.Provider{ID: id, Name: strings.ToUpper(id), Key: "k", Models: []string{"m"}, Chat: up.URL + "/v1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
}

// askRelay posts what Claude Code's SDK sends and returns the status and
// the body's words.
func askRelay(t *testing.T, s *Server, model string, stream bool) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(relayAsk(model, stream))))
	return rec.Code, rec.Body.String()
}

// A 5xx whose body is a reply frame the model ended with finish_reason
// "error" — owl's own words or a relay's wrapped frame — is about the
// request, not the account (#1221, #2471). The prompt and its reasoning
// were already spent, so the same candidate is asked once more, never as
// often as an outage, and no patience round asks it: two asks at most.
func TestFinishFailedFrameIsAskedOnceMore(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		told string
	}{
		{"relay's wrapped frame", relayFrameInMessage, "Copilot gave no error message"},
		{"the frame itself", relayFrameAsBody, "finish_reason"},
		{"owl's finishFailed words", relayFinishFailed, "the reply ended with finish_reason"},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := &busyUpstream{replies: []busyReply{{code: http.StatusBadGateway, body: c.body}}}
			s := relayProvider(t, u, 0)
			code, body := askRelay(t, s, "relay/m", true)
			if n := u.asked(); n != 2 {
				t.Errorf("relay asked %d times, want 2 (the first and one more)", n)
			}
			if code != http.StatusBadGateway || !strings.Contains(body, c.told) {
				t.Fatalf("%d %s", code, body)
			}
			if r := lastRoute(s); len(r.Tries) != 2 || r.Tries[0].Fail != failOther || r.Tries[0].Rest != nil {
				t.Fatalf("tries: %+v", r.Tries)
			}
		})
	}
}

// In a group the wrapped frame is the request's too: the next member is
// asked once, and the member that failed doesn't rest (a plain 5xx's
// cooldown would have set it aside). The relay's own words are what the
// agent is told if nobody answers.
func TestFinishFailedFrameInAGroupGoesToTheNextOnce(t *testing.T) {
	a := &busyUpstream{replies: []busyReply{{code: http.StatusBadGateway, body: relayFrameInMessage}}}
	b := &busyUpstream{replies: []busyReply{{code: 200, body: chatStreamOK}}}
	relayGroup(t, a, b)
	s := New()
	code, body := askRelay(t, s, "group/g", true)
	if code != 200 || !strings.Contains(body, "from b") {
		t.Fatalf("%d %s", code, body)
	}
	if a.asked() != 1 || b.asked() != 1 {
		t.Fatalf("a asked %d, b asked %d; want 1 each", a.asked(), b.asked())
	}
	if r := lastRoute(s); len(r.Tries) != 2 || r.Tries[0].Fail != failOther || r.Tries[0].Rest != nil {
		t.Fatalf("tries: %+v", r.Tries)
	}
}

// A 5xx that isn't a reply frame is a moment's trouble as before: the
// same-one retries and then the lone provider's patience (the tests'
// 1ms pauses reach the rounds' backstop first).
func TestPlain502KeepsItsRetries(t *testing.T) {
	u := &busyUpstream{replies: []busyReply{{code: http.StatusBadGateway, body: plain502Body}}}
	s := relayProvider(t, u, 0)
	code, body := askRelay(t, s, "relay/m", true)
	want := 1 + lastRetries + replanRounds
	if n := u.asked(); n != want {
		t.Errorf("relay asked %d times, want %d", n, want)
	}
	if code != http.StatusBadGateway || !strings.Contains(body, "down") {
		t.Fatalf("%d %s", code, body)
	}
}

// finish_reason "error" is read where a reply frame has it: the top
// level's choices, or a relay's message after "raw upstream frame:". Any
// other field, a frame that doesn't parse, or the words in another place
// prove nothing, and the 5xx is retried as before: the same count as
// TestPlain502KeepsItsRetries.
func TestFinishFailedOnlyFromAReplyFrame(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"finish_reason in another field", `{"meta":{"finish_reason":"error"},"error":{"message":"down"}}`},
		{"a frame with no error", `{"choices":[{"finish_reason":"stop","index":0}]}`},
		{"a message that names a frame but isn't one", `{"error":{"message":"raw upstream frame: not-json"}}`},
		{"a frame's note quoted in a choice", `{"error":{"message":"raw upstream frame: {\"choices\":[{\"note\":{\"finish_reason\":\"error\"}}]}"}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := &busyUpstream{replies: []busyReply{{code: http.StatusBadGateway, body: c.body}}}
			s := relayProvider(t, u, 0)
			code, body := askRelay(t, s, "relay/m", true)
			want := 1 + lastRetries + replanRounds
			if n := u.asked(); n != want {
				t.Errorf("asked %d times, want %d: a non-frame 5xx keeps its retries", n, want)
			}
			if code != http.StatusBadGateway {
				t.Fatalf("%d %s", code, body)
			}
		})
	}
}

// A reply that said nothing is asked once more in place (fwxkogaia on X,
// #1221): the same candidate again, and no patience round after it.
func TestEmptyReplyIsAskedOnceMoreAndNoMore(t *testing.T) {
	u := &busyUpstream{replies: []busyReply{{code: http.StatusBadGateway, body: emptyReplyBody}}}
	s := relayProvider(t, u, 0)
	code, body := askRelay(t, s, "relay/m", true)
	if n := u.asked(); n != 2 {
		t.Errorf("relay asked %d times, want 2", n)
	}
	if code != http.StatusBadGateway || !strings.Contains(body, emptyReply) {
		t.Fatalf("%d %s", code, body)
	}
	if r := lastRoute(s); len(r.Tries) != 2 {
		t.Fatalf("tries: %+v", r.Tries)
	}
}
