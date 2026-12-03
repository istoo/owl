package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/gateway"
	"github.com/istoo/owl/internal/gwaddr"
)

// ljlwlcz on X: the first update from a owl older than gateway.json
// finds no record, looked at 3425 and said "isn't running" while the
// service ran on 10100. Without a record it looks where such a owl runs.
func TestUpdateFindsAOwlThatWroteNoRecord(t *testing.T) {
	fakeServing(t, 4242) // sandbox HOME, no record, OWL_ADDR unset
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"name":"owl","version":"v0.1.3600"}`)
	}))
	defer ts.Close()
	oldProbe, oldCands := updateProbe, updateCandidates
	t.Cleanup(func() { updateProbe, updateCandidates = oldProbe, oldCands })
	updateProbe = func(u string) bool { return gateway.ServedAt(u).Running }
	updateCandidates = func() []string { return []string{"http://127.0.0.1:1", ts.URL} }

	if got := updateBase(""); got != ts.URL {
		t.Errorf("no record, the service on another port: %q, want %q", got, ts.URL)
	}
	if got := updateBase("http://127.0.0.1:7"); got != "http://127.0.0.1:7" {
		t.Errorf("--addr is the user's word: %q", got)
	}
	t.Setenv("OWL_ADDR", "127.0.0.1:9")
	if got := updateBase(""); got != gwaddr.URL() {
		t.Errorf("OWL_ADDR is the user's word: %q", got)
	}
	// nothing answers anywhere: the address the command knew
	t.Setenv("OWL_ADDR", "")
	updateCandidates = func() []string { return []string{"http://127.0.0.1:1"} }
	if got := updateBase(""); got != gateway.ClientURL() {
		t.Errorf("nothing running: %q", got)
	}
}

// --force reaches the running owl, and its answer is told plainly: a
// forced restart, a bounded wait with its minutes, and an old owl that
// ignored --force.
func TestUpdateForceAndTheBoundedWaitAreSaid(t *testing.T) {
	var reply gateway.RestartReply
	var body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		json.NewEncoder(w).Encode(reply)
	}))
	defer ts.Close()

	reply = gateway.RestartReply{State: "restarting", Version: "v0.1.1", Forced: true}
	if got := restartAsk(ts.URL, "v0.1.2", true); !strings.Contains(got, "whatever it has in flight") || !strings.Contains(body, `"force":true`) {
		t.Errorf("forced: %q (asked %s)", got, body)
	}
	reply = gateway.RestartReply{State: "waiting", Version: "v0.1.1", Busy: &gateway.Busy{Requests: 3}, Drain: 600}
	got := restartAsk(ts.URL, "v0.1.2", false)
	if !strings.Contains(got, "3 request(s)") || !strings.Contains(got, "10 min at the latest") || !strings.Contains(got, "--force") || !strings.Contains(body, `"force":false`) {
		t.Errorf("bounded wait: %q (asked %s)", got, body)
	}
	reply = gateway.RestartReply{State: "waiting", Version: "v0.1.1", Busy: &gateway.Busy{Requests: 3}}
	if got := restartAsk(ts.URL, "v0.1.2", true); !strings.Contains(got, "too old to know --force") {
		t.Errorf("an old owl that ignores --force: %q", got)
	}
	rest, _, _, force, err := updateFlagsForce([]string{"update", "--force"})
	if err != nil || !force || len(rest) != 1 {
		t.Errorf("--force parsed as %v %v %v", rest, force, err)
	}
}
