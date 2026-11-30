package lastgood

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

// silentStateParses are the functions that read a file's bytes with
// os.ReadFile or steady.ReadFile and then drop the error of the
// json.Unmarshal that parses them, keyed "path:function" from the repo
// root, each with the reason the failure isn't unknown there. A read,
// parse or hash that fails means unknown, never empty (docs/code-standards.md);
// a writer that takes a file it can't parse as empty keeps it aside with
// lastgood.KeepUnparsed before writing over it. Anything else that drops
// the error is a bug the next write makes final.
//
// (a) the writer on the same path calls lastgood.KeepUnparsed before its
// whole write, or there is no writer.
// (b) it is a derived cache, rebuilt from its source, and never user or
// account data.
// (c) it is another application's file, which owl never writes back whole.
// (d) other, said here.
var silentStateParses = map[string]string{
	"internal/agent/applied.go:appliedLoad":                 "(a) appliedSave calls lastgood.KeepUnparsed on applied.json before its whole write",
	"internal/agent/claudescience.go:readMark":              "(b) the mark is owl's own note that it started a daemon; its presence means connected, its writer writes a fresh mark on the next start, and no user or account data is in it",
	"internal/agent/cline.go:clineSnapshot":                 "(c) Cline's globalState.json; owl writes single keys through edit.SetJSON and restores a snapshot the same way, never the parsed state whole",
	"internal/agent/codex_async.go:extensionCodexReaders":   "(c) the editor extension folder's .obsolete list, written by VS Code and read only",
	"internal/agent/vscode.go:vscodeChatInstalled":          "(c) VS Code's extension folder's .obsolete list, written by the editor and read only",
	"internal/agent/wsl.go:wslLoadLocked":                   "(a) wslSaveLocked calls lastgood.KeepUnparsed on wsl.json before its whole write",
	"internal/agent/omp.go:ompOwnOptions":                   "(c) OMP's models.yml, another app's config, read for the model picker's options; owl changes it only key by key through edit.SetYAML, never writes this read back whole",
	"internal/agent/zcode.go:zcodeKept":                     "(c) ZCode's provider_config.json, another app's config; owl writes its own rule through edit.SetJSON/WriteAtomic, not this read state whole",
	"internal/agent/zcode.go:zcodeRuleFormat":               "(c) ZCode's provider_config.json, another app's config; owl writes its own rule through edit.SetJSON/WriteAtomic, not this read state whole",
	"internal/cli/quota_refresh_cli.go:readRefreshStamps":   "(a) noteRefreshed calls lastgood.KeepUnparsed on quota-refresh.json before its whole write",
	"internal/codexcat/codexcat.go:originals":               "(b) codex-agent-versions.json is a cache of the versions /codex/models gave, filled again by Remember on the next answer; no user or account data",
	"internal/davsync/davsync.go:loadState":                 "(a) saveState calls lastgood.KeepUnparsed on sync-state.json before its whole write",
	"internal/gateway/desktop.go:DesktopTiers":              "(a) SetDesktopTier calls lastgood.KeepUnparsed on claude-desktop.tiers.json before its whole write",
	"internal/gui/bark_daily.go:lastDay":                    "(b) bark-daily.json only says which day's summary went out; a parse failure costs one push again, and no user or account data is in it",
	"internal/gui/plugins_counts.go:liked":                  "(a) saveLiked calls lastgood.KeepUnparsed on plugin-likes.json before its whole write",
	"internal/library/bili.go:readBiliState":                "(a) writeBiliState calls lastgood.KeepUnparsed on bili-plugins.json before its whole write",
	"internal/library/mcp_hub_cards.go:loadCards":           "(a) writeCards calls lastgood.KeepUnparsed on mcp-hub-servers.json before its whole write",
	"internal/library/piext.go:installed":                   "(c) an installed Pi package's package.json, written by npm/bun/pi, read to find its version and never written by owl",
	"internal/maskrec/checked.go:checkedDay":                "(a) flushChecked calls lastgood.KeepUnparsed on checked-<day>.json before its whole write",
	"internal/memory/store.go:loadIndex":                    "(b) index.json is a cache rebuilt from the memory files on every read; a failed write costs a parse, and the memories themselves are the .md files",
	"internal/plugin/bunupdate.go:readBunState":             "(a) writeBunState calls lastgood.KeepUnparsed on bun/state.json before its whole write",
	"internal/plugin/github.go:taggedOnDisk":                "(b) plugin-github.json is GitHub's tagged list as last asked, refetched every ten minutes; losing it costs one ask and no user or account data",
	"internal/plugin/market.go:npmCached":                   "(b) plugin-npm.json is npm's answer as last asked, refetched hourly; losing it costs one ask and no user or account data",
	"internal/plugin/market.go:Installed":                   "(c) an installed plugin's package.json, written by the package manager (or mendPackageJSON, which keeps the broken file as .broken), read for its version",
	"internal/plugin/providers.go:commitProviders":          "(b) plugin-providers.json is what the plugins last listed, asked of the plugin host at every start and on a sign-in or plugin change; sign-ins stay in plugin-auth.json, so a bad file is a cache miss, not lost accounts",
	"internal/plugin/providers.go:keepListed":               "(b) the same derived plugin listing; a bad file costs the fallback for a plugin whose fetch fails, and the listing is asked again",
	"internal/plugin/providers.go:keepUnloaded":             "(b) the same derived plugin listing; a bad file costs keeping an unloaded plugin's providers in sight until the host lists again, and sign-ins are not in it",
	"internal/plugin/updates.go:readUpdates":                "(a) writeUpdates calls lastgood.KeepUnparsed on plugin-updates.json before its whole write",
	"internal/provider/account_seats.go:seatsLocked":        "(a) writeSeatsLocked calls lastgood.KeepUnparsed on seats.json before its whole write",
	"internal/provider/cli_identity.go:readIdentities":      "(a) keep calls lastgood.KeepUnparsed on cli-identity.json before its whole write",
	"internal/provider/codex_request.go:saveCodexPrompts":   "(a) saveCodexPrompts calls lastgood.KeepUnparsed on codex-prompts.json before its whole write",
	"internal/provider/codex_switch.go:readLoginReturns":    "(a) setLoginReturn calls lastgood.KeepUnparsed on login-returns.json before its whole write",
	"internal/provider/codex_warmup.go:readWarmState":       "(a) writeWarmState calls lastgood.KeepUnparsed on codex-warmup.json before its whole write",
	"internal/provider/importapps.go:readClaudeSettings":    "(a) this read is owl's own stash.json (the file read at the flagged line), and stashWrite calls lastgood.KeepUnparsed before writing it; Claude Code's settings.json is error-checked above and never written by owl",
	"internal/provider/partner_events.go:readPartnerCounts": "(a) writePartnerCounts calls lastgood.KeepUnparsed on partner-counts.json before its whole write",
	"internal/provider/quota_alert.go:readAlertMarks":       "(a) checkAlerts calls lastgood.KeepUnparsed on usage-alerts.json before its whole write",
	"internal/provider/served.go:readServed":                "(a) flushServed calls lastgood.KeepUnparsed on served.json before its whole write",
	"internal/provider/test_as.go:readClientShapes":         "(a) the save calls lastgood.KeepUnparsed on client-shapes.json before its whole write",
	"internal/provider/wallet_spend.go:noteWalletSpend":     "(a) noteWalletSpend calls lastgood.KeepUnparsed on wallet-spend.json before its whole write",
	"internal/sessions/gateway_delete.go:readHidden":        "(a) writeHidden calls keepUnreadHidden, lastgood.KeepUnparsed on gateway-sessions-hidden.json, before its whole write",
	"internal/sessions/manage.go:Delete":                    "(d) the read is of the trash manifest Delete itself just wrote with writeManifest, to return what it moved; a failed parse gives an empty record, the folder is disposable, and nothing is written over after this read",
	"internal/usage/plugin_outside.go:readOutsideMarks":     "(a) writeOutsideMarks calls lastgood.KeepUnparsed on plugin-calls.json before its whole write",
	"internal/usage/shared.go:Computer":                     "(a) Computer calls lastgood.KeepUnparsed on usage-computer.json before writing a new id over it",
}

