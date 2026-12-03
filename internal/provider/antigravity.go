package provider

import (
	"slices"
	"strings"

	"github.com/istoo/owl/internal/catalog"
)

// AntigravityFormat is the /v1/models format Antigravity's app reads as its
// remote model catalog (its settings.json's models.listSource).
const AntigravityFormat = "antigravity"

// AntigravityLevelNames are the levels the app's picker gathers a model's
// variants by, weakest first as it lists them, each as a name ends.
var AntigravityLevelNames = map[string]string{"low": "Low", "medium": "Medium", "high": "High", "xhigh": "XHigh", "max": "Max"}

// AntigravityLevels are the levels of efforts the app's picker offers,
// weakest first: none unless two or more (one is no choice, and the app
// shows a model with one by its name, level and all).
func AntigravityLevels(efforts []string) []string {
	var out []string
	for _, l := range catalog.ByStrength(efforts) {
		l = strings.ToLower(l)
		if AntigravityLevelNames[l] != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// AntigravityModel is the id Antigravity's app is started on for ref, a
// model or routing group of owl's (without a level): ref at want, fitted
// to the levels the app's picker offers it (AntigravityLevels), else at the
// level the picker itself starts it on, medium or its weakest; ref as it
// is when the picker offers it none, as its catalog lists it so.
func AntigravityModel(ref, want string) string {
	shown, _ := CatalogFor("antigravity")
	i := slices.IndexFunc(shown, func(e Entry) bool { return e.ID == ref })
	if i < 0 {
		return ref
	}
	levels := AntigravityLevels(shown[i].Efforts)
	if len(levels) == 0 {
		return ref
	}
	l := ""
	if want != "" {
		l = catalog.FitEffort(strings.ToLower(want), levels)
	}
	if !slices.Contains(levels, l) {
		l = levels[0]
		if slices.Contains(levels, "medium") {
			l = "medium"
		}
	}
	return ref + ":" + l
}
