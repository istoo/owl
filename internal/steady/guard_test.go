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
	"internal/testenv.writeGoroutines":       "a hung test binary's goroutine dump; testenv can't import steady, whose tests import testenv",
	"internal/update.writeCom":               "writes update's launcher executable, moving the old one aside",
	"internal/update.writeLauncher":          "writes update's launcher executable",
	"internal/update.renamesInto":            "probes whether a folder is on the same filesystem; nothing is kept",
	"internal/usage.logDiskSave":             "streams the log cache's entries as they are encoded",
	"internal/usage.toDisk":                  "streams the request cache's entries as they are encoded",
}

// plainWrites are the functions that write a file whole with os.WriteFile
// and don't replace an existing one by a rename, keyed "package.function"
// as the package's folder names it, each with the reason. A file of owl's
// own goes through WriteFile (a unique temp, flushed, renamed), another
// app's config through edit.WriteAtomic (mode and links kept). What is
// left is a file just made, an asset or a script another flow installs,
// a copy set aside that nothing reads, or test helpers.
var plainWrites = map[string]string{
	"internal/agent.crushAt":                  "creates Crush's data file when absent, before edit.SetJSON writes it",
	"internal/agent.save":                     "creates Aside's record when absent, then edit.WriteAtomic writes it",
	"internal/agent.desktopIsoClaudeMake":     "creates an empty settings.json in a folder owl just made, once",
	"internal/agent.clineWrite":               "creates Cline's settings when absent, then edit.SetJSON writes it",
	"internal/agent.copilotJBWrite":           "creates Copilot's byok.json when absent, then edit.SetJSON writes it",
	"internal/agent.dshCredsPut":              "creates dsh's key store when it is empty, then edit.SetYAML writes it",
	"internal/agent.dshSettingsRoute":         "creates dsh's settings when absent, then edit.SetYAML writes it",
	"internal/agent.dshKeepImported":          "keeps an imported settings copy once, in a name checked absent",
	"internal/agent.dshMakeProfile":           "writes a profile dsh hasn't made, in a name checked absent",
	"internal/agent.fetchScript":              "downloads an installer script into a fresh temp file",
	"internal/agent.openClawAt":               "creates OpenClaw's config when absent, then edit.WriteAtomic writes it",
	"internal/agent.penguinIn":                "creates Penguin's config when absent, then edit writes it",
	"internal/agent.DisconnectPreview":        "writes a file into a folder just made for the preview run",
	"internal/agent.copyTop":                  "copies configs into a folder just made for the preview run",
	"internal/agent.moveStashKeys":            "rewrites the stash in the preview run's own folder",
	"internal/agent.wslHung":                  "a marker its reader only Stats; the contents are never read",
	"internal/agent.zcodeRules":               "creates ZCode's config when absent, then edit.WriteAtomic writes it",
	"internal/claudebridge.RunMCP":            "creates the listed marker in the run's own temp folder, once",
	"internal/claudetui.newTap":               "writes tap.js and its output into a folder just made for this helper",
	"internal/claudetui.writeImage":           "writes an image into the helper's own temp folder, under a new name",
	"internal/daemon.Uninstall":               "an empty removed marker its reader only Stats",
	"internal/daemon.private":                 "creates a service file when absent so it is private before edit.WriteAtomic writes it",
	"internal/desktopiso.Add":                 "builds a new app bundle in a folder just made, then renames the folder in",
	"internal/dirent.sync1":                   "a probe file in a folder just made for it",
	"internal/gateway.replaySession":          "a transcript under a session id no one has yet",
	"internal/gateway.startRun":               "run files (tools, callback, prompt) in a folder just made for the run",
	"internal/gateway.cutSessionWhere":        "a transcript under a new session id, before the run starts",
	"internal/gui/genpurposes.main":           "a generator writes the asset it is told to",
	"internal/gui.runningAlready":             "a timestamp marker touched with Chtimes; its contents are empty",
	"internal/gui.keepProvidersSummed":        "creates the file private when absent, then edit.WriteAtomic writes it",
	"internal/imagemcp.film":                  "saves a generated video under a free name",
	"internal/library.writeSkill":             "writes a carried skill into a folder just made for it",
	"internal/library.realInstall":            "writes package.json and .installed in a folder just made for the npm install",
	"internal/library.MemorySkill":            "writes a new skill's SKILL.md into a folder just made",
	"internal/library.copyRTKAside":           "replaces rtk's executable through a move-aside, with a rollback; the binary can be in use",
	"internal/library.CreateSkill":            "writes a new skill's SKILL.md into a folder just made",
	"internal/library.markCopy":               "writes owl's mark into a copy just made",
	"internal/pii/guard.compileCoreML":        "generated Core ML files in a temp folder, compiled then moved",
	"internal/plugin.unpackDist":              "unpacks an asset tarball into a folder just made, then renames the folder",
	"internal/plugin.mendPackageJSON":         "keeps a broken package.json beside it as .broken; nothing reads it",
	"internal/provider.load":                  "keeps an unparsable resets file aside under a new timestamped name",
	"internal/provider.noteResetUsed":         "keeps an unparsable resets file aside under a new timestamped name",
	"internal/sessions.moveCodexPaths":        "writes the move's note into a backup folder just made",
	"internal/sessions.relocateClaudeProject": "stages Claude's files in a folder just made; the manifest goes with them",
	"internal/testenv.warmAt":                 "a test helper's fake program",
	"internal/testenv.writeGoroutines":        "a hung test binary's goroutine dump, the temp half of its own rename; testenv can't import steady",
	"internal/testenv.WriteProgram":           "a test helper's fake program",
	"internal/testenv.StandIns":               "a test helper's fake programs",
	"internal/update.reportStarted":           "an empty handoff marker its reader only Stats",
	"internal/update.writeShim":               "writes the owl.cmd launcher executable, only when its text differs",
	"internal/update.RunElevated":             "a script in a folder just made for this elevated run",
	"internal/update.writeLauncher":           "writes its temp file and renames it; listed in handWritten",
	"internal/update.ForgetOldStaging":        "an empty marker its reader only Stats",
}

// TestNoPlainWholeFileWrite fails on os.WriteFile in a function that isn't
// in plainWrites with why, and on an entry there for a function that no
// longer writes one: a file owl replaces is written through WriteFile, a
// file another app rewrites through edit.WriteAtomic, so a reader never
// sees it half-written and a crash leaves the old one whole.
func TestNoPlainWholeFileWrite(t *testing.T) {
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
			plain := false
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
				if !ok || x.Name != "os" || s.Sel.Name != "WriteFile" {
					return true
				}
				plain = true
				return true
			})
			if !plain {
				continue
			}
			key := pkg + "." + fd.Name.Name
			seen[key] = true
			if plainWrites[key] == "" {
				t.Errorf("%s:%d: %s writes a file whole with os.WriteFile; use steady.WriteFile for owl's own, edit.WriteAtomic for another app's, or add it to plainWrites with the reason it may not",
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
	for key := range plainWrites {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("plainWrites entry %s is stale: no function there writes a file with os.WriteFile; remove the entry", key)
	}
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
