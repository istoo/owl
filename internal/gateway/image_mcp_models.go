package gateway

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/access"
	"github.com/istoo/owl/internal/mcpwire"
	"github.com/istoo/owl/internal/media"
	"github.com/istoo/owl/internal/provider"
)

// generate_image and generate_video take the model to use (XYenon on
// Discord): one of those set up for it, as provider/model, else the one
// Settings › Models › Images picks. The tool's schema lists those the caller may use
// (mediaModelsFor), and a model none of them is, is a tool error naming
// them, never a drawing with another. The model chosen is named to the
// images and videos APIs, so a gateway key's models hold it there as they
// hold one named at /v1/images (keyHolds, #882): that check is the API's,
// on every route to it.

// mediaEnumMost is the most models a tool's schema lists as its model's
// enum; more are described instead, and named in full by the error an
// unknown one gets.
const mediaEnumMost = 40

// mediaModelsFor is mediaModels less those r's gateway key may not use.
func mediaModelsFor(r *http.Request, video bool) (all, shown []string, def string) {
	all, def = media.MediaModels(video)
	who, held := keyListHolds(r)
	if !held {
		if !withGatewayKey(r) || !provider.GroupsBound() {
			return all, all, def
		}
		for _, ref := range all { // less a group bound to other keys
			if g, _, ok := provider.FindGroup(ref); !ok || !groupBarred(who, g) {
				shown = append(shown, ref)
			}
		}
		return all, shown, def
	}
	for _, ref := range all {
		if refAllowed(who, ref) {
			shown = append(shown, ref)
		}
	}
	return all, shown, def
}

// refAllowed says the key may use ref, a model or a routing group.
func refAllowed(who access.Identity, ref string) bool {
	if provider.IsGroupRef(ref) {
		g, ms, ok := provider.FindGroup(ref)
		return ok && groupAllowed(who, g, ms)
	}
	return allows(who, ref)
}

// mediaModelProp is the model argument's schema: the models shown, as an
// enum while they are few.
func mediaModelProp(video bool, shown []string, def string) map[string]any {
	what := "image"
	if video {
		what = "video"
	}
	d := "The " + what + " model to use, as provider/model."
	switch {
	case def == "":
		d += " Leave it out: none is set up in Owl."
	case video:
		d += " Leave it out to use the video model set up in Owl (now " + def + ")."
	default:
		d += " Leave it out to use the one set in Owl (Settings → Models → Images → Image generation; now " + def + ")."
	}
	prop := map[string]any{"type": "string"}
	switch n := len(shown); {
	case n > mediaEnumMost:
		d += fmt.Sprintf(" One of the %d %s models set up in Owl, such as %s; an unknown one is refused with the full list.", n, what, strings.Join(shown[:3], ", "))
	case n > 0:
		prop["enum"] = slices.Clone(shown)
	case def != "":
		d += " No other can be picked here."
	}
	prop["description"] = d
	return prop
}

// pickMediaModel is the model asked stands for: one of all, by its whole
// id or by a bare id only one of them has; a ChatGPT account's other GPT
// Image names as its one (ListedDrawer); or a newer model of a family a
// subscription serves before owl lists it (drawsFamily,
// grokVideoFamily), as the APIs take it. Else an error that names those
// shown.
func pickMediaModel(tool, asked string, video bool, all, shown []string, def string) (string, error) {
	asked = strings.TrimSpace(asked)
	if !video && strings.Contains(asked, "/") {
		if l := media.ListedDrawer(asked); slices.Contains(all, l) {
			asked = l
		}
	}
	if slices.Contains(all, asked) {
		return asked, nil
	}
	if !strings.Contains(asked, "/") && asked != "" {
		var same []string
		for _, ref := range all {
			if _, id, _ := strings.Cut(ref, "/"); id == asked && !provider.IsGroupRef(ref) {
				same = append(same, ref)
			}
		}
		switch len(same) {
		case 1:
			return same[0], nil
		case 0:
		default:
			return "", fmt.Errorf("%s: more than one provider has %q; name it with its provider: %s", tool, asked, strings.Join(same, ", "))
		}
	}
	if p, id, ok := provider.Resolve(asked); ok && strings.Contains(asked, "/") && p.On() && !p.DecideOnly() {
		if video && media.DrawsGrok(p) && strings.HasPrefix(id, grokVideoFamily) || !video && media.DrawsFamily(p, id) {
			return asked, nil
		}
	}
	what, a := "image", "an image"
	if video {
		what, a = "video", "a video"
	}
	if def == "" {
		return "", fmt.Errorf("%s: no %s model is set up in Owl", tool, what)
	}
	if len(shown) == 0 {
		return "", fmt.Errorf("%s: %q isn't %s model that can be used here; leave model out to use the default", tool, asked, a)
	}
	list := shown
	more := ""
	if len(list) > 100 {
		list, more = list[:100], ", and "+strconv.Itoa(len(shown)-100)+" more"
	}
	return "", fmt.Errorf("%s: %q isn't %s model that can be used here. Pick one of: %s%s; or leave model out to use the default (%s)", tool, asked, a, strings.Join(list, ", "), more, def)
}

// mediaModelFor is the model r's call of tool asked for (pickMediaModel),
// among those r's key may use.
func mediaModelFor(r *http.Request, tool, asked string) (string, error) {
	video := tool == mcpwire.GenerateVideoTool
	all, shown, def := mediaModelsFor(r, video)
	return pickMediaModel(tool, asked, video, all, shown, def)
}
