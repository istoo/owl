package provider

import (
	"strings"

	"github.com/istoo/owl/internal/settings"
)

// CodexSuggestionsModel is the model the Codex app's prompt suggestions
// (its background ambient_suggestions turn and their safety check) are
// put on, "" for the model Codex sends them on. A provider renamed since
// it was set is named by its new id (RenamedRef).
func CodexSuggestionsModel() string {
	id := strings.TrimSpace(heldSettings().CodexSuggestions)
	if id == "" {
		return ""
	}
	return RenamedRef(id)
}

// SetCodexSuggestionsModel puts Codex's prompt suggestions on id, a model
// or routing group of owl's (provider/model, group/<id>); "" leaves
// them on the model Codex sends them on.
func SetCodexSuggestionsModel(id string) error {
	return setModelRef(id, "Codex's prompt suggestions", func(s *settings.Settings) *string { return &s.CodexSuggestions })
}
