package provider

import "testing"

func TestGroupCapabilityGapsDetectsVisionAndContextCliffs(t *testing.T) {
	lookup := func(prov, model string) MemberCapability {
		switch prov + "/" + model {
		case "anthropic/claude-opus-4-6":
			return MemberCapability{Known: true, Images: true, Context: 200000, Output: 64000}
		case "deepseek/deepseek-chat":
			return MemberCapability{Known: true, Images: false, Context: 64000, Output: 8000}
		case "openai/gpt-5":
			return MemberCapability{Known: true, Images: true, Context: 256000, Output: 64000}
		default:
			return MemberCapability{}
		}
	}

	gaps := groupCapabilityGaps(Group{
		ID:      "mixed",
		Members: []string{"anthropic/claude-opus-4-6", "deepseek/deepseek-chat"},
	}, lookup)
	seen := map[string]bool{}
	for _, g := range gaps {
		seen[g.Kind] = true
	}
	for _, want := range []string{"vision", "context", "output"} {
		if !seen[want] {
			t.Errorf("expected %q capability gap in %+v", want, gaps)
		}
	}

	clean := groupCapabilityGaps(Group{
		ID:      "matched",
		Members: []string{"anthropic/claude-opus-4-6", "openai/gpt-5"},
	}, lookup)
	if len(clean) != 0 {
		t.Fatalf("expected 0 gaps for matched group, got %+v", clean)
	}
}
