package settingsapi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/fonts"
	"github.com/istoo/owl/internal/redact"
	"github.com/istoo/owl/internal/settings"
)

// mergeCur is a settings file with something in every sort of field: the
// page's own keys, the keys a page from before them leaves out, and what
// other pages and routes keep here.
func mergeCur() settings.Settings {
	two, retry, input, output := 2, 3600, 1.5, 3.5
	return settings.Settings{
		// the page's own, which the full page body sets again
		Theme: "dark", Lang: "zh", Tray: "panel", Currency: "cny",
		// keys later than v0.2.27's page, which it doesn't send
		Accent: "#0d9488", ReduceMotion: true, NoBird: true, Name: "Tokyo box",
		TotalCurrency: "usd", TrayCurrency: "cny", DayStart: 4,
		PluginProxy: "system", UpdateProxy: "system", UpdateSource: settings.UpdateSourceGitHub,
		CheckinAt: "09:00", ClaudeNoExtraUsage: true,
		RetryAfterCap: &retry, RefusalRetries: &two,
		VideoGen: "studio/clip-1", ImageTimeout: 3, ClassifyTimeout: 12,
		GroupSink: true, GroupFirstToken: 30, GroupPatience: 120,
		QuitNoAsk: true, RestoreOnQuit: true, MaskAlert: true,
		RedactShape: true, RedactWordsAnyCase: true, RedactWordsWhole: true,
		UIFont:   &fonts.Face{Family: "Old UI", Name: "Regular", Weight: 400, Style: "normal", Stretch: 100},
		CodeFont: &fonts.Face{Family: "Old Code", Name: "Regular", Weight: 400, Style: "normal", Stretch: 100},
		// maps and slices the page sends whole
		RedactKinds: map[string]bool{"EMAIL": true},
		RedactWords: []string{"old"},
		TrayWindows: map[string][]string{"codex": {"monthly"}},
		TrayUsages:  []string{"claude"}, TrayUsage: "claude", TrayUsageEvery: 3,
		OTel: settings.OTel{Enabled: true, Endpoint: "http://old.example:4318", Headers: map[string]string{"old": "1"}, Metrics: true},
		// models; the reply's name is the member one
		ReplyModel: settings.ReplyMember, MemberModel: true,
		SearcherThen: []string{"fake/m1"},
		Vision:       "off", ImageGen: "off", Searcher: "off",
		// what other pages and routes keep here
		AgentOrder: []string{"codex"}, AgentsHidden: []string{"goose"}, AgentsShown: []string{"pi"},
		AgentsHere:         []string{"codex"},
		Visible:            map[string][]string{"claude": {"anthropic"}},
		HiddenModels:       map[string][]string{"claude": {"p/m"}},
		DisabledModels:     []string{"p/x"},
		PickedModels:       map[string][]string{"codex": {"p/n"}},
		OwnModelsHidden:    []string{"dsh"},
		OrderedModels:      map[string][]string{"codex": {"p/n"}},
		FastPicks:          map[string][]string{"codex": {"p/n"}},
		UltraPicks:         map[string][]string{"codex": {"p/u"}},
		AgentEfforts:       map[string]string{"cursor-local": "high"},
		PluginCheckins:     map[string]bool{"fakeco": true},
		PluginOptions:      map[string]map[string]bool{"fakeco": {"auto": true}},
		CheckinOff:         []string{"workbuddy|u1"},
		ModelNames:         map[string]string{"p/m": "Mine"},
		ModelEfforts:       map[string][]string{"p/m": {"low"}},
		ModelReasonless:    map[string]bool{"p/n": true},
		ModelImages:        map[string]bool{"p/m": true},
		ModelOutputs:       map[string]int{"p/m": 131072},
		ModelCompacts:      map[string]int{"p/*": 500000},
		CompactAt:          400000,
		AgentCompacts:      map[string]settings.AgentCompact{"claude": {At: 600000}},
		AgentContexts:      map[string]map[string]int{"dsh": {"p/m": 400000}},
		ModelPrices:        map[string]settings.ModelPrice{"p/m": {Input: &input, Output: &output}},
		ModelWires:         map[string]string{"p/m": "vendor-c/m"},
		ModelAPIs:          map[string]string{"p/m": "anthropic"},
		ModelSameAs:        map[string]string{"p/m": "deepseek-v4.1-flash"},
		ModelIDs:           map[string]string{"p/flash": "deepseek-v4.1-flash-1017"},
		UsageAliases:       map[string]string{"deepseek-v4.1-flash": "deepseek-flash"},
		UsageCleared:       []settings.UsageClear{{Provider: "p", Model: "m", At: 1761600000000}},
		ModelKinds:         map[string]string{"p/m": "video"},
		ModelHeaders:       map[string]map[string]string{"p/m": {"X-Endpoint": "ep-1"}},
		ModelSystemPrompts: map[string]string{"p/m": "Answer in Chinese."},
		ModelTiers:         map[string]string{"p/m": "ultrafast"},
		RedactRules:        []redact.Rule{{Kind: "prefix", Prefix: "oc_sk_"}},
		RedactActions:      map[string]string{"API_KEY": "block"},
		RedactAllow:        []string{"team@kelvarn.io"},
		LAN:                true, LANKey: "sk-lan", LANKeyID: "lan-key-id",
		Port: 3591, CORSOrigins: []string{"http://localhost:3000"}, AllowIPs: []string{"203.0.113.7"},
		FetchPrivate: []string{"nas.lan"}, GitHubToken: "ghp_kept",
		RequestArchive: true, RequestArchiveMaxMB: 64, RequestArchiveMB: 2048,
		GatewayConversations: true,
		QuotaLeft:            true, QuotaReads: "asked", SearchAll: true, SearchCount: 9,
		UsageOrder: []string{"kimi", "codex"}, PluginPageOrder: []string{"b", "a"},
		PanelUsageHidden: []string{"deepseek"}, UsageAgentsHidden: []string{"curl"},
		UsageCardsHidden: []string{"stepfun|balance"}, UsageWindowsHidden: []string{"antigravity|x"},
		ClientAgents: map[string]string{"bridge": "codex"},
		PlainNames:   true, PlainOwnNames: true, AgentSuffix: map[string]string{"pi": "off"},
		BareModelIDs: true, BareModelIDsOnly: true,
		BusyLoad: 150, CodexAgentsV1: true, FullContext: true,
		ContextCap: 200000, ContextCapAll: true,
		CodexAsyncCompact: true, CodexAsyncCompactPercent: 70,
		DesktopLongest: true, DesktopIsolated: true,
		DesktopIsolatedClaude: true, DesktopIsolatedClaudeChosen: true,
		GuideHidden: true, CodexTitles: "off", CodexAutoReview: "fake/m1",
		ChinaMirror: true, NPMRegistry: "https://npm.corp.example",
		CodexAutoReset: []string{"me@example.com"}, CodexResetLead: 180,
		CodexWarmAtOf: map[string]string{"me@example.com": "09:00"},
		TextSize:      125, PanelShortcut: "Ctrl+Alt+K", UpdateSkip: "0.1.500",
		UpdateMirror: "https://mirror.example/", GatewayMode: "off", NoAccountDiscovery: true,
		Window: []int{900, 700}, WindowMaximised: true, WindowAt: []int{-1440, 120}, OnTop: true,
		// SessionReads is left out of the goldens: the old Merge zeroed it
		// and Save put the file's back, so keeping it is tested apart
		// (TestMergeIgnoresSessionReadsFromTheBody,
		// TestMergeKeepsEveryFieldKeysDoesNotName).
		Proxies:           []settings.NamedProxy{{ID: "p1", Name: "Office", URL: "http://proxy.example:8080"}},
		ProxyNames:        map[string]string{"p1": "Office"},
		ProxyCustom:       "http://me:secret@proxy.example:8080",
		PluginProxyCustom: "http://me:secret@plugins.example:8080",
		UpdateProxyCustom: "http://me:secret@updates.example:8080",
		BarkServer:        "https://bark.example.com", BarkKey: "kept", BarkDaily: "21:30",
	}
}

