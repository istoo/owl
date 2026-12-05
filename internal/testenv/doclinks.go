package testenv

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// docLinkSkip are folders whose Markdown is not owl's own prose: generated
// or vendored trees (node_modules, third_party), the site's generated
// pages, and fixtures under any testdata. A page whose links point into one
// of them is still checked for the target's existence, but pages in them
// are not scanned.
var docLinkSkip = map[string]bool{
	"node_modules": true, "third_party": true, "site": true, "testdata": true,
	".git": true, "vendor": true,
}

// docLink is one broken relative link: Source is the Markdown file, Target
// the link as written, and Why what is wrong with it.
type docLink struct {
	Source, Target, Why string
}

func (d docLink) String() string { return fmt.Sprintf("%s: %s (%s)", d.Source, d.Target, d.Why) }

// DocLinkProblems lists every relative link under root whose target does
// not exist, or whose #anchor is not a heading in the target Markdown.
// It reads owl's own pages only: the folders in docLinkSkip are left out,
// and a link written as a URL, a mail address or an absolute path is not
// this check's. Every occurrence of the same source and target is one
// problem.
//
// The anchor is GitHub's: the heading's text lowercased, its punctuation
// dropped, and each space turned into a hyphen; a repeated heading gets
// -1, -2 and so on. A link to a folder, or to a file that is not
// Markdown, has no anchor to check.
func DocLinkProblems(root string) ([]docLink, error) {
	var pages []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			if docLinkSkip[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".md") {
			pages = append(pages, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(pages)
	seen := map[string]bool{}
	var out []docLink
	for _, p := range pages {
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		for _, target := range markdownLinkTargets(string(src)) {
			if problem, ok := linkProblem(p, target); ok {
				key := rel + "\x00" + target
				if seen[key] {
					continue
				}
				seen[key] = true
				problem.Source = rel
				out = append(out, problem)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Target < out[j].Target
	})
	return out, nil
}

// markdownLinkTargets lists the targets of inline links in text, skipping
// images, fenced code and inline code. A reference-style link ([text][id])
// is not checked: its target is defined elsewhere in the file, and none of
// owl's pages use one for a relative path.
func markdownLinkTargets(text string) []string {
	fenced := regexp.MustCompile("(?ms)^(?:```|~~~).*?^(?:```|~~~)[^\n]*$")
	text = fenced.ReplaceAllString(text, "")
	inline := regexp.MustCompile("`[^`\n]*`")
	text = inline.ReplaceAllString(text, "")
	comment := regexp.MustCompile("(?s)<!--.*?-->")
	text = comment.ReplaceAllString(text, "")
	link := regexp.MustCompile(`(!?)\[([^\]\n]*)\]\(([^)\n]*)\)`)
	var out []string
	for _, m := range link.FindAllStringSubmatch(text, -1) {
		if m[1] == "!" {
			continue
		}
		t := strings.TrimSpace(m[3])
		if strings.HasPrefix(t, "<") {
			if i := strings.Index(t, ">"); i >= 0 {
				t = t[1:i]
			}
		} else if i := strings.IndexAny(t, " \t"); i >= 0 {
			t = t[:i]
		}
		out = append(out, t)
	}
	return out
}

// linkProblem judges one link written in the Markdown file at page.
func linkProblem(page, target string) (docLink, bool) {
	if target == "" || strings.Contains(target, "://") {
		return docLink{}, false
	}
	for _, scheme := range []string{"mailto:", "tel:", "data:", "javascript:"} {
		if strings.HasPrefix(strings.ToLower(target), scheme) {
			return docLink{}, false
		}
	}
	if strings.HasPrefix(target, "/") {
		return docLink{}, false
	}
	pathPart, fragment, hasFragment := strings.Cut(target, "#")
	pathPart, err := url.PathUnescape(pathPart)
	if err != nil {
		return docLink{Target: target, Why: "the path is not valid percent-encoding"}, true
	}
	if fragment != "" {
		if un, err := url.PathUnescape(fragment); err == nil {
			fragment = un
		}
	}
	if pathPart == "" {
		if !hasFragment || fragment == "" {
			return docLink{}, false
		}
		if !headingAnchors(page)[strings.ToLower(fragment)] {
			return docLink{Target: target, Why: "no such heading in this file"}, true
		}
		return docLink{}, false
	}
	p := filepath.Clean(filepath.Join(filepath.Dir(page), filepath.FromSlash(pathPart)))
	st, err := os.Stat(p)
	if err != nil {
		return docLink{Target: target, Why: "the target does not exist"}, true
	}
	if !hasFragment || fragment == "" || st.IsDir() || !strings.EqualFold(filepath.Ext(p), ".md") {
		return docLink{}, false
	}
	if !headingAnchors(p)[strings.ToLower(fragment)] {
		return docLink{Target: target, Why: "no such heading in the target"}, true
	}
	return docLink{}, false
}

// headingAnchors is the set of GitHub anchors headings in the Markdown at
// path make. A duplicate heading gets -1, -2 after its first.
func headingAnchors(path string) map[string]bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return map[string]bool{}
	}
	fenced := regexp.MustCompile("(?ms)^(?:```|~~~).*?^(?:```|~~~)[^\n]*$")
	text := fenced.ReplaceAllString(string(b), "")
	heading := regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)[ \t]*#*[ \t]*$`)
	anchors := map[string]bool{}
	count := map[string]int{}
	for _, line := range strings.Split(text, "\n") {
		m := heading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		base := githubSlug(m[2])
		if base == "" {
			continue
		}
		n := count[base]
		count[base] = n + 1
		if n > 0 {
			anchors[fmt.Sprintf("%s-%d", base, n)] = true
		} else {
			anchors[base] = true
		}
	}
	return anchors
}

