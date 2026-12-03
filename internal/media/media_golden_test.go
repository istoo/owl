package media

// The draw and video selection recorded on the gateway before governance
// batch 80 moved it here, so the move can be checked line for line: which
// models each provider offers, which one a request that names none picks,
// what a group resolves to, and which provider lists or hides a model. The
// fixture was built on 8f4eca56f by a probe in internal/gateway.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
)

var updateMediaGolden = flag.Bool("update-media-golden", false, "rewrite testdata/media_golden.json")

const mediaGoldenPath = "testdata/media_golden.json"

func goldenModels(ms []catalog.Model) []string {
	var out []string
	for _, m := range ms {
		out = append(out, fmt.Sprintf("%s|%s|draws=%v|images=%v|films=%v|name=%s", m.ID, m.Provider, m.Draws, m.Images, m.Films, m.Name))
	}
	return out
}

func goldenMembers(ms []provider.Member) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Provider.ID+"/"+m.Model)
	}
	return out
}

func goldenHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
}

func mediaGolden(t *testing.T) map[string]any {
	t.Helper()
	goldenHome(t)
	provider.ResetWBImagesForTest()
	t.Cleanup(provider.ResetWBImagesForTest)
	wasGen, wasVideo := settings.Load().ImageGen, settings.Load().VideoGen
	t.Cleanup(func() {
		st := settings.Load()
		st.ImageGen, st.VideoGen = wasGen, wasVideo
		settings.Save(st)
	})

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(provider.Save(provider.Provider{ID: "oa", Name: "OpenAI Key", Chat: "https://oa.example/v1", Key: "k", Models: []string{"gpt-image-2", "gpt-image-2.5", "text-oa"}}))
	must(catalog.SaveLive("oa", "https://oa.example/v1", []catalog.Model{
		{ID: "gpt-image-2", Name: "GPT Image 2", Draws: true, Price: &catalog.Price{Input: 5, Output: 30}},
		{ID: "gpt-image-2.5", Name: "GPT Image 2.5", Draws: true},
		{ID: "gpt-image-2.6-sunburst", Name: "GPT Image 2.6 Sunburst", Draws: true},
		{ID: "text-oa", Name: "Text OA"},
	}))
	must(provider.Save(provider.Provider{ID: "mx", Name: "MiniMax", Chat: "https://api.minimax.io/v1", Key: "k"}))
	must(provider.Save(provider.Provider{ID: "relay", Name: "Relay", Chat: "https://relay.example/v1", Key: "k", Models: []string{"seedream-4", "vid-1", "text-1"}}))
	must(catalog.SaveLive("relay", "https://relay.example/v1", []catalog.Model{
		{ID: "seedream-4", Name: "Seedream 4", Draws: true, Price: &catalog.Price{Input: 2, Output: 8}},
		{ID: "vid-1", Name: "Vid 1", Films: true},
		{ID: "text-1", Name: "Text 1"},
	}))
	must(provider.Save(provider.Provider{ID: "ark", Name: "Ark", Chat: "https://ark.cn-beijing.volces.com/api/v3", Key: "k", Models: []string{"doubao-seedance-1-0-pro-250528", "doubao-seedream-5-0-260628"}}))
	must(catalog.SaveLive("ark", "https://ark.cn-beijing.volces.com/api/v3", []catalog.Model{
		{ID: "doubao-seedance-1-0-pro-250528", Name: "Seedance", Films: true},
		{ID: "doubao-seedream-5-0-260628", Name: "Seedream 5", Draws: true},
	}))
	must(provider.Save(provider.Provider{ID: "hd", Name: "Hidden", Chat: "https://hd.example/v1", Key: "k"}))
	must(catalog.SaveLive("hd", "https://hd.example/v1", []catalog.Model{
		{ID: "gpt-image-hidden", Name: "Hidden Drawer", Draws: true},
		{ID: "gpt-image-shown", Name: "Shown Drawer", Draws: true},
	}))
	hd, err := provider.Find("hd")
	must(err)
	hd.HiddenDrawers = []string{"gpt-image-hidden"}
	must(provider.Save(*hd))

	must(provider.SaveGroup(provider.Group{ID: "painters", Name: "Painters", Members: []string{"oa/gpt-image-2", "relay/seedream-4"}}))
	must(provider.SaveGroup(provider.Group{ID: "talkers", Name: "Talkers", Members: []string{"relay/text-1"}}))

	codex := provider.Provider{ID: "codex", Name: "ChatGPT", Account: &provider.Account{Agent: "codex", User: "u"}, Responses: "https://chatgpt.com/backend-api/codex"}
	grok := provider.Provider{ID: "grok", Name: "Grok", Account: &provider.Account{Agent: "grok", User: "u"}, Responses: "https://cli-chat-proxy.grok.com/v1"}
	copilot := provider.Provider{ID: "copilot", Name: "Copilot", Account: &provider.Account{Agent: "copilot", User: "u"}}
	muse := provider.PluginForTest("muse", "muse")
	muse.Responses = "https://muse.example/v1"
	pluginP := provider.PluginForTest("sensenova-plugin", "sensenova")
	google := provider.Provider{ID: "agy", Name: "Antigravity", Account: &provider.Account{Agent: "antigravity", User: "u"}}
	inert := provider.Provider{ID: "inert", Name: "Inert", Key: "k"}

	wbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":0,"msg":"OK","data":{"models":[
			{"id":"hy3","name":"Hy3"},
			{"id":"hunyuan-image-alpha","name":"Hunyuan Image Alpha","tags":["text-to-image"]},
			{"id":"hunyuan-image-alpha-edit","name":"Hunyuan Image Alpha Edit","tags":["image-to-image"]},
			{"id":"gpt-image-2.5-sunburst","name":"GPT Image 2.5 Sunburst","tags":["text-to-image","image-to-image"]}]}}`)
	}))
	t.Cleanup(wbSrv.Close)
	wb := provider.Provider{ID: "wb", Name: "WorkBuddy", Chat: wbSrv.URL + "/v1", Account: &provider.Account{Agent: "workbuddy", User: "u"}}
	if _, err := provider.WBImageModelsOf(context.Background(), wbSrv.Client(), wb, true); err != nil {
		t.Fatal(err)
	}
	// the config's address is the test's port, which changes each run; the
	// list is kept by id and account, so the selection is what is recorded
	wb.Chat = "https://workbuddy.example/v1"

	rec := map[string]any{}
	put := func(k string, v any) { rec[k] = v }

	for _, p := range []provider.Provider{codex, grok, copilot, muse, pluginP, google, wb, inert} {
		put("Drawers/"+p.ID, goldenModels(Drawers(p)))
		put("drawsCodex/"+p.ID, DrawsCodex(p))
		put("drawsGrok/"+p.ID, DrawsGrok(p))
		put("drawsMuse/"+p.ID, DrawsMuse(p))
		put("drawsCopilot/"+p.ID, DrawsCopilot(p))
		put("drawsWorkBuddy/"+p.ID, DrawsWorkBuddy(p))
		put("VendorPicksDrawer/"+p.ID, VendorPicksDrawer(p))
		put("Videomakers/"+p.ID, goldenModels(Videomakers(p)))
		put("filmsMiniMax/"+p.ID, FilmsMiniMax(p))
		put("minimaxHost/"+p.ID, MinimaxHost(p))
		put("videoBase/"+p.ID, VideoBase(p))
		put("isArk/"+p.ID, IsArk(p))
		put("isWorkBuddy/"+p.ID, IsWorkBuddy(p))
		put("googleAccount/"+p.ID, GoogleAccount(p))
		put("canDecide/"+p.ID, CanDecide(p))
	}
	put("DrawersOf/plugin-avail", goldenModels(DrawersOf(pluginP, func() []catalog.Model {
		return []catalog.Model{{ID: "sensenova-u1.5-lite", Draws: true}, {ID: "plain-chat"}}
	})))
	put("DrawersOf/google-avail", goldenModels(DrawersOf(google, func() []catalog.Model {
		return []catalog.Model{{ID: "gemini-3.1-flash-image", Draws: true}, {ID: "gemini-3-pro"}}
	})))
	put("DrawersOf/offered-list", goldenModels(DrawersOf(codex, func() []catalog.Model { return nil })))
	put("ImageModels", ImageModels())
	put("mediaModels/false", func() []string { a, d := MediaModels(false); return append([]string{"def=" + d}, a...) }())
	put("mediaModels/true", func() []string { a, d := MediaModels(true); return append([]string{"def=" + d}, a...) }())

	hd2, _ := provider.Find("hd")
	put("OfferedDrawers/hd", goldenModels(OfferedDrawers(*hd2)))
	put("Drawers/hd", goldenModels(Drawers(*hd2)))
	put("DrawerHidden", []any{DrawerHidden("hd/gpt-image-hidden"), DrawerHidden("hd/gpt-image-shown"), DrawerHidden("nope/gpt-image-hidden"), DrawerHidden("group/painters")})

	listed := map[string]string{}
	for _, ref := range []string{"codex/gpt-image-2.5", "codex/gpt-image-2", "oa/gpt-image-2.5", "codex/gpt-6.1-sol", "gone/gpt-image-2.5", "group/painters", "off", ""} {
		listed[ref] = ListedDrawer(ref)
	}
	put("ListedDrawer", listed)
	put("drawsFamily", []any{DrawsFamily(codex, "gpt-image-9"), DrawsFamily(grok, "grok-imagine-image-9"), DrawsFamily(muse, "muse-image-2"), DrawsFamily(oaOf(t), "gpt-image-9")})
	put("drawnAs", DrawnAs(oaOf(t), "gpt-image-2"))
	put("drawsModel", []any{DrawsModel(oaOf(t), "gpt-image-2"), DrawsModel(oaOf(t), "text-oa")})
	put("resolveDrawing", func() [][]any {
		var out [][]any
		for _, id := range []string{"gpt-image-2", "oa/gpt-image-2", "group/painters", "group/talkers", "relay/seedream-4", "missing/none"} {
			p, m, ok := ResolveDrawing(id)
			out = append(out, []any{p.ID, m, ok})
		}
		return out
	}())
	put("GroupDraws", map[string]bool{"group/painters": GroupDraws("group/painters"), "group/talkers": GroupDraws("group/talkers"), "group/nope": GroupDraws("group/nope")})
	if _, ms, ok := DrawingMembers("group/painters"); ok {
		put("drawingMembers/painters", goldenMembers(ms))
	}

	for _, gen := range []string{"oa/gpt-image-2", "", "off", "missing/gpt-image-9", "group/painters", "group/talkers"} {
		st := settings.Load()
		st.ImageGen = gen
		must(settings.Save(st))
		put("settings/"+gen+"/Drawer", Drawer())
		put("settings/"+gen+"/DrawerMissing", DrawerMissing())
		put("settings/"+gen+"/DrawerMissingOf", DrawerMissingOf(gen))
		put("settings/"+gen+"/AutoDrawer", AutoDrawer())
		put("settings/"+gen+"/ImageModels", ImageModels())
		put("settings/"+gen+"/mediaModels", func() []string { a, d := MediaModels(false); return append([]string{"def=" + d}, a...) }())
	}
	st := settings.Load()
	st.ImageGen, st.VideoGen = wasGen, wasVideo
	must(settings.Save(st))

	put("VideomakersOf/relay", goldenModels(VideomakersOf(oaOf(t), func() []catalog.Model {
		return []catalog.Model{{ID: "vid-2", Films: true}, {ID: "seedream-4", Draws: true}}
	})))
	put("OfferedVideomakers/mx", goldenModels(OfferedVideomakers(mxOf(t))))
	put("VideomakerMissingOf", func() map[string]string {
		out := map[string]string{}
		for _, v := range []string{"", "mx/MiniMax-H3", "mx/nope", "group/painters", "group/talkers", "missing/x"} {
			out[v] = VideomakerMissingOf(v)
		}
		return out
	}())
	for _, c := range []struct{ image, video string }{{"", "mx/MiniMax-H3"}, {"", ""}, {"off", ""}, {"", "group/painters"}} {
		s := settings.Load()
		s.ImageGen, s.VideoGen = c.image, c.video
		must(settings.Save(s))
		key := c.image + "/" + c.video
		put("videoSettings/"+key+"/Videomaker", func() []any { m, ok := Videomaker(); return []any{m, ok} }())
		put("videoSettings/"+key+"/VideomakerMissing", VideomakerMissing())
		put("videoSettings/"+key+"/AutoVideomaker", AutoVideomaker())
	}
	rest := settings.Load()
	rest.ImageGen, rest.VideoGen = wasGen, wasVideo
	must(settings.Save(rest))

	put("minimaxDrawers/mx", goldenModels(MinimaxDrawers(mxOf(t))))
	put("minimaxVideomakers/mx", goldenModels(minimaxVideomakers(mxOf(t))))
	put("arkVideoModel", map[string]bool{"doubao-seedance-1-0-pro-250528": arkVideoModel("doubao-seedance-1-0-pro-250528"), "gpt-image-2": arkVideoModel("gpt-image-2")})
	put("imagesOnly", []any{ImagesOnly([]string{"image"}), ImagesOnly([]string{"image", "text"}), ImagesOnly([]string{"text"})})
	put("pluginDrawsGemini", map[string]bool{"p/gemini-3-pro-image": PluginDrawsGemini(pluginP, "gemini-3-pro-image"), "p/plain": PluginDrawsGemini(pluginP, "plain")})
	put("kindModel", goldenModels([]catalog.Model{kindModel(oaOf(t), "gpt-image-2")}))

	kinds := map[string]string{"embedding": catalog.ServesEmbedding, "rerank": catalog.ServesRerank, "speech": catalog.ServesSpeech, "transcription": catalog.ServesTranscription, "decision": KindDecision, "video": provider.KindVideo}
	for name, kind := range kinds {
		f := ServesKind(kind)
		put("servesKind/"+name, map[string]bool{
			"mx/MiniMax-H3":           f(mxOf(t), "MiniMax-H3"),
			"relay/vid-1":             f(relayOf(t), "vid-1"),
			"codex/gpt-6-luna":        f(codex, "gpt-6-luna"),
			"codex/gpt-image-2":       f(codex, "gpt-image-2"),
			"grok/grok-imagine-image": f(grok, "grok-imagine-image"),
		})
	}
	grp := func(kind string) []any {
		g, ms, ok := MediaMembers("group/painters", kind)
		return []any{g.ID, goldenMembers(ms), ok}
	}
	put("mediaMembers/painters-embedding", grp(catalog.ServesEmbedding))
	put("mediaMembers/painters-video", grp(provider.KindVideo))
	put("bareRef", map[string]bool{"embed-1": bareRef("embed-1"), "BAAI/bge-m3": bareRef("BAAI/bge-m3"), "oa/text-oa": bareRef("oa/text-oa")})
	put("OffChatList", map[string]bool{"oa/text-oa": offChatList(oaOf(t), "text-oa"), "oa/gpt-image-2": offChatList(oaOf(t), "gpt-image-2")})
	first := func(ref, kind string) []any {
		p, m, ok := MediaGroupFirst(ref, kind)
		return []any{p.ID, m, ok}
	}
	put("mediaGroupFirst", [][]any{first("group/painters", provider.KindVideo), first("group/painters", catalog.ServesEmbedding), first("group/talkers", provider.KindVideo), first("missing/x", provider.KindVideo)})
	put("ServesDecision", map[string]bool{"codex/gpt-6-luna": ServesDecision(codex, "gpt-6-luna"), "oa/text-oa": ServesDecision(oaOf(t), "text-oa")})
	return rec
}

func TestMediaGolden(t *testing.T) {
	rec := mediaGolden(t)
	got, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *updateMediaGolden {
		if err := os.WriteFile(mediaGoldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(mediaGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("the selection changed:\n%s", firstDifference(string(want), string(got)))
	}
}

func firstDifference(want, got string) string {
	wl, gl := splitLines(want), splitLines(got)
	for i := 0; i < len(wl) && i < len(gl); i++ {
		if wl[i] != gl[i] {
			return fmt.Sprintf("line %d:\n want: %s\n  got: %s", i+1, wl[i], gl[i])
		}
	}
	return fmt.Sprintf("want %d lines, got %d", len(wl), len(gl))
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func oaOf(t *testing.T) provider.Provider {
	t.Helper()
	p, err := provider.Find("oa")
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

func relayOf(t *testing.T) provider.Provider {
	t.Helper()
	p, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

func mxOf(t *testing.T) provider.Provider {
	t.Helper()
	p, err := provider.Find("mx")
	if err != nil {
		t.Fatal(err)
	}
	return *p
}