// pageBody is what the current Settings page sends, all of it each time
// (prefsKeep in app.js). The keys pageLater in internal/cli's parity test
// (accent, name, videoGen and the rest) are absent, as they are for
// v0.2.27's page too; mergeCur has each of them set, so a case shows they
// are kept. vision, imageGen and searcher are "off", which needs no
// provider to check.
func pageBody() map[string]any {
	return map[string]any{
		"theme": "light", "colorblind": true, "reduceMotion": false, "noBird": true,
		"lang": "en", "tray": "window", "dock": false, "dockWindow": true, "dockNever": false,
		"lightweight": true, "keepAwake": true, "keepAwakeDisplay": false, "noWSLAgents": true,
		"quitNoAsk": false, "proxy": "http://127.0.0.1:7890", "sessionTerminal": "com.apple.Terminal",
		"uiFont":     map[string]any{"family": "Inter", "name": "Regular", "weight": 400, "style": "normal", "stretch": 100},
		"codeFont":   map[string]any{"family": "Iosevka", "name": "Medium", "weight": 500, "style": "normal", "stretch": 100},
		"otel":       map[string]any{"enabled": true, "endpoint": "http://otel.example:4318", "headers": map[string]string{"x-key": "v"}, "metrics": true},
		"trayUsages": []string{"codex", "claude"},
		"redact":     true, "redactPersonal": true,
		"redactKinds":        map[string]bool{"API_KEY": true, "EMAIL": true},
		"redactWords":        []string{"acme", "globex"},
		"redactWordsAnyCase": true, "redactWordsWhole": false, "redactShape": true,
		"codexWarmup": "week", "claudeWarmup": "all",
		"codexWarmAt": "06:00", "claudeWarmAt": "07:30",
		"codexWarmAts": []string{"06:00", "18:00"}, "claudeWarmAts": []string{"07:30"},
		"workbuddyCheckin": true, "traeCheckin": false, "minimaxCheckin": true, "qoderCheckin": false,
		"noStats": true, "noUsageStats": false, "signInLinkOnly": true,
		"replyModel": "member", "noLoopGuard": true, "claudeLeanPrompt": true,
		"claudePrintMode": false, "refusalRetries": 2,
		"noUpdatePill": true, "noAutoUpdate": false, "updateEvery": 720,
		"autoRestart": true, "noAutoDownload": false, "updateChannel": "stable",
		"trayUsage": "codex", "trayUsageEvery": 5,
		"trayNoLogos": false, "trayNoBird": true, "trayNoNumber": false,
		"trayPace": true, "trayNoCost": true, "trayWindows": map[string][]string{"codex": {"weekly", "5h"}, "claude": {"5h"}},
		"vision": "off", "visionEffort": "low", "searcherEffort": "low",
		"imageGen": "off", "imageTimeout": 5, "classifyTimeout": 20,
		"searcher": "off", "searchFirst": "model",
		"currency": "usd", "chineseUnits": true,
		"usageAlert": 90, "balanceAlert": 5.5, "resetReminder": 24, "turnDoneAlert": 60, "maskAlert": true,
	}
}

