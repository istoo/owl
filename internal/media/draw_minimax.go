package media

import (
	"slices"
	"strings"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
)

// minimaxDrawModels are the image models every MiniMax API key draws with.
// image-01 draws from a prompt, or a portrait as its subject reference;
// image-01-live is the same in a style (style.style_type).
var minimaxDrawModels = []catalog.Model{
	{ID: "image-01", Name: "MiniMax Image-01", Draws: true, Images: true},
	{ID: "image-01-live", Name: "MiniMax Image-01 Live", Draws: true, Images: true},
	{ID: "MiniMax-H3-Image", Name: "MiniMax H3 Image", Draws: true, Images: true},
	{ID: "MiniMax-H3-Image-Highspeed", Name: "MiniMax H3 Image Highspeed", Draws: true, Images: true},
}

// drawsMiniMax is whether model is one of a MiniMax API key's image models,
// drawn on its image_generation API.
func DrawsMiniMax(p provider.Provider, model string) bool {
	return FilmsMiniMax(p) && slices.ContainsFunc(minimaxDrawModels, func(m catalog.Model) bool { return strings.EqualFold(m.ID, model) })
}

// minimaxDrawers are the image models as p's.
func MinimaxDrawers(p provider.Provider) []catalog.Model {
	out := slices.Clone(minimaxDrawModels)
	for i := range out {
		out[i].Provider = p.ID
	}
	return out
}