// TestNoSilentStateParse fails on a function that reads a file itself and
// drops json.Unmarshal's error, unless the function is in silentStateParses
// with why; an entry there for a function that no longer does so is stale.
// The error says what to do: check the error and treat the failure as
// unknown (keep what was read, or don't write), or call
// lastgood.KeepUnparsed in the writer first and list the function here.
func TestNoSilentStateParse(t *testing.T) {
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
		rel = filepath.ToSlash(rel)
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			// The names a read gave its bytes to in this body.
			fromFile := map[string]bool{}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch a := n.(type) {
				case *ast.AssignStmt:
					if len(a.Rhs) == 1 && isReadFile(a.Rhs[0]) && len(a.Lhs) >= 1 {
						if id, ok := a.Lhs[0].(*ast.Ident); ok {
							fromFile[id.Name] = true
						}
					}
				case *ast.IfStmt:
					if a.Init == nil {
						return true
					}
					if s, ok := a.Init.(*ast.AssignStmt); ok && len(s.Rhs) == 1 && isReadFile(s.Rhs[0]) && len(s.Lhs) >= 1 {
						if id, ok := s.Lhs[0].(*ast.Ident); ok {
							fromFile[id.Name] = true
						}
					}
				}
				return true
			})
			var silent []token.Pos
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch s := n.(type) {
				case *ast.ExprStmt:
					if isJSONUnmarshalOfFile(s.X, fromFile) {
						silent = append(silent, s.Pos())
					}
				case *ast.AssignStmt:
					if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
						return true
					}
					id, ok := s.Lhs[0].(*ast.Ident)
					if ok && id.Name == "_" && isJSONUnmarshalOfFile(s.Rhs[0], fromFile) {
						silent = append(silent, s.Pos())
					}
				}
				return true
			})
			if len(silent) == 0 {
				continue
			}
			key := rel + ":" + fd.Name.Name
			seen[key] = true
			if silentStateParses[key] == "" {
				for _, pos := range silent {
					t.Errorf("%s:%d: %s reads a file and drops its Unmarshal's error (json, yaml or toml); 检查错误并把失败当作未知（保留旧值或不写），或者写入端先调 lastgood.KeepUnparsed，再把这一处列进白名单并写明理由",
						rel, fset.Position(pos).Line, fd.Name.Name)
				}
			}
		}
	}

	// owl's Go is the root package and internal/; the walk skips what
	// isn't source: other tools' trees, fixtures, and dotted folders.
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", "node_modules", "third_party":
				return filepath.SkipDir
			}
			if path != root && strings.HasPrefix(d.Name(), ".") {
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

	var stale []string
	for key := range silentStateParses {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("silentStateParses entry %s is stale: no function there reads a file and drops its Unmarshal's error (json, yaml or toml); remove the entry", key)
	}
}

// isReadFile reports whether e is os.ReadFile, steady.ReadFile or
// ioutil.ReadFile.
func isReadFile(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	return ok && (x.Name == "os" || x.Name == "steady" || x.Name == "ioutil") && s.Sel.Name == "ReadFile"
}

// isJSONUnmarshalOfFile reports whether e is json.Unmarshal whose first
// argument is one of the names a read in this body gave its bytes to.
func isJSONUnmarshalOfFile(e ast.Expr, fromFile map[string]bool) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok || len(c.Args) == 0 {
		return false
	}
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	// json, yaml and toml alike: owl's state and the files it reads are
	// in all three
	if !ok || (x.Name != "json" && x.Name != "yaml" && x.Name != "toml") || s.Sel.Name != "Unmarshal" {
		return false
	}
	id, ok := c.Args[0].(*ast.Ident)
	return ok && fromFile[id.Name]
}