// mergeCase is one body merged over one settings file.
type mergeCase struct {
	name string
	cur  settings.Settings
	body map[string]any
	web  bool
}

func mergeCases() []mergeCase {
	with := func(changes map[string]any, drop ...string) map[string]any {
		m := pageBody()
		for _, k := range drop {
			delete(m, k)
		}
		for k, v := range changes {
			m[k] = v
		}
		return m
	}
	vendor := mergeCur()
	vendor.ReplyModel, vendor.MemberModel = settings.ReplyVendor, false
	member := mergeCur()
	member.ReplyModel, member.MemberModel = settings.ReplyMember, true
	vendorOld := vendor // an old page sends memberModel and no replyModel
	memberOld := member
	return []mergeCase{
		{name: "page", cur: mergeCur(), body: pageBody()},
		{name: "page-web", cur: mergeCur(), body: with(map[string]any{"theme": "light", "uiFont": nil, "codeFont": nil}), web: true},
		{name: "page-nulls", cur: mergeCur(), body: with(map[string]any{
			"uiFont": nil, "codeFont": nil, "refusalRetries": nil, "retryAfterCap": nil,
			"redactKinds": nil, "redactWords": nil, "trayWindows": nil, "otel": nil,
			"searcherThen": nil, "redactShape": nil,
		})},
		{name: "reply-vendor", cur: mergeCur(), body: with(map[string]any{"replyModel": "vendor", "memberModel": true})},
		{name: "reply-asked", cur: mergeCur(), body: with(map[string]any{"replyModel": ""})},
		{name: "member-on", cur: vendorOld, body: with(map[string]any{"memberModel": true}, "replyModel")},
		{name: "member-off", cur: memberOld, body: with(map[string]any{"memberModel": false}, "replyModel")},
		{name: "member-kept", cur: memberOld, body: with(map[string]any{"memberModel": true}, "replyModel")},
		// whole maps and slices, a cleared searcher list, and a body that
		// names fields no page may set: those stay as the file has them
		{name: "maps", cur: mergeCur(), body: with(map[string]any{
			"searcherThen": []string{}, "redactKinds": map[string]bool{"PHONE": true},
			"redactWords": []string{"acme"}, "trayWindows": map[string][]string{"pi": {"5h"}},
			"otel":       map[string]any{"enabled": true},
			"modelNames": map[string]string{"p/m": "Not mine"}, "visible": map[string][]string{"claude": {"nope"}},
			"port": 1, "window": []int{1, 2}, "githubToken": "sk-other", "barkKey": "other",
			"agentOrder": []string{"pi"},
		})},
	}
}

