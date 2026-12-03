package catalog

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestThinkingGolden holds the model-thinking knowledge to what the
// gateway answered before it moved here: testdata/thinking_golden.json was
// recorded on the gateway's own functions (860f3228c).
func TestThinkingGolden(t *testing.T) {
	b, err := os.ReadFile("testdata/thinking_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	type version struct {
		Major int  `json:"major"`
		Minor int  `json:"minor"`
		OK    bool `json:"ok"`
	}
	type modelWant struct {
		AsksAdaptively     bool    `json:"asksAdaptively"`
		AdaptiveThinking   bool    `json:"adaptiveThinking"`
		ThinksOnlyWhenAsks bool    `json:"thinksOnlyWhenAsked"`
		NoXhigh            bool    `json:"noXhigh"`
		ClaudeVersion      version `json:"claudeVersion"`
		GeminiGeneration   int     `json:"geminiGeneration"`
		AdaptiveWithEffort bool    `json:"adaptiveWithEffort"`
		AnthropicModel     bool    `json:"anthropicModel"`
	}
	type effortWant struct {
		EffortOf       string `json:"effortOf"`
		BudgetOf       int    `json:"budgetOf"`
		ThinkingBudget int    `json:"thinkingBudget"`
	}
	var g struct {
		Models         map[string]modelWant  `json:"models"`
		Efforts        map[string]effortWant `json:"efforts"`
		EffortOfBudget map[string]string     `json:"effortOfBudget"`
		ByStrength     map[string][]string   `json:"byStrength"`
		FitEffort      map[string]string     `json:"fitEffort"`
	}
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	for model, want := range g.Models {
		major, minor, ok := ClaudeVersionOf(model)
		got := modelWant{
			AsksAdaptively:     AsksAdaptively(model),
			AdaptiveThinking:   AdaptiveThinking(model),
			ThinksOnlyWhenAsks: ThinksOnlyWhenAsked(model),
			NoXhigh:            NoXhigh(model),
			ClaudeVersion:      version{major, minor, ok},
			GeminiGeneration:   GeminiGeneration(model),
			AdaptiveWithEffort: AdaptiveWithEffort(model),
			AnthropicModel:     AnthropicModel.MatchString(model),
		}
		if got != want {
			t.Errorf("%q: got %+v, want %+v", model, got, want)
		}
	}
	for e, want := range g.Efforts {
		if got := EffortOf(e); got != want.EffortOf {
			t.Errorf("EffortOf(%q) = %q, want %q", e, got, want.EffortOf)
		}
		if got := BudgetOf(e); got != want.BudgetOf {
			t.Errorf("BudgetOf(%q) = %d, want %d", e, got, want.BudgetOf)
		}
		if got := ThinkingBudget(e); got != want.ThinkingBudget {
			t.Errorf("ThinkingBudget(%q) = %d, want %d", e, got, want.ThinkingBudget)
		}
	}
	for n, want := range g.EffortOfBudget {
		i, err := strconv.Atoi(n)
		if err != nil {
			t.Fatalf("golden key %q: %v", n, err)
		}
		if got := EffortOfBudget(i); got != want {
			t.Errorf("EffortOfBudget(%d) = %q, want %q", i, got, want)
		}
	}
	for list, want := range g.ByStrength {
		var efforts []string
		if list != "" {
			efforts = strings.Split(list, ",")
		}
		if got := ByStrength(efforts); !slices.Equal(got, want) {
			t.Errorf("ByStrength(%v) = %v, want %v", efforts, got, want)
		}
	}
	for key, want := range g.FitEffort {
		w, levels, ok := strings.Cut(key, "|")
		if !ok {
			t.Fatalf("golden key %q names no levels", key)
		}
		var lv []string
		if levels != "" {
			lv = strings.Split(levels, ",")
		}
		if got := FitEffort(w, lv); got != want {
			t.Errorf("FitEffort(%q, %v) = %q, want %q", w, lv, got, want)
		}
	}
}
