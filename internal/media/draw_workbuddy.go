package media

import (
	"cmp"
	"context"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
)

// drawsWorkBuddy is whether p is a WorkBuddy plan, the China build's or
// WorkBuddy AI's: the built-in's, or the WorkBuddy plugin's.
func DrawsWorkBuddy(p provider.Provider) bool {
	return IsWorkBuddy(p) && p.Base(provider.Chat) != ""
}

// wbDrawers are the models a WorkBuddy plan draws with: those its config
// tags text-to-image, as last asked (asked again in the background when
// that's old). One that edits too, itself or by the model beside it, takes
// images.
func wbDrawers(p provider.Provider) []catalog.Model {
	ms, _ := provider.WBImageModelsOf(context.Background(), provider.WBConfigClient, p, false)
	var out []catalog.Model
	for _, m := range ms {
		if !m.Tagged("text-to-image") {
			continue
		}
		out = append(out, catalog.Model{ID: m.ID, Name: cmp.Or(m.Name, m.ID), Provider: p.ID, Images: provider.WBEditor(ms, m.ID) != ""})
	}
	return out
}
