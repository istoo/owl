package gateway

import (
	"net/http"

	"github.com/istoo/owl/internal/provider"
)

// antigravityModels answers /v1/models?format=antigravity: the models the
// key asking may use, as Antigravity's app (2.29.0) reads a remote catalog,
// {"list": [{"modelId", "displayName", "maxTokens", "maxOutputTokens",
// "supportsImages", "supportsThinking"}]}, fetched with the gateway key as
// a bearer token.
//
// Its gateway discovery (<url>/v1/models) reads a model's id alone and
// gives one its built-in catalog doesn't know the defaults of its family,
// a window of 200K tokens whatever the model's (YujunT46308 on X): no
// field of the OpenAI list is read for it, context_window and
// context_length included. Its catalog (models.listSource, or models.list
// inline) is read first and takes a window per model as maxTokens, and a
// name as displayName, which its picker shows. A field owl doesn't know
// is left out, and the app's family default stands for it.
//
// The app's picker (2.29.0, the model selector in its main.js) has an
// effort of its own: it gathers the models whose names end "(Low)",
// "(Medium)", "(High)", "(XHigh)" or "(Max)" into one row with a menu of
// those levels, as Google's own catalog names a model's variants (Gemini
// 3.1 Pro (High), (Low)). A model listed once had no effort to pick
// (YujunT46308 on X). So a model with two or more of those levels is
// listed once a level, "<id>:<level>" named "<name> (<Level>)", and the
// app sends the id of the one picked, which the gateway asks for that
// level as it does any model asked at an effort (askedAt).
func antigravityModels(w http.ResponseWriter, r *http.Request) {
	shown := catalogFor(r)
	labels := provider.LabelsFor(agentOf(r), shown)
	list := make([]map[string]any, 0, len(shown))
	for i, e := range shown {
		levels := provider.AntigravityLevels(e.Efforts)
		if len(levels) == 0 {
			list = append(list, antigravityEntry(e, e.ID, labels[i]))
		}
		for _, l := range levels {
			list = append(list, antigravityEntry(e, e.ID+":"+l, labels[i]+" ("+provider.AntigravityLevelNames[l]+")"))
		}
	}
	writeJSON(w, 200, map[string]any{"list": list})
}

// antigravityEntry is e as the app's catalog lists it, by id and name.
func antigravityEntry(e provider.Entry, id, name string) map[string]any {
	m := map[string]any{"modelId": id, "displayName": name}
	if e.Context > 0 {
		m["maxTokens"] = e.Context
	}
	if out := e.PublishedOutput(); out > 0 {
		m["maxOutputTokens"] = out
	}
	if e.Images {
		m["supportsImages"] = true
	}
	if e.Thinks() {
		m["supportsThinking"] = true
	}
	return m
}
