// Package settingsapi is what the Settings page's save writes: the fields
// POST /api/settings takes from the page, how a value is checked, and the
// save itself. The window's handler and `owl settings` both save through
// Apply, so a value the CLI sets is checked and kept exactly as one the
// page sets (#4745).
package settingsapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/gateway"
	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

// Keys are the settings POST /api/settings saves from what it is sent, by
// their JSON names, in the order `owl settings list` shows them. Every
// other field of settings.Settings is carried from the file (Merge), set
// by a route of its own or kept by settings.Save. TestKeysAreWhatTheSaveWrites
// fails when a field the save writes is missing here, or one here isn't
// written.
var Keys = []string{
	// Appearance
	"theme", "accent", "colorblind", "reduceMotion", "noBird", "lang", "uiFont", "codeFont",
	// the tray, the Dock and this computer
	"tray", "dock", "dockWindow", "dockNever", "lightweight", "keepAwake", "keepAwakeDisplay",
	"noWSLAgents", "sessionTerminal", "signInLinkOnly", "quitNoAsk", "restoreOnQuit", "name",
	// the menu bar's allowance cards
	"trayUsages", "trayUsage", "trayUsageEvery", "trayNoLogos", "trayNoBird", "trayNoNumber", "trayPace", "trayNoCost", "trayWindows",
	// usage and alerts
	"currency", "totalCurrency", "trayCurrency", "chineseUnits", "dayStart", "usageAlert", "balanceAlert", "resetReminder", "turnDoneAlert", "maskAlert",
	// network
	"proxy", "pluginProxy", "updateProxy", "updateSource",
	// privacy
	"redact", "redactPersonal", "redactKinds", "redactWords", "redactWordsAnyCase", "redactWordsWhole", "redactShape",
	"noStats", "noUsageStats", "otel",
	// warm-ups and check-ins
	"codexWarmup", "claudeWarmup", "codexWarmAt", "claudeWarmAt", "codexWarmAts", "claudeWarmAts",
	"workbuddyCheckin", "traeCheckin", "minimaxCheckin", "qoderCheckin", "checkinAt",
	// models: replies, vision, images, search
	"replyModel", "noLoopGuard", "sessionCostCap", "sessionCacheDropAlert", "projectPolicies", "claudeLeanPrompt", "claudeNoExtraUsage", "claudePrintMode", "refusalRetries", "retryAfterCap",
	"vision", "visionEffort", "imageGen", "videoGen", "imageTimeout", "classifyTimeout",
	// what every routing group does that says nothing of its own
	"groupSink", "groupFirstToken", "groupPatience",
	"searcher", "searcherThen", "searcherEffort", "searchFirst",
	// updates
	"noUpdatePill", "noAutoUpdate", "updateEvery", "noAutoDownload", "autoRestart", "updateChannel",
}

// Choices are the values a setting with a closed set takes, for
// `owl settings list` to name: settings' own lists, which settings.Save
// checks a saved value against (a value outside them is refused there,
// from the window as from the CLI). A setting's "" is its default.
var Choices = map[string][]string{
	"theme":          settings.Themes,
	"lang":           settings.Langs,
	"tray":           settings.Trays,
	"currency":       settings.Currencies,
	"totalCurrency":  settings.TotalCurrencies,
	"trayCurrency":   settings.TotalCurrencies,
	"codexWarmup":    {"off", "week", "all"},
	"claudeWarmup":   {"off", "week", "all"},
	"trayUsageEvery": ints(settings.TrayEvery),
	"dayStart":       {"0", "1", "2", "3", "4", "5", "6"},
	"updateChannel":  {settings.UpdateStable, settings.UpdateDaily},
	"updateSource":   {settings.UpdateSourceSite, settings.UpdateSourceGitHub},
	"updateEvery":    ints(settings.UpdateEveries),
	"searchFirst":    {settings.SearchFirstModel, settings.SearchFirstAPI},
	"replyModel":     settings.ReplyModels,
}

