package provider

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/istoo/owl/internal/catalog"
)

// TestAutoModeReviewedRoutes: the models whose requests can carry auto
// mode's review to Anthropic, the rule Claude Code's wiring turns the
// review off by while none of them is behind owl (1EFLOPS on X): the
// Claude subscription, a Claude model under any vendor's spelling of it,
// and Anthropic's own API. Codex, DeepSeek's Anthropic API and an
// OpenAI-compatible relay's GPT are not.
func TestAutoModeReviewedRoutes(t *testing.T) {
	sub := Provider{ID: "claude", Account: &Account{Agent: "claude", User: "u"}}
	codex := Provider{ID: "codex", Account: &Account{Agent: "codex", User: "u"}}
	anthropic := Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	deepseek := Provider{ID: "ds", Anthropic: "https://api.deepseek.com/anthropic", Key: "k"}
	// another vendor's subscription or a plugin serves Claude models as
	// its own service: Copilot turns the safeguards away (#1756), Kiro and
	// Cursor translate the request, and none answers with a review
	copilot := Provider{ID: "copilot", Anthropic: "https://api.githubcopilot.com", Account: &Account{Agent: "copilot", User: "u"}}
	kiro := Provider{ID: "kiro", Account: &Account{Agent: "kiro", User: "u"}}
	plugin := Provider{ID: "x-plugin", Account: &Account{Agent: "plugin", User: "u"}}
	pluginOnAnthropic := Provider{ID: "y-plugin", Anthropic: "https://api.anthropic.com", Account: &Account{Agent: "plugin", User: "u"}}
	for _, c := range []struct {
		p     Provider
		model string
		want  bool
	}{
		{sub, "claude-opus-4-8", true},
		{sub, "", true},
		{anthropic, "claude-sonnet-5", true},
		{anthropic, "some-new-name", true},
		{relay, "anthropic/claude-sonnet-5", true},
		{relay, "us.anthropic.claude-opus-4-8-v1:0", true},
		{relay, "claude-opus-4-8@20260101", true},
		{codex, "gpt-6.1-sol", false},
		{deepseek, "deepseek-v4", false},
		{relay, "openai/gpt-6", false},
		{relay, "claudette-7", false},
		{copilot, "claude-sonnet-5", false},
		{kiro, "claude-sonnet-5", false},
		{plugin, "claude-opus-4-8", false},
		{pluginOnAnthropic, "claude-opus-4-8", true},
	} {
		if got := AutoModeReviewed(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// TestAutoModeReviewableAsksOnMessages: what Claude Code's wiring keeps
// the review on for (nexnull on Discord) is a reviewed model that is asked
// on the Messages API. A Claude model on a relay with only a Chat URL is
// translated, and a translation carries no safeguards and gets no
// results back, so it is not; the Claude subscription, Anthropic's API, a
// relay's or Bedrock's Anthropic endpoint are.
func TestAutoModeReviewableAsksOnMessages(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sub := Provider{ID: "claude", Account: &Account{Agent: "claude", User: "u"}}
	anthropic := Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	chatOnly := Provider{ID: "cr", Chat: "https://relay.example/v1", Key: "k"}
	bedrock := Provider{ID: "bedrock", Preset: "bedrock", Anthropic: "https://bedrock-runtime.us-east-1.amazonaws.com", Key: "k"}
	for _, c := range []struct {
		p     Provider
		model string
		want  bool
	}{
		{sub, "claude-opus-4-8", true},
		{anthropic, "claude-sonnet-5", true},
		{relay, "anthropic/claude-sonnet-5", true},
		{bedrock, "us.anthropic.claude-opus-4-8-v1:0", true},
		{chatOnly, "claude-sonnet-5", false},
		{chatOnly, "deepseek-v4.1-flash", false},
		{relay, "openai/gpt-6", false},
	} {
		if got := AutoModeReviewable(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// TestAutoModeAnsweredOnlyWhereResultsComeBack: Claude Code 2.1.322 with
// its telemetry off refuses every action whose reply has no
// safeguard_results (JoyYoung2Lucky on X), so the wiring keeps the review
// on only where they surely come back: Anthropic's own API and the Claude
// subscription. A relay or Bedrock is sent the safeguards but may drop the
// results; another vendor's subscription isn't sent them.
func TestAutoModeAnsweredOnlyWhereResultsComeBack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sub := Provider{ID: "claude", Account: &Account{Agent: "claude", User: "u"}}
	copilot := Provider{ID: "copilot", Anthropic: "https://api.githubcopilot.com", Account: &Account{Agent: "copilot", User: "u"}}
	anthropic := Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	bedrock := Provider{ID: "bedrock", Preset: "bedrock", Anthropic: "https://bedrock-runtime.us-east-1.amazonaws.com", Key: "k"}
	ds := Provider{ID: "deepseek", Anthropic: "https://api.deepseek.com/anthropic", Key: "k"}
	for _, c := range []struct {
		p     Provider
		model string
		want  bool
	}{
		{sub, "claude-opus-4-8", true},
		{anthropic, "claude-sonnet-5", true},
		{relay, "anthropic/claude-sonnet-5", false},
		{bedrock, "us.anthropic.claude-opus-4-8-v1:0", false},
		{copilot, "claude-sonnet-5", false},
		{ds, "deepseek-v4.1-flash", false},
	} {
		if got := AutoModeAnswered(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// TestAutoModeGolden compares every answer against the matrix recorded on
// the gateway's code before the move (testdata/automode_golden.json).
func TestAutoModeGolden(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sub := Provider{ID: "claude", Account: &Account{Agent: "claude", User: "u"}}
	codex := Provider{ID: "codex", Account: &Account{Agent: "codex", User: "u"}}
	pluginName := Provider{ID: "x-plugin", Account: &Account{Agent: "plugin", User: "u"}}
	anthropic := Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	chatOnly := Provider{ID: "cr", Chat: "https://relay.example/v1", Responses: "https://relay.example/responses/v1", Key: "k"}
	onChat := Provider{ID: "or-chat-model", Chat: "https://relay2.example/v1", Anthropic: "https://relay2.example/api", Key: "k"}
	bedrock := Provider{ID: "bedrock", Preset: "bedrock", Anthropic: "https://bedrock-runtime.us-east-1.amazonaws.com", Key: "k"}
	vertex := Provider{ID: "vertex", Preset: VertexPreset, Vertex: &Vertex{Project: "acme", Location: "us-central1"}}
	if err := catalog.SaveLive("or-chat-model", "https://relay2.example/v1", []catalog.Model{
		{ID: "claude-sonnet-5", APIs: []string{"chat"}},
	}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id    string
		p     Provider
		model string
	}{
		{"anthropic-official-claude", anthropic, "claude-sonnet-5"},
		{"anthropic-official-other-name", anthropic, "some-new-name"},
		{"anthropic-official-empty-model", anthropic, ""},
		{"relay-claude", relay, "anthropic/claude-sonnet-5"},
		{"relay-bedrock-name", relay, "us.anthropic.claude-opus-4-8-v1:0"},
		{"relay-non-claude", relay, "openai/gpt-6"},
		{"relay-lookalike-name", relay, "claudette-7"},
		{"chat-only-relay-claude", chatOnly, "claude-sonnet-5"},
		{"chat-only-relay-non-claude", chatOnly, "deepseek-v4.1-flash"},
		{"relay-model-on-chat", onChat, "claude-sonnet-5"},
		{"relay-model-unlisted", relay, "claude-opus-4-8"},
		{"subscription-claude", sub, "claude-opus-4-8"},
		{"subscription-codex", codex, "gpt-6.1-sol"},
		{"subscription-plugin-claude-name", pluginName, "claude-opus-4-8"},
		{"bedrock-claude", bedrock, "us.anthropic.claude-opus-4-8-v1:0"},
		{"vertex-claude", vertex, "claude-sonnet-5"},
	}
	type row struct {
		Case       string `json:"case"`
		Model      string `json:"model"`
		Reviewed   bool   `json:"reviewed"`
		Reviewable bool   `json:"reviewable"`
		Answered   bool   `json:"answered"`
	}
	b, err := os.ReadFile("testdata/automode_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden []row
	if err := json.Unmarshal(b, &golden); err != nil {
		t.Fatal(err)
	}
	want := map[string]row{}
	for _, r := range golden {
		want[r.Case] = r
	}
	if len(golden) != len(cases) {
		t.Fatalf("golden has %d rows, the test %d cases", len(golden), len(cases))
	}
	for _, c := range cases {
		w, ok := want[c.id]
		if !ok {
			t.Errorf("%s: no golden row", c.id)
			continue
		}
		if w.Model != c.model {
			t.Errorf("%s: golden model %q, the case %q", c.id, w.Model, c.model)
		}
		if got := AutoModeReviewed(c.p, c.model); got != w.Reviewed {
			t.Errorf("%s: AutoModeReviewed = %v, want %v", c.id, got, w.Reviewed)
		}
		if got := AutoModeReviewable(c.p, c.model); got != w.Reviewable {
			t.Errorf("%s: AutoModeReviewable = %v, want %v", c.id, got, w.Reviewable)
		}
		if got := AutoModeAnswered(c.p, c.model); got != w.Answered {
			t.Errorf("%s: AutoModeAnswered = %v, want %v", c.id, got, w.Answered)
		}
	}
}
