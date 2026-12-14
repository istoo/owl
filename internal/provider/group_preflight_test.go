package provider

import (
	"testing"
	"time"
)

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
	}, lookup, nil)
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
	}, lookup, nil)
	if len(clean) != 0 {
		t.Fatalf("expected 0 gaps for matched group, got %+v", clean)
	}
}

func TestGroupCapabilityGapsOpensGroupsInAGroup(t *testing.T) {
	lookup := func(prov, model string) MemberCapability {
		switch prov + "/" + model {
		case "p/vision":
			return MemberCapability{Known: true, Images: true, Context: 200000, Output: 64000}
		case "p/text":
			return MemberCapability{Known: true, Images: false, Context: 64000, Output: 8000}
		default:
			return MemberCapability{}
		}
	}
	groups := map[string]Group{
		"vision": {ID: "vision", Members: []string{"p/vision"}},
		"text":   {ID: "text", Members: []string{"p/text"}},
		// A group in a group in a group: the outer one must still see the
		// leaves at the bottom.
		"mid": {ID: "mid", Members: []string{"group/vision", "group/text"}},
	}
	find := func(id string) (Group, bool) {
		g, ok := groups[id]
		return g, ok
	}

	gaps := groupCapabilityGaps(Group{ID: "outer", Members: []string{"group/mid"}}, lookup, find)
	seen := map[string]bool{}
	for _, gap := range gaps {
		seen[gap.Kind] = true
	}
	for _, want := range []string{"vision", "context", "output"} {
		if !seen[want] {
			t.Errorf("expected %q capability gap from nested members, got %+v", want, gaps)
		}
	}
}

func TestGroupCapabilityGapsStopsAtAGroupLoop(t *testing.T) {
	groups := map[string]Group{
		"a": {ID: "a", Members: []string{"group/b", "p/vision"}},
		"b": {ID: "b", Members: []string{"group/a", "p/text"}},
	}
	find := func(id string) (Group, bool) {
		g, ok := groups[id]
		return g, ok
	}
	lookup := func(prov, model string) MemberCapability {
		switch prov + "/" + model {
		case "p/vision":
			return MemberCapability{Known: true, Images: true}
		case "p/text":
			return MemberCapability{Known: true, Images: false}
		}
		return MemberCapability{}
	}

	done := make(chan []CapabilityGap, 1)
	go func() {
		done <- groupCapabilityGaps(Group{ID: "a", Members: []string{"group/b", "p/vision"}}, lookup, find)
	}()
	select {
	case gaps := <-done:
		if len(gaps) == 0 {
			t.Fatalf("expected the leaves of a looped pair to be compared, got none")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("groupCapabilityGaps did not return on a group loop")
	}
}

func TestGroupCapabilityGapsSkipsOffMembers(t *testing.T) {
	lookup := func(prov, model string) MemberCapability {
		switch prov + "/" + model {
		case "anthropic/claude-opus-4-6":
			return MemberCapability{Known: true, Images: true, Context: 200000, Output: 64000}
		case "openai/gpt-5":
			return MemberCapability{Known: true, Images: true, Context: 256000, Output: 64000}
		case "deepseek/deepseek-chat":
			return MemberCapability{Known: true, Images: false, Context: 64000, Output: 8000}
		default:
			return MemberCapability{}
		}
	}
	gaps := groupCapabilityGaps(Group{
		ID:      "mostly-vision",
		Members: []string{"anthropic/claude-opus-4-6", "openai/gpt-5", "deepseek/deepseek-chat"},
		Off:     []string{"deepseek/deepseek-chat"},
	}, lookup, nil)
	if len(gaps) != 0 {
		t.Fatalf("off member reported capability gaps: %+v", gaps)
	}
}