// githubSlug is GitHub's anchor for a heading: its text lowercased, with
// the punctuation dropped and each space turned into a hyphen. Letters and
// digits in any script are kept, as are underscores and hyphens.
func githubSlug(heading string) string {
	heading = regexp.MustCompile(`<[^>]*>`).ReplaceAllString(heading, "")
	heading = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(heading, "$1")
	heading = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(heading, "$1")
	heading = strings.ReplaceAll(heading, "`", "")
	lower := []rune(strings.ToLower(heading))
	var b strings.Builder
	for i, r := range lower {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-':
			b.WriteRune(r)
		case r == '_':
			// GitHub keeps an underscore inside a word and drops it as an
			// emphasis marker at either end (foo_bar stays, _foo_ doesn't).
			if i > 0 && i+1 < len(lower) && wordRune(lower[i-1]) && wordRune(lower[i+1]) {
				b.WriteRune(r)
			}
		case unicode.IsSpace(r):
			b.WriteByte('-')
		}
	}
	return b.String()
}

// wordRune is whether r is a letter or digit, what an underscore must sit
// between to be part of a word rather than emphasis.
func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// docLinkPending names each relative link that was broken when this check
// landed, so the check could run before the page edits did. The value says
// why it is still here. An entry must still fail: once the page is fixed
// (or the file it names is gone), the check fails and the entry is removed.
var docLinkPending = map[docLinkKey]string{
	{"docs/agent-workflow.md", "../LESSONS.md#what-an-accepted-result-teaches"}:                   "LESSONS.md no longer has this heading; the page edit is pending",
	{"docs/subsystems/sync-backup.md", "../../webdav_cli.go"}:                                     "the file moved out of the repository root; the page edit is pending",
	{"docs/subsystems/gui-shell.md", "../../internal/gui/assets/setfeats.js"}:                     "the page is split into setfeats.js and other scripts, which do not exist under that name; pending",
	{"docs/subsystems/gui-shell.md", "../../internal/gui/assets/pvpick.js"}:                       "pvpick.js was moved; the page edit is pending",
	{"docs/subsystems/agent-wiring.md", "../../internal/gui/assets/agentcompact.js"}:              "agentcompact.js was moved; the page edit is pending",
	{"docs/subsystems/agent-wiring.md", "../../internal/gui/assets/agentwindow.js"}:               "agentwindow.js was moved; the page edit is pending",
	{"docs/subsystems/agent-wiring.md", "../../internal/gui/assets/kimisub.js"}:                   "kimisub.js was moved; the page edit is pending",
	{"docs/subsystems/providers-accounts.md", "../../internal/gui/tests/key-price-rate.test.cjs"}: "the GUI test was renamed; the page edit is pending",
	{"docs/subsystems/providers-accounts.md", "../../internal/gui/assets/modellimits.js"}:         "modellimits.js was moved; the page edit is pending",
	{"docs/subsystems/providers-accounts.md", "../../internal/gui/assets/acctexport.js"}:          "acctexport.js was moved; the page edit is pending",
	{"docs/subsystems/gateway-routing.md", "../../internal/gui/assets/routing.js"}:                "routing.js was moved; the page edit is pending",
	{"docs/subsystems/gateway-routing.md", "../../internal/gateway/kiro.go"}:                      "kiro.go moved out of internal/gateway; the page edit is pending",
}

type docLinkKey struct{ source, target string }

// filterDocLinks splits problems into the ones still unexplained and the
// pending entries that no longer fail. Both keep the check honest: a new
// broken link is reported, and an entry that outlived its page is removed.
func filterDocLinks(problems []docLink, pending map[docLinkKey]string) (unexpected, stale []string) {
	seen := map[docLinkKey]bool{}
	for _, p := range problems {
		k := docLinkKey{p.Source, p.Target}
		if _, ok := pending[k]; ok {
			seen[k] = true
			continue
		}
		unexpected = append(unexpected, p.String())
	}
	for k, why := range pending {
		if !seen[k] {
			stale = append(stale, fmt.Sprintf("%s: %s is no longer broken (%s): drop the entry", k.source, k.target, why))
		}
	}
	sort.Strings(unexpected)
	sort.Strings(stale)
	return unexpected, stale
}

// docLinksHere runs DocLinkProblems over this module and applies the
// pending list. It is part of CheckHere, so every package that goes
// through testenv fails on a broken link, not only a run of this package.
func docLinksHere() error {
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	root, module, ok := findModule(dir)
	if !ok || module != owlModule {
		return nil
	}
	problems, err := DocLinkProblems(root)
	if err != nil {
		return fmt.Errorf("relative links: %v", err)
	}
	unexpected, stale := filterDocLinks(problems, docLinkPending)
	var lines []string
	if len(unexpected) > 0 {
		lines = append(lines, "a relative link has no target or no such anchor; fix the link (docs are not edited by this change):\n\t"+strings.Join(unexpected, "\n\t"))
	}
	if len(stale) > 0 {
		lines = append(lines, "a pending broken link is no longer broken; drop its entry from docLinkPending:\n\t"+strings.Join(stale, "\n\t"))
	}
	if len(lines) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(lines, "\n"))
}
