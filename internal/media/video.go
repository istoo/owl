package media

import (
	"cmp"
	"slices"
	"strings"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

// grokVideoModels are the video models a Grok subscription makes videos with.
var grokVideoModels = []catalog.Model{
	{ID: "grok-imagine-video", Name: "Grok Imagine Video"},
	{ID: "grok-imagine-video-1.5", Name: "Grok Imagine Video 1.5"},
}

// Videomakers are the models a provider can make videos with: a Grok
// subscription's, another owl's, a preset plan's models when owl
// implements that vendor's video API, a MiniMax API key's H3 models
// (video_minimax.go), and those a provider's own model list marks as video
// models (customVideomakers).
func Videomakers(p provider.Provider) []catalog.Model { return VideomakersOf(p, p.Available) }

// VideomakersOf is Videomakers with p's model list from avail, called only
// when it is wanted, as DrawersOf is: the Providers page has each
// provider's list at hand. What avail gives is only read.
func VideomakersOf(p provider.Provider, avail func() []catalog.Model) []catalog.Model {
	if p.IsRemoteOwl() {
		out := catalog.LiveVideomakers(p.ID)
		for i := range out {
			out[i].Provider = p.ID
		}
		return out
	}
	if out := p.PlanVideos(); len(out) > 0 {
		return out
	}
	if FilmsMiniMax(p) {
		return minimaxVideomakers(p)
	}
	if !DrawsGrok(p) {
		return CustomVideomakersOf(p, avail)
	}
	out := slices.Clone(grokVideoModels)
	for i := range out {
		out[i].Provider = p.ID
	}
	return out
}

// OfferedVideomakers are Videomakers less those the user unticked in p's
// editor (provider.HiddenVideomakers, axelburks on Discord), as
// OfferedDrawers are of its image models: the video models a list offers to
// pick from and Automatic picks among. A request that names a hidden one
// still makes its video (bareVideomaker and videosCreate read Videomakers).
func OfferedVideomakers(p provider.Provider) []catalog.Model {
	ms := Videomakers(p)
	if len(p.HiddenVideomakers) == 0 {
		return ms
	}
	return slices.DeleteFunc(slices.Clone(ms), func(m catalog.Model) bool { return p.VideomakerHidden(m.ID) })
}

// customVideomakers are the video models of a provider set up with a base
// URL — not a subscription's account, not another owl, not a preset plan
// whose own video API owl speaks — that its fetched model list marks
// "kind": "video" (catalog.LiveVideomakers, #1446), or the user said make
// videos (provider.SetModelKind, #1399). They are asked at the
// OpenAI-shaped videos API under its base, as another owl's are. A
// model's name alone makes none of them one: a list that doesn't say so,
// and a user who doesn't, leave the provider making no videos. A plugin's
// are the models it says give video (capabilities.output.video), asked
// through its fetch on the account (XYenon's Google AI Studio plugin, Veo).
func CustomVideomakers(p provider.Provider) []catalog.Model {
	return CustomVideomakersOf(p, p.Available)
}

func CustomVideomakersOf(p provider.Provider, avail func() []catalog.Model) []catalog.Model {
	if p.IsPlugin() && !DrawsGrok(p) {
		var out []catalog.Model
		for _, m := range avail() {
			if slices.Contains(m.OutputModalities, "video") {
				m.Provider = p.ID
				out = append(out, m)
			}
		}
		return out
	}
	if p.Account != nil || p.IsRemoteOwl() || len(p.PlanVideos()) > 0 || FilmsMiniMax(p) || VideoBase(p) == "" {
		return nil
	}
	out := catalog.LiveVideomakers(p.ID)
	for i := range out {
		out[i].Provider = p.ID
	}
	if IsArk(p) {
		// a Volcengine Ark key's Seedance models (pay-as-you-go, or one
		// added by hand), those its list has and those the user picked, as
		// Drawers takes a Seedream; Ark makes them at its own
		// content-generation tasks (arkFilms). A list fetched now has them
		// as LiveVideomakers already (its domain VideoGeneration); one
		// fetched before has them among its chat models, until the next
		// fetch
		ms := slices.Clone(avail())
		for _, id := range p.Models {
			ms = append(ms, catalog.Model{ID: id, Name: id})
		}
		for _, m := range ms {
			if arkVideoModel(m.ID) && !slices.ContainsFunc(out, func(o catalog.Model) bool { return o.ID == m.ID }) {
				m.Provider, m.Films = p.ID, true
				out = append(out, m)
			}
		}
	}
	// those the user said make videos, whatever the list says, and none
	// they said draws (shen-joe, #1399: a relay whose /models marks none)
	for _, id := range p.KindModels(provider.KindVideo) {
		if !slices.ContainsFunc(out, func(m catalog.Model) bool { return m.ID == id }) {
			out = append(out, kindModel(p, id))
		}
	}
	return slices.DeleteFunc(out, func(m catalog.Model) bool { return p.ModelKind(m.ID) == provider.KindImage })
}

// videoBase is the root of the OpenAI-shaped videos API of another owl
// or a provider set up with a base URL: its Chat base, or a Responses-only
// relay's Responses base, under which it serves the images API too; a
// plugin's fetch whatever API its chat is on (Provider.OpenAIBase).
func VideoBase(p provider.Provider) string {
	return strings.TrimRight(cmp.Or(p.OpenAIBase(), p.Base(provider.Responses)), "/")
}

// arkVideoModel is whether id, a model of a Volcengine Ark key's list, is
// one of Ark's Seedance video models (doubao-seedance-1-0-pro-250528,
// doubao-seedance-2-0-260128…).
func arkVideoModel(id string) bool {
	return strings.Contains(strings.ToLower(id), "seedance")
}

// videomaker is the model a request that names none makes its video with:
// the Settings' VideoGen while it resolves, else AutoVideomaker's, unless
// the Settings turned image generation off, which turns video off with
// it. None when it is off or no provider makes videos.
func Videomaker() (string, bool) {
	st := settings.Load()
	if st.ImageGen == "off" {
		return "", false
	}
	if v := st.VideoGen; v != "" && VideomakerMissingOf(v) == "" {
		return v, true
	}
	m := AutoVideomaker()
	return m, m != ""
}

// VideomakerMissing is the model Settings › Models › Images › Video generation
// names when owl can't make videos with it any more, so that
// AutoVideomaker's makes them in its place, as DrawerMissing is Image
// generation's. "" when none is named or it resolves.
func VideomakerMissing() string { return VideomakerMissingOf(settings.Shared().VideoGen) }

// VideomakerMissingOf is v, a Video generation pick, when owl can't
// make videos with it: its provider is gone, off or decide-only, or no
// longer has it among its Videomakers (a custom provider's model the user
// no longer marks a video model, #1399). A routing group resolves while
// one of its members makes videos.
func VideomakerMissingOf(v string) string {
	if v == "" {
		return ""
	}
	if provider.IsGroupRef(v) {
		if _, _, ok := MediaGroupFirst(v, provider.KindVideo); ok {
			return ""
		}
		return v
	}
	id, model, _ := strings.Cut(v, "/")
	p, err := provider.Find(id)
	if err != nil || !p.On() || p.DecideOnly() {
		return v
	}
	if slices.ContainsFunc(Videomakers(*p), func(m catalog.Model) bool { return m.ID == model }) {
		return ""
	}
	return v
}

// AutoVideomaker is the model a request that names none makes its video
// with: the first model of the first provider that makes any. "" when none
// can. A MiniMax API key's H3 comes after every other: it is paid by the
// second from the key's balance, and a key set up for chat would
// otherwise take videos a subscription made before.
func AutoVideomaker() string {
	paid := ""
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		if ms := OfferedVideomakers(p); len(ms) > 0 {
			if FilmsMiniMax(p) {
				if paid == "" {
					paid = p.ID + "/" + ms[0].ID
				}
				continue
			}
			return p.ID + "/" + ms[0].ID
		}
	}
	return paid
}
