package provider

import (
	"fmt"
	"slices"
	"strings"

	"github.com/istoo/owl/internal/catalog"
)

// CapabilityGap describes a concrete capability mismatch between members of a
// routing group that could cause fallback errors (e.g. an image turn failing
// over to a text-only member, or a long conversation overflowing a smaller
// member's context window).
type CapabilityGap struct {
	Kind    string   `json:"kind"`              // "vision" | "context" | "output"
	Summary string   `json:"summary"`           // human-readable explanation
	Members []string `json:"members,omitempty"` // affected member specs
}

// MemberCapability holds the capability metadata inspected by GroupCapabilityGaps.
type MemberCapability struct {
	Known   bool
	Images  bool
	Context int
	Output  int
}

// GroupCapabilityGaps inspects a routing group's leaf members using catalog
// knowledge and reports capability cliffs between them. A group in it is
// opened too, so its members are compared as the outer group's.
func GroupCapabilityGaps(g Group) []CapabilityGap {
	// Read the groups once, and only when a group in g is met, so a flat
	// group costs nothing extra. They are only read here.
	var all []Group
	read := false
	find := func(id string) (Group, bool) {
		if !read {
			all, read = sharedGroups(), true
		}
		return groupOf(all, id)
	}
	return groupCapabilityGaps(g, defaultMemberCapability, find)
}

func defaultMemberCapability(pid, mid string) MemberCapability {
	ctx := catalog.ContextOf(mid)
	out := catalog.OutputOf(mid)
	known := catalog.Knows(mid) || ctx > 0 || out > 0
	if !known {
		for _, m := range catalog.ProviderShared(pid) {
			if strings.EqualFold(m.ID, mid) {
				known = true
				if ctx == 0 {
					ctx = m.Context
				}
				if out == 0 {
					out = m.Output
				}
				return MemberCapability{Known: true, Images: m.Images, Context: ctx, Output: out}
			}
		}
	}
	return MemberCapability{
		Known:   known,
		Images:  catalog.SeesImages(mid),
		Context: ctx,
		Output:  out,
	}
}

func groupCapabilityGaps(g Group, lookup func(pid, mid string) MemberCapability, find func(id string) (Group, bool)) []CapabilityGap {
	type spec struct {
		member string
		cap    MemberCapability
	}
	var specs []spec
	seen := map[string]bool{}
	// walk collects the leaves of g, opening each group in it as membersFound
	// does: a group that is gone or switched off adds nothing, a group already
	// on the path is cut (a loop), and nesting stops at maxNest.
	var walk func(g Group, in []string)
	walk = func(g Group, in []string) {
		for _, m := range g.Members {
			ref := strings.TrimSpace(m)
			if ref == "" || g.IsOff(ref) {
				continue
			}
			if gid, ok := strings.CutPrefix(ref, GroupPrefix); ok {
				if find == nil || slices.Contains(in, gid) || len(in) >= maxNest {
					continue
				}
				sub, ok := find(gid)
				if !ok || sub.Disabled {
					continue
				}
				walk(sub, append(slices.Clone(in), gid))
				continue
			}
			if seen[ref] {
				continue
			}
			seen[ref] = true
			modelRef, _ := MemberEffort(ref)
			pid, mid, ok := strings.Cut(modelRef, "/")
			if !ok || pid == "" || mid == "" {
				continue
			}
			c := lookup(pid, mid)
			if !c.Known {
				continue
			}
			specs = append(specs, spec{member: ref, cap: c})
		}
	}
	walk(g, []string{g.ID})
	if len(specs) < 2 {
		return nil
	}

	var gaps []CapabilityGap

	// 1. Vision mismatch
	var withImg, withoutImg []string
	for _, sp := range specs {
		if sp.cap.Images {
			withImg = append(withImg, sp.member)
		} else {
			withoutImg = append(withoutImg, sp.member)
		}
	}
	if len(withImg) > 0 && len(withoutImg) > 0 {
		gaps = append(gaps, CapabilityGap{
			Kind:    "vision",
			Summary: fmt.Sprintf("image-capable members (%d) mixed with text-only members (%s); configure a vision fallback model or split into separate groups", len(withImg), strings.Join(withoutImg, ", ")),
			Members: withoutImg,
		})
	}

	// 2. Context window cliff (>= 2x difference)
	minCtx, maxCtx := 0, 0
	var smallCtx []string
	for _, sp := range specs {
		if sp.cap.Context <= 0 {
			continue
		}
		if minCtx == 0 || sp.cap.Context < minCtx {
			minCtx = sp.cap.Context
		}
		if sp.cap.Context > maxCtx {
			maxCtx = sp.cap.Context
		}
	}
	if minCtx > 0 && maxCtx >= minCtx*2 {
		for _, sp := range specs {
			if sp.cap.Context > 0 && sp.cap.Context*2 <= maxCtx {
				smallCtx = append(smallCtx, sp.member)
			}
		}
		gaps = append(gaps, CapabilityGap{
			Kind:    "context",
			Summary: fmt.Sprintf("context window varies sharply (%dk to %dk tokens); long sessions may overflow smaller members (%s)", minCtx/1000, maxCtx/1000, strings.Join(smallCtx, ", ")),
			Members: smallCtx,
		})
	}

	// 3. Output token cliff (>= 2x difference)
	minOut, maxOut := 0, 0
	var smallOut []string
	for _, sp := range specs {
		if sp.cap.Output <= 0 {
			continue
		}
		if minOut == 0 || sp.cap.Output < minOut {
			minOut = sp.cap.Output
		}
		if sp.cap.Output > maxOut {
			maxOut = sp.cap.Output
		}
	}
	if minOut > 0 && maxOut >= minOut*2 {
		for _, sp := range specs {
			if sp.cap.Output > 0 && sp.cap.Output*2 <= maxOut {
				smallOut = append(smallOut, sp.member)
			}
		}
		gaps = append(gaps, CapabilityGap{
			Kind:    "output",
			Summary: fmt.Sprintf("max output limit varies sharply (%dk to %dk tokens); large replies may truncate on %s", minOut/1000, maxOut/1000, strings.Join(smallOut, ", ")),
			Members: smallOut,
		})
	}

	return gaps
}