func ints(v []int) []string {
	out := make([]string, len(v))
	for i, n := range v {
		out[i] = strconv.Itoa(n)
	}
	return out
}

// Field is the struct field of settings.Settings saved under the JSON name
// key, and whether there is one.
func Field(key string) (reflect.StructField, bool) {
	t := reflect.TypeFor[settings.Settings]()
	for i := range t.NumField() {
		f := t.Field(i)
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name == key {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// Value is key's value in s, as it is saved.
func Value(s settings.Settings, key string) (any, bool) {
	f, ok := Field(key)
	if !ok {
		return nil, false
	}
	return reflect.ValueOf(s).FieldByIndex(f.Index).Interface(), true
}

// Known says whether key is one Apply saves.
func Known(key string) bool { return slices.Contains(Keys, key) }

// Body is what `owl settings set` sends to set key to value (its JSON) and
// nothing else: the one key, even when it is a zero value, which a field
// omitted would not be (an omitted noBird is "keep", false is "show the
// bird"). It carries no other setting, so a save that races another owl's
// change to one of them has no old value of it to write back (#H43).
func Body(key string, value json.RawMessage) ([]byte, error) {
	if !Known(key) {
		return nil, fmt.Errorf("unknown setting %q", key)
	}
	return json.Marshal(map[string]json.RawMessage{key: value})
}

// Apply is POST /api/settings: body read over the settings saved now
// (Merge), checked and saved. It returns what was saved and what was there
// before, for the caller's reactions to a change (the window's Dock, fonts,
// tray menu and alerts). web is a page served to a browser, whose fonts are
// another computer's and never saved.
func Apply(body []byte, web bool) (in, cur settings.Settings, err error) {
	// The body is merged with what the file holds and saved only if the
	// file still holds that, under settings' own lock: a CLI or another
	// route that changed a field meanwhile makes the save a no-op, and the
	// merge is redone over the newer file, so neither change is lost
	// (#H43). Merge resolves models through settings, which cannot run
	// inside the lock those reads take.
	//
	// A retry carries the body's changes, not the body: first is the file
	// the body was merged over, merged what it changed there, and a retry
	// starts from the newer file and writes only the fields those two
	// differ in. A setting the body held at the value first had has no
	// change to make, so another owl's newer value of it is kept instead of
	// being written back (the full body the Settings page sends carries
	// such values too, #H43).
	var first, merged settings.Settings
	// A body carrying a single explicit key (e.g. Body from `owl settings set`)
	// always re-applies that key on retry even when its value happened to match
	// first before another owl changed it.
	singleKey := isSingleKeyBody(body)
	for try := 0; try < 10; try++ {
		// Unreadable settings are never carried as the defaults (an empty
		// allow list, every address let in): the save refuses them too.
		cur, err = settings.LoadChecked()
		if err != nil {
			return in, cur, err
		}
		if try == 0 || singleKey {
			in, err = Merge(body, cur, web)
			if err != nil {
				return in, cur, err
			}
			if try == 0 {
				first, merged = cur, in
			}
		} else {
			in = cur
			carryChanges(&in, first, merged)
		}
		saved, ok, err := settings.SaveIfUnchanged(cur, in)
		if err != nil {
			return in, cur, err
		}
		if !ok {
			continue
		}
		// whether agents are told every model takes images follows Vision
		// (provider.Described)
		if strings.TrimSpace(saved.Vision) != strings.TrimSpace(cur.Vision) {
			catalog.Touched()
		}
		return saved, cur, nil
	}
	return in, cur, fmt.Errorf("the settings were being saved by another owl; try again")
}

// isSingleKeyBody reports whether body is a JSON object setting exactly one
// key, as Body() produces for single-key updates.
func isSingleKeyBody(body []byte) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return false
	}
	return len(fields) == 1
}

// carryChanges writes into dst the fields want has differently from base:
// what a save's body changed in the settings it was merged over. dst is
// the settings as they are now, so whatever another owl changed meanwhile
// in a field the body didn't change stays as that owl left it.
func carryChanges(dst *settings.Settings, base, want settings.Settings) {
	from, to := reflect.ValueOf(base), reflect.ValueOf(want)
	out := reflect.ValueOf(dst).Elem()
	for i := range out.NumField() {
		if !reflect.DeepEqual(from.Field(i).Interface(), to.Field(i).Interface()) {
			out.Field(i).Set(to.Field(i))
		}
	}
}

// Merge is the settings body sets over cur: the page's own choices from
// body, and everything else as cur has it. It writes nothing.
//
// in starts as cur. Only a key Keys names and body carries is written,
// whole: the field is zeroed before body's value is read into it, so a map
// or a slice is replaced, not merged, and an explicit null leaves its zero
// value (which restores a default). Every other field, and every key body
// leaves out, stays as cur has it, so a field added to settings.Settings
// needs no line here to survive a save.
func Merge(body []byte, cur settings.Settings, web bool) (settings.Settings, error) {
	in := cur
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&fields); err != nil {
		return in, err
	}
	// a page from before replyModel sends memberModel: it is read although
	// Keys never writes it (the reply's model name is replyModel).
	memberModel := false
	if v, sent := fields["memberModel"]; sent {
		if err := json.Unmarshal(v, &memberModel); err != nil {
			return in, err
		}
	}
	for _, key := range Keys {
		// a browser's fonts are another computer's, never taken from its page
		if web && (key == "uiFont" || key == "codeFont") {
			continue
		}
		raw, sent := fields[key]
		if !sent {
			continue
		}
		f, ok := Field(key)
		if !ok {
			continue // TestKeysAreWhatTheSaveWrites keeps Keys naming fields
		}
		v := reflect.ValueOf(&in).Elem().FieldByIndex(f.Index)
		v.SetZero()
		if err := json.Unmarshal(raw, v.Addr().Interface()); err != nil {
			return in, fmt.Errorf("setting %s: %w", key, err)
		}
	}
	// what a reply's model name says: replyModel is the page's; a page from
	// before it sends memberModel, which changes it only when that page's
	// switch was moved, so its save keeps a vendor name it can't show.
	// memberModel itself is only ever written beside replyModel (settings'
	// normal), never saved from a page.
	if _, sent := fields["replyModel"]; !sent {
		if _, sent := fields["memberModel"]; sent && memberModel != (cur.ReplyModel == settings.ReplyMember) {
			in.ReplyModel = settings.ReplyAsked
			if memberModel {
				in.ReplyModel = settings.ReplyMember
			}
		}
	}
	in.MemberModel = false
	if v := strings.TrimSpace(in.Vision); v != "" && v != "off" && v != cur.Vision {
		if _, _, ok := provider.Resolve(v); !ok {
			return in, fmt.Errorf("no model %s to describe images", v)
		}
	}
	if v := strings.TrimSpace(in.ImageGen); v != "" && v != "off" && v != cur.ImageGen {
		if media.DrawerMissingOf(v) != "" {
			return in, fmt.Errorf("no model %s to generate images", v)
		}
	}
	if v := strings.TrimSpace(in.VideoGen); v != "" && v != cur.VideoGen && media.VideomakerMissingOf(v) != "" {
		return in, fmt.Errorf("no model %s to make videos", v)
	}
	// the searchers after the one named, set in their own row: a save
	// that doesn't send them (prefsKeep has none) keeps them, an empty
	// list clears them, and null keeps them
	if in.SearcherThen == nil {
		in.SearcherThen = cur.SearcherThen
	}
	for _, v := range append([]string{in.Searcher}, in.SearcherThen...) {
		if v = strings.TrimSpace(v); v != "" && v != "off" && v != cur.Searcher && !slices.Contains(cur.SearcherThen, v) {
			id, _, _ := strings.Cut(v, "/")
			if !slices.ContainsFunc(gateway.Searchers(), func(c gateway.SearcherChoice) bool { return c.Provider.ID == id }) {
				return in, fmt.Errorf("%s can't search the web for other models", id)
			}
		}
	}
	return in, nil
}
