package steady

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// handWritten are the functions that still build a temp file and rename it
// over in one body, keyed "package.function" as the package's folder names
// it, each with the reason it doesn't go through WriteFile. Anything else
// that does this is a second atomic writer, and one of them is usually
// missing the flush (#1505) or a unique temp name (#18).
var handWritten = map[string]string{
	"internal/catalog.writeWhole":            "sets the bundled file's mtime on the temp before the rename, which WriteFile doesn't",
	"internal/conptypair.write":              "writes ConPTY executables; one in use can fail the rename and is checked by hash after",
	"internal/edit.writeAtomic":              "the edit package's own writer, for another app's config",
	"internal/gateway.Put":                   "the request archive writes a file per call into a date folder of thousands; WriteFile would list it on every write",
	"internal/gateway.keepSignature":         "the signature cache is written per new signature on the request path; pruneSignatures reaps it at a rate",
	"internal/gateway.noteReasonMinter":      "the signature cache is written per new signature on the request path; pruneSignatures reaps it at a rate",
	"internal/gateway.noteSigner":            "the signature cache is written per new signature on the request path; pruneSignatures reaps it at a rate",
	"internal/gui.saveDownload":              "streams the download to disk and picks a free name; its bytes are never whole in memory",
	"internal/library.replaceRTKBinary":      "replaces an executable: the old binary is moved aside and put back if the rename fails",
	"internal/library.copyRTKAside":          "replaces an executable in place through a move-aside",
	"internal/plugin.installDist":            "installs a plugin's tarball, an asset, not owl's state",
	"internal/plugin.unpackDist":             "unpacks a tarball into a directory and renames the directory",
	"internal/sessions.writeCalls":           "streams gob frames and appends to a live shard; the shard folder holds one file per session",
	"internal/sessions.writeCallRevisions":   "writes a revision file per session into a folder of thousands; WriteFile would list it on every write",
	"internal/sessions.writeNew":             "writes another agent's session file, streaming the lines",
	"internal/sessions.editRollout":          "streams another app's Codex rollout line by line (a .zst through the encoder) under Codex's locks; WriteAtomic takes all the bytes",
	"internal/sessions.rewriteCodexProvider": "streams another app's Codex rollout line by line (a .zst through the encoder); WriteAtomic takes all the bytes",
	"internal/sessions.writeCodexWindows":    "writes a window file per session, then lists the folder to prune; WriteFile would list it per write",
	"internal/sessions.writeCache":           "streams the session cache through a 1 MiB buffer",
	"internal/testenv.warmAt":                "a test helper's fake program, not owl's state",
	"internal/update.writeCom":               "writes update's launcher executable, moving the old one aside",
	"internal/update.writeLauncher":          "writes update's launcher executable",
	"internal/update.renamesInto":            "probes whether a folder is on the same filesystem; nothing is kept",
	"internal/usage.logDiskSave":             "streams the log cache's entries as they are encoded",
	"internal/usage.toDisk":                  "streams the request cache's entries as they are encoded",
}

// TestNoHandRolledAtomicWrite fails on a function that both makes a temp
// file or writes one whole, and renames it into place: owl's own files go
// through steady.WriteFile, which flushes first and gives the temp a name
// of its own, and another app's through edit.WriteAtomic. A function that
// must do it by hand goes in handWritten with why, and an entry there for
// a function that no longer does so is stale.
func TestNoHandRolledAtomicWrite(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	check := func(path string, src []byte) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			var temp, rename bool
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				s, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				x, ok := s.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch x.Name + "." + s.Sel.Name {
				case "os.CreateTemp", "ioutil.TempFile", "os.WriteFile":
					temp = true
				case "os.Rename", "steady.Rename":
					rename = true
				}
				return true
			})
			if !temp || !rename {
				continue
			}
			key := pkg + "." + fd.Name.Name
			seen[key] = true
			if handWritten[key] == "" {
				t.Errorf("%s:%d: %s makes a temp file and renames it by hand; use steady.WriteFile for owl's own files, or edit.WriteAtomic for another app's, or add it to handWritten with the reason it can't",
					filepath.ToSlash(rel), fset.Position(fd.Pos()).Line, fd.Name.Name)
			}
		}
	}

	internal := filepath.Join(root, "internal")
	err = filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != internal && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		check(path, b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// the root package: owl's entry point, for a writer that must not slip
	// through because it lives outside internal/
	es, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		check(filepath.Join(root, name), b)
	}

	var stale []string
	for key := range handWritten {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("handWritten entry %s is stale: no function there makes a temp file and renames it; remove the entry", key)
	}
}
