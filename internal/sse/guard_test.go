package sse

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestNoHandWrittenEventSplitters fails on a second copy of this package's
// work outside it. redact, middleware and gateway each grew one, and the
// copies drifted: redact took a JSON array as JSON, middleware took
// objects only, and only gateway knew the mixed blank line. A copy here
// is either
//
//   - a function named eventEnd, commentLines or splitEvent, in any
//     case, or
//   - a function that looks for both blank-line forms, "\n\n" and
//     "\r\n\r\n", which is EventEnd's body written again under another
//     name.
//
// It is a tripwire, not a proof: a copy that renames the function and
// builds its blank lines another way (two bytes compares, say) is not
// seen. The package is one place to read instead of four, and this names
// the drift when it starts again.
func TestNoHandWrittenEventSplitters(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(root, "internal", "sse")
	names := map[string]bool{"eventend": true, "commentlines": true, "splitevent": true}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (path == own || strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" ||
				d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "site" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if names[strings.ToLower(fd.Name.Name)] {
				t.Errorf("%s: %s is a second event splitter; use internal/sse", filepath.ToSlash(rel), fd.Name.Name)
			}
			var lf, crlf bool
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				switch v {
				case "\n\n":
					lf = true
				case "\r\n\r\n":
					crlf = true
				}
				return true
			})
			if lf && crlf {
				t.Errorf("%s: %s searches both blank-line forms itself; use sse.EventEnd", filepath.ToSlash(rel), fd.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
