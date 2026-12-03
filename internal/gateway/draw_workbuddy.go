package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
)

// A WorkBuddy plan draws with the image models its product config lists:
// GET <site>/v3/config, signed as a chat is, names them among its models by
// tag ("text-to-image", "image-to-image"); which ones goes by the account,
// its build and the User-Agent its sign-in sends (the China build lists
// hunyuan-image-v3.0-art to the desktop app, hunyuan-image-alpha and its
// -edit to the CLI; WorkBuddy AI gpt-image-2.5-sunburst). They are asked as
// WorkBuddy's CLI asks them, at <site>/v2/images/generations and
// /v2/images/edits, in JSON, an edit's images as data URLs; the answer is
// OpenAI's wrapped in WorkBuddy's {code, msg, data}. Hunyuan answers with
// an image's URL, GPT Image with its bytes when asked for b64_json. Each
// image costs the plan's credits, so AutoDrawer never picks one.
//
// It is the same for the built-in and for a WorkBuddy moved onto its
// plugin (@magpie-community/opencode-workbuddy-auth): owl shapes the
// request, the plugin's fetch signs and sends it.

// drawsWorkBuddy is whether p is a WorkBuddy plan, the China build's or
// WorkBuddy AI's: the built-in's, or the WorkBuddy plugin's.
func drawsWorkBuddy(p provider.Provider) bool {
	return isWorkBuddy(p) && p.Base(provider.Chat) != ""
}

// wbConfigSaid words a WorkBuddy config's HTTP error with the gateway's one
// reader of vendor error bodies: the fetch keeps the status and body, which
// a lower package can't say in the gateway's words.
func wbConfigSaid(err error) error {
	var ce *provider.WBImageConfigError
	if errors.As(err, &ce) {
		return fmt.Errorf("%s's config: %d%s", ce.Provider, ce.Status, errorSaid(ce.Body))
	}
	return err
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

// drawWorkBuddy asks WorkBuddy's images API as its CLI does: GPT Image with
// OpenAI's parameters and b64_json, Hunyuan with the prompt, n and size
// alone; an edit goes to the model that edits (WBEditor), its images as
// data URLs.
func (s *Server) drawWorkBuddy(ctx context.Context, p provider.Provider, model string, d drawing) (drawn, int, error) {
	target := model
	if len(d.Images) > 0 {
		ms, err := provider.WBImageModelsOf(ctx, s.client, p, true)
		if err != nil {
			return drawn{}, 502, wbConfigSaid(err)
		}
		if target = provider.WBEditor(ms, model); target == "" {
			return drawn{}, 400, fmt.Errorf("%s draws %s from a prompt only: its config lists no model to edit images with", p.Name, model)
		}
	}
	gpt := strings.Contains(strings.ToLower(target), "gpt-image")
	req := map[string]any{"model": target, "prompt": d.Prompt, "n": d.N}
	if d.Size != "" && (gpt || d.Size != "auto") {
		req["size"] = d.Size
	}
	if gpt {
		for k, v := range map[string]string{"quality": d.Quality, "background": d.Background, "output_format": d.Format} {
			if v != "" {
				req[k] = v
			}
		}
		req["response_format"] = "b64_json"
	}
	url := strings.TrimRight(p.Base(provider.Chat), "/") + "/images/generations"
	if len(d.Images) > 0 {
		var imgs []string
		for _, pic := range d.Images {
			imgs = append(imgs, pic.dataURL())
		}
		req["image"] = imgs
		if gpt && d.Mask != nil {
			req["mask"] = d.Mask.dataURL()
		}
		url = strings.TrimRight(p.Base(provider.Chat), "/") + "/images/edits"
	}
	body, _ := json.Marshal(req)
	b, code, err := s.send(ctx, p, url, "application/json", body, true)
	if err != nil {
		return drawn{}, code, err
	}
	// OpenAI's answer is WorkBuddy's data
	var env struct {
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &env) == nil && len(env.Code) > 0 {
		if c := strings.Trim(string(env.Code), `"`); c != "0" {
			return drawn{}, 502, fmt.Errorf("%s: %s (%s)", provider.HostOf(url), cmp.Or(env.Msg, "error"), c)
		}
		if len(env.Data) > 0 && env.Data[0] == '{' {
			b = env.Data
		}
	}
	return readImagesAnswer(p, url, b, code)
}
