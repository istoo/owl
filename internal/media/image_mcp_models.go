package media

import (
	"cmp"
	"slices"

	"github.com/istoo/owl/internal/provider"
)

// mediaModels are the models generate_image (video false) or
// generate_video (true) may be asked for, as provider/model, the default
// first, and the default itself: "" when image generation is off or
// nothing makes them. Image models are each provider's OfferedDrawers (one
// the user unticked is left out, as Automatic leaves it), videos its
// OfferedVideomakers (one unticked left out the same way).
func MediaModels(video bool) (all []string, def string) {
	if video {
		def, _ = Videomaker()
	} else {
		def = Drawer()
	}
	if def == "" {
		return nil, ""
	}
	all = []string{def}
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		ms := OfferedVideomakers(p)
		if !video {
			ms = OfferedDrawers(p)
		}
		for _, m := range ms {
			if ref := p.ID + "/" + m.ID; !slices.Contains(all, ref) {
				all = append(all, ref)
			}
		}
	}
	return all, def
}

// ImageModel is a model owl draws with, as an agent's own list of
// image models names it (Pi's, internal/agent/pi_extension.go).
type ImageModel struct {
	ID     string // provider/model, what /v1/images takes as model
	Name   string // the model's name · its provider's, as /v1/models labels it
	Images bool   // it takes images as input too
}

// ImageModels are the models generate_image may be asked for
// (mediaModels), the Settings › Models › Images default first, each with its label;
// none when image generation is off.
func ImageModels() []ImageModel {
	all, _ := MediaModels(false)
	if len(all) == 0 {
		return nil
	}
	known := map[string]ImageModel{}
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		// every drawer, so a default the user unticked is labelled too
		for _, m := range Drawers(p) {
			ref := p.ID + "/" + m.ID
			known[ref] = ImageModel{ID: ref, Name: cmp.Or(m.Name, m.ID) + " · " + p.Name, Images: m.Images}
		}
	}
	out := make([]ImageModel, 0, len(all))
	for _, ref := range all {
		m, ok := known[ref]
		if !ok {
			m = ImageModel{ID: ref, Name: ref}
		}
		out = append(out, m)
	}
	return out
}
