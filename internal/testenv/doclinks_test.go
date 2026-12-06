package testenv

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestDocLinkProblemsHoldsEachCase holds DocLinkProblems to what a link
// check owes: a relative target must exist, an anchor must be a heading in
// the target, and URLs, images, inline code and fenced blocks are not
// links. GitHub's anchor rules are checked on the target's headings,
// duplicate headings included.
func TestDocLinkProblemsHoldsEachCase(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("b.md", "# Top\n\n## A Section\n\n## A Section\n")
	write("data.bin", "not markdown")
	write("a.md", strings.Join([]string{
		"# A",
		"[ok](b.md#a-section)",
		"[duplicate](b.md#a-section-1)",
		"[other case](b.md#a-section)",
		"[bad anchor](b.md#no-such-heading)",
		"[missing](c.md)",
		"[external](https://example.com/x.md)",
		"[mail](mailto:someone@example.com)",
		"[absolute](/docs/b.md)",
		"[self](#a)",
		"[self bad](#no-such-heading)",
		"[binary](data.bin#ignored)",
		"![image](missing.png)",
		"`[inline code](missing.md)`",
		"",
		"```",
		"[fenced](missing.md)",
		"```",
		"",
	}, "\n"))
	got, err := DocLinkProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, p := range got {
		lines = append(lines, p.Source+" "+p.Target)
	}
	want := []string{
		"a.md #no-such-heading",
		"a.md b.md#no-such-heading",
		"a.md c.md",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("got %q, want %q (all: %v)", lines, want, got)
	}
}

// TestGithubSlugHoldsAnchors checks the slug rules a link's #anchor is
// compared against: lower case, punctuation dropped, spaces hyphenated,
// and letters in other scripts kept.
func TestGithubSlugHoldsAnchors(t *testing.T) {
	for heading, want := range map[string]string{
		"Top":                      "top",
		"What an accepted result":  "what-an-accepted-result",
		"`code` and _letters_":     "code-and-letters",
		"Links: [text](gone.md)":   "links-text",
		"中文标题":                     "中文标题",
		"Many  spaces  and  dots.": "many--spaces--and--dots",
	} {
		if got := githubSlug(heading); got != want {
			t.Errorf("githubSlug(%q) = %q, want %q", heading, got, want)
		}
	}
}

// TestFilterDocLinksNamesBothSides holds the pending list's two jobs: a
// problem it does not name is reported, and an entry that no longer names
// a problem is reported too, so the list can't outlive the pages it was
// written for.
func TestFilterDocLinksNamesBothSides(t *testing.T) {
	problems := []docLink{
		{Source: "docs/a.md", Target: "gone.md", Why: "the target does not exist"},
		{Source: "docs/b.md", Target: "../x.md#old", Why: "no such heading in the target"},
	}
	pending := map[docLinkKey]string{
		{"docs/b.md", "../x.md#old"}: "old page, pending",
		{"docs/c.md", "fixed.md"}:    "already fixed, pending",
	}
	unexpected, stale := filterDocLinks(problems, pending)
	if want := []string{"docs/a.md: gone.md (the target does not exist)"}; !reflect.DeepEqual(unexpected, want) {
		t.Errorf("unexpected = %q, want %q", unexpected, want)
	}
	if len(stale) != 1 || !strings.Contains(stale[0], "docs/c.md: fixed.md") || !strings.Contains(stale[0], "no longer broken") {
		t.Errorf("stale = %q, want the docs/c.md entry named as no longer broken", stale)
	}
}

// TestDocLinksCurrent checks this tree's own Markdown against the pending
// list, the check every package using testenv makes after its tests.
func TestDocLinksCurrent(t *testing.T) {
	if err := docLinksHere(); err != nil {
		t.Fatal(err)
	}
}

// TestDocLinkPendingStillFails makes sure the pending list has not
// outlived its pages: every entry must match a broken link today.
func TestDocLinkPendingStillFails(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		t.Fatalf("not inside %s", owlModule)
	}
	problems, err := DocLinkProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]docLinkKey, 0, len(problems))
	for _, p := range problems {
		keys = append(keys, docLinkKey{p.Source, p.Target})
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].source != keys[j].source {
			return keys[i].source < keys[j].source
		}
		return keys[i].target < keys[j].target
	})
	for k := range docLinkPending {
		found := false
		for _, got := range keys {
			if got == k {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("docLinkPending names %s: %s, which is no longer broken: drop it", k.source, k.target)
		}
	}
}

// TestDocLinkProblemsSkipsOtherCheckouts holds that a checkout's own work
// trees (.claude/worktrees, which hold other branches' older pages) are not
// this checkout's prose: with about 170 of them beside the main one, every
// package's run was red on their stale links (12-06).
func TestDocLinkProblemsSkipsOtherCheckouts(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".claude/worktrees/old/docs", ".claude/worktrees/old-2/docs"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(dir), "page.md"), []byte("[gone](missing.md)\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "own.md"), []byte("[gone](missing.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := DocLinkProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Source != "own.md" {
		var sources []string
		for _, p := range got {
			sources = append(sources, p.Source)
		}
		t.Fatalf("problems come from %v; only this checkout's own page is its prose", sources)
	}
}