// TestMergeCharacterization holds Merge to what it did before the save
// took only Keys from the body: the same bodies over the same settings
// file give the same settings, field for field. Its goldens were written
// from the hand-copied Merge; update them with UPDATE_MERGE_GOLDEN=1 only
// when a deliberate change is made, and read the diff.
func TestMergeCharacterization(t *testing.T) {
	dir := filepath.Join("testdata", "merge")
	if os.Getenv("UPDATE_MERGE_GOLDEN") == "" {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("characterization goldens are missing: %v", err)
		}
	}
	for _, c := range mergeCases() {
		t.Run(c.name, func(t *testing.T) {
			body, err := json.Marshal(c.body)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Merge(body, c.cur, c.web)
			if err != nil {
				t.Fatalf("Merge: %v", err)
			}
			b, err := json.MarshalIndent(got, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			b = append(b, '\n')
			path := filepath.Join(dir, c.name+".json")
			if os.Getenv("UPDATE_MERGE_GOLDEN") != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(b, want) {
				t.Errorf("Merge changed at %s:\n%s", path, diffJSON(want, b))
			}
		})
	}
}

// diffJSON names each field whose value differs, for a readable red.
func diffJSON(want, got []byte) string {
	var w, g map[string]json.RawMessage
	if err := json.Unmarshal(want, &w); err != nil {
		return err.Error()
	}
	if err := json.Unmarshal(got, &g); err != nil {
		return err.Error()
	}
	keys := make([]string, 0, len(w)+len(g))
	for k := range w {
		keys = append(keys, k)
	}
	for k := range g {
		if _, ok := w[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	var out bytes.Buffer
	for _, k := range keys {
		if !bytes.Equal(bytes.TrimSpace(w[k]), bytes.TrimSpace(g[k])) {
			out.WriteString("  " + k + ":\n    want " + string(w[k]) + "\n    got  " + string(g[k]) + "\n")
		}
	}
	if out.Len() == 0 {
		return "  the fields match but the bytes differ"
	}
	return out.String()
}

// TestMergeKeepsAKeyTheBodyLeavesOut is the save's new rule: a key the
// page doesn't send keeps what the file has, rather than going back to
// its zero value because the page is older than the field.
func TestMergeKeepsAKeyTheBodyLeavesOut(t *testing.T) {
	cur := settings.Settings{
		Theme: "dark", NoLoopGuard: true, RedactKinds: map[string]bool{"API_KEY": true},
	}
	in, err := Merge([]byte(`{"lang":"ja"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.Theme != "dark" || !in.NoLoopGuard || !in.RedactKinds["API_KEY"] {
		t.Errorf("a key the body left out was cleared: theme %q noLoopGuard %v redactKinds %v",
			in.Theme, in.NoLoopGuard, in.RedactKinds)
	}
	if in.Lang != "ja" {
		t.Errorf("lang sent as ja is %q", in.Lang)
	}
}

// TestMergeKeepsEveryFieldKeysDoesNotName sets every field the save may
// not write, and checks a save of one page key keeps it. A field added to
// settings.Settings that neither the page nor Keys knows is kept without a
// line in Merge; only memberModel, written beside replyModel, is left out.
func TestMergeKeepsEveryFieldKeysDoesNotName(t *testing.T) {
	var cur settings.Settings
	v := reflect.ValueOf(&cur).Elem()
	st := reflect.TypeFor[settings.Settings]()
	for i := range st.NumField() {
		f := st.Field(i)
		key, _ := cutJSON(f.Tag.Get("json"))
		if key == "" || key == "-" || Known(key) {
			continue
		}
		fv := v.Field(i)
		fv.Set(sample(f.Type, key, reflect.Zero(f.Type)))
		if fv.IsZero() {
			t.Fatalf("the test's sample for %s is zero, so keeping it proves nothing", f.Name)
		}
	}
	// memberModel is replyModel's mirror, written by the reply block below
	cur.MemberModel = false
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	got := reflect.ValueOf(in)
	for i := range st.NumField() {
		f := st.Field(i)
		key, _ := cutJSON(f.Tag.Get("json"))
		if key == "" || key == "-" || Known(key) || f.Name == "MemberModel" {
			continue
		}
		if !reflect.DeepEqual(v.Field(i).Interface(), got.Field(i).Interface()) {
			t.Errorf("%s (%s) was changed by a save of theme: %v -> %v",
				f.Name, key, v.Field(i).Interface(), got.Field(i).Interface())
		}
	}
}

func cutJSON(tag string) (name, rest string) {
	name, rest, _ = strings.Cut(tag, ",")
	return name, rest
}

// TestMergeWebKeepsThisComputersFonts: a page served to a browser never
// writes the fonts of the computer it is drawn on, even when it sends
// some; a window's own page does.
func TestMergeWebKeepsThisComputersFonts(t *testing.T) {
	mine := &fonts.Face{Family: "Mine", Name: "Regular", Weight: 400, Style: "normal", Stretch: 100}
	theirs := &fonts.Face{Family: "Theirs", Name: "Bold", Weight: 700, Style: "normal", Stretch: 100}
	cur := settings.Settings{UIFont: mine, CodeFont: mine}
	body, err := json.Marshal(map[string]any{"uiFont": theirs, "codeFont": theirs})
	if err != nil {
		t.Fatal(err)
	}
	web, err := Merge(body, cur, true)
	if err != nil {
		t.Fatal(err)
	}
	if web.UIFont.Family != "Mine" || web.CodeFont.Family != "Mine" {
		t.Errorf("a browser save took the fonts: uiFont %q codeFont %q", web.UIFont.Family, web.CodeFont.Family)
	}
	app, err := Merge(body, cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if app.UIFont.Family != "Theirs" || app.CodeFont.Family != "Theirs" {
		t.Errorf("the window's save missed the fonts it sent: uiFont %q codeFont %q", app.UIFont.Family, app.CodeFont.Family)
	}
}

// TestMergeIgnoresSessionReadsFromTheBody: which agents' sessions may be
// read is SetSessionReads' own, never a POST /api/settings (Keys doesn't
// name it). A body that sends it is not taken.
func TestMergeIgnoresSessionReadsFromTheBody(t *testing.T) {
	cur := settings.Settings{SessionReads: &settings.SessionReads{Asked: true}}
	in, err := Merge([]byte(`{"sessionReads":{"asked":false}}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.SessionReads == nil || !in.SessionReads.Asked {
		t.Errorf("a body's sessionReads replaced the file's: %+v", in.SessionReads)
	}
}
