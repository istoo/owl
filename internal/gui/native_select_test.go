package gui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// nativeSelectAllowed names a page file that may use a native <select>,
// and why. Empty while the page draws its menus itself: an entry is a
// hole.
var nativeSelectAllowed = map[string]string{}

// TestNoNativeSelect fails when the page's scripts or HTML use a native
// <select> (or createElement("select")): the GUI's menus are drawn by the
// page so they follow its theme, keys and language; a native control
// renders differently in each engine and bypasses them. Comments that
// talk about <select> are not a use.
func TestNoNativeSelect(t *testing.T) {
	hits, err := nativeSelects("assets")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var unexpected, stale []string
	for _, hit := range hits {
		file := hit
		if i := strings.Index(hit, ": "); i >= 0 {
			file = hit[:i]
		}
		if _, ok := nativeSelectAllowed[file]; ok {
			seen[file] = true
			continue
		}
		unexpected = append(unexpected, hit)
	}
	for file, why := range nativeSelectAllowed {
		if !seen[file] {
			stale = append(stale, file+" ("+why+"): no longer matches; drop the entry")
		}
	}
	sort.Strings(unexpected)
	sort.Strings(stale)
	if len(unexpected) > 0 {
		t.Errorf("the page uses a native <select>, which does not follow the page's theme, keys or language; draw the menu with the page's own controls:\n\t%s", strings.Join(unexpected, "\n\t"))
	}
	if len(stale) > 0 {
		t.Errorf("a nativeSelectAllowed entry no longer matches; drop it:\n\t%s", strings.Join(stale, "\n\t"))
	}
}

// TestNativeSelectsHoldsEachCase holds the scan: a <select> in code or a
// createElement("select") is a hit, the same text in a comment or a string
// that only mentions it is not, and the line number names the match.
func TestNativeSelectsHoldsEachCase(t *testing.T) {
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
	write("a.js", "// a comment about <select>\nconst x = 1;\n/* <select> and createElement(\"select\") */\n")
	write("b.js", "const s = \"<select>\";\n")
	write("c.js", "document.createElement('select');\n")
	write("d.js", "// createElement(\"select\") in a comment\n")
	write("e.html", "<!-- <select> -->\n<p>ok</p>\n")
	write("f.html", "<div>\n<select name=\"x\"></select>\n</div>\n")
	got, err := nativeSelects(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"b.js:1: <select",
		"c.js:1: createElement('select')",
		"f.html:2: <select",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// nativeSelects lists each native <select> or createElement("select") in
// the .js and .html files under root, as rel:line: matched text, after
// taking comments out. A page's own menu code says <select> in comments,
// which is why the text is stripped first.
func nativeSelects(root string) ([]string, error) {
	open := regexp.MustCompile(`<select\b`)
	created := regexp.MustCompile(`createElement\s*\(\s*['"]select['"]\s*\)`)
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".js" && ext != ".html" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := stripJSComments(string(b))
		if ext == ".html" {
			text = stripHTMLComments(text)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{open, created} {
			for _, i := range re.FindAllStringIndex(text, -1) {
				out = append(out, filepath.ToSlash(rel)+":"+itoaLine(text, i[0])+": "+text[i[0]:i[1]])
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// itoaLine is the 1-based line number of offset in text.
func itoaLine(text string, offset int) string {
	n := 1
	for i := 0; i < offset && i < len(text); i++ {
		if text[i] == '\n' {
			n++
		}
	}
	return strconv.Itoa(n)
}

// stripJSComments blanks // and /* */ comments, keeping every newline so a
// match's line is the file's line. Strings are skipped, so a URL's // is
// not a comment; a template literal is treated as one string (its
// ${...} expressions are not scanned, which can only miss a <select> there,
// and none is drawn inside a template in owl's page).
func stripJSComments(src string) string {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	const (
		normal = iota
		single
		double
		template
		lineComment
		blockComment
	)
	state := normal
	for i := 0; i < len(b); i++ {
		c := b[i]
		next := byte(0)
		if i+1 < len(b) {
			next = b[i+1]
		}
		switch state {
		case normal:
			switch {
			case c == '/' && next == '/':
				state = lineComment
				out = append(out, ' ', ' ')
				i++
				continue
			case c == '/' && next == '*':
				state = blockComment
				out = append(out, ' ', ' ')
				i++
				continue
			case c == '\'':
				state = single
			case c == '"':
				state = double
			case c == '`':
				state = template
			}
			out = append(out, c)
		case single, double:
			if c == '\\' && i+1 < len(b) {
				out = append(out, c, b[i+1])
				i++
				continue
			}
			if (state == single && c == '\'') || (state == double && c == '"') {
				state = normal
			}
			out = append(out, c)
		case template:
			if c == '\\' && i+1 < len(b) {
				out = append(out, c, b[i+1])
				i++
				continue
			}
			if c == '`' {
				state = normal
			}
			out = append(out, c)
		case lineComment:
			if c == '\n' {
				state = normal
				out = append(out, c)
			} else {
				out = append(out, ' ')
			}
		case blockComment:
			if c == '*' && next == '/' {
				state = normal
				out = append(out, ' ', ' ')
				i++
			} else if c == '\n' {
				out = append(out, c)
			} else {
				out = append(out, ' ')
			}
		}
	}
	return string(out)
}

// stripHTMLComments blanks <!-- --> comments, keeping newlines.
func stripHTMLComments(src string) string {
	out := []byte(src)
	for {
		start := strings.Index(string(out), "<!--")
		if start < 0 {
			break
		}
		end := strings.Index(string(out[start+4:]), "-->")
		if end < 0 {
			end = len(out) - start - 4
		} else {
			end += 3
		}
		for i := start; i < start+4+end; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	return string(out)
}
