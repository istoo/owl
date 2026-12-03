package provider

// WorkBuddy's product config names the image models a plan draws with, by
// tag ("text-to-image", "image-to-image"); which ones goes by the account,
// its build and the User-Agent its sign-in sends. The cache here keeps each
// account's list for an hour and asks again in the background, so a caller
// drawing never waits on <site>/v3/config.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/istoo/owl/internal/netproxy"
)

// wbImagesFor is how long a plan's image models are kept before its config
// is asked again; wbImagesRetry how long a failed ask waits to be retried.
const (
	wbImagesFor   = time.Hour
	wbImagesRetry = 5 * time.Minute
)

// WBImageModel is an image model a WorkBuddy config lists.
type WBImageModel struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

func (m WBImageModel) Tagged(tag string) bool {
	return slices.ContainsFunc(m.Tags, func(t string) bool { return strings.EqualFold(strings.TrimSpace(t), tag) })
}

// WBEditor is the model an edit of model's images is asked of: model when
// it takes images, else the one listed for that beside it (WorkBuddy's CLI
// pairs hunyuan-image-alpha with hunyuan-image-alpha-edit). "" for none.
func WBEditor(ms []WBImageModel, model string) string {
	for _, m := range ms {
		if m.ID == model && m.Tagged("image-to-image") {
			return m.ID
		}
	}
	for _, m := range ms {
		if m.ID == model+"-edit" && m.Tagged("image-to-image") {
			return m.ID
		}
	}
	return ""
}

// wbImageList is what a plan's config last said, or why it couldn't.
type wbImageList struct {
	models []WBImageModel
	at     time.Time
	err    error
	asking bool
}

var wbImages = struct {
	sync.Mutex
	m map[string]*wbImageList
}{m: map[string]*wbImageList{}}

// WBConfigClient asks a config the gateway isn't asking for a request:
// through the account's proxy, as the gateway's own client does.
var WBConfigClient = &http.Client{Timeout: 30 * time.Second, Transport: netproxy.Dispatch(&http.Transport{
	Proxy:             netproxy.Func,
	ForceAttemptHTTP2: true,
})}

// wbImagesKey names a plan's account. The gateway's accountOf, which a
// lower package can't import, is this nil-safe read of the same field.
func wbImagesKey(p Provider) string {
	account := ""
	if p.Account != nil {
		account = p.Account.User
	}
	return p.ID + "\x00" + account
}

// WBImageModelsOf is the image models p's config lists, as last asked
// within wbImagesFor. With wait it asks the config when that is older and
// answers with what it says; without, it answers at once with what it has
// (nothing, the first time) and asks in the background.
func WBImageModelsOf(ctx context.Context, client *http.Client, p Provider, wait bool) ([]WBImageModel, error) {
	key := wbImagesKey(p)
	wbImages.Lock()
	e := wbImages.m[key]
	if e != nil && !e.at.IsZero() {
		ttl := wbImagesFor
		if e.err != nil {
			ttl = wbImagesRetry
		}
		if time.Since(e.at) < ttl {
			ms, err := e.models, e.err
			wbImages.Unlock()
			if len(ms) > 0 {
				err = nil
			}
			return ms, err
		}
	}
	if e == nil {
		e = &wbImageList{}
		wbImages.m[key] = e
	}
	if !wait {
		ms := e.models
		if !e.asking {
			e.asking = true
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				wbAskImages(ctx, client, p, key)
			}()
		}
		wbImages.Unlock()
		return ms, nil
	}
	wbImages.Unlock()
	return wbAskImages(ctx, client, p, key)
}

// wbAskImages asks p's config for its image models and keeps the answer:
// a failure keeps the models it had.
func wbAskImages(ctx context.Context, client *http.Client, p Provider, key string) ([]WBImageModel, error) {
	ms, err := wbFetchImageModels(ctx, client, p)
	wbImages.Lock()
	defer wbImages.Unlock()
	e := wbImages.m[key]
	if e == nil {
		e = &wbImageList{}
		wbImages.m[key] = e
	}
	e.asking, e.at, e.err = false, time.Now(), err
	if err == nil {
		e.models = ms
	}
	if err != nil && len(e.models) > 0 {
		return e.models, nil
	}
	return ms, err
}

// WBImageConfigError is a WorkBuddy config that answered with an HTTP
// error. The body is kept because the gateway is the one that says a
// vendor's error in words (errorSaid); a caller with no such reader still
// gets the status.
type WBImageConfigError struct {
	Provider string
	Status   int
	Body     []byte
}

func (e *WBImageConfigError) Error() string {
	return fmt.Sprintf("%s's config: %d", e.Provider, e.Status)
}

// wbFetchImageModels asks <site>/v3/config, signed as p's chats are, for
// the models it tags as drawing.
func wbFetchImageModels(ctx context.Context, client *http.Client, p Provider) ([]WBImageModel, error) {
	origin := p.Origin(ctx)
	if origin == "" {
		return nil, fmt.Errorf("%s: no site to ask for its image models", p.Name)
	}
	ctx = p.Via(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/v3/config", nil)
	if err != nil {
		return nil, err
	}
	if err := p.Sign(ctx, req, Chat, nil); err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := p.Do(client, req) // a moved one's through its plugin
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return nil, &WBImageConfigError{Provider: p.Name, Status: res.StatusCode, Body: b}
	}
	var env struct {
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
		Data struct {
			Models []WBImageModel `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, fmt.Errorf("%s's config: %v", p.Name, err)
	}
	if c := strings.Trim(string(env.Code), `"`); c != "" && c != "0" && c != "null" {
		return nil, fmt.Errorf("%s's config: %s (%s)", p.Name, env.Msg, c)
	}
	var out []WBImageModel
	for _, m := range env.Data.Models {
		if m.ID != "" && (m.Tagged("text-to-image") || m.Tagged("image-to-image")) {
			out = append(out, m)
		}
	}
	return out, nil
}

// ResetWBImagesForTest forgets every plan's kept image models, so a test
// starts from no cache. Not for production.
func ResetWBImagesForTest() {
	wbImages.Lock()
	wbImages.m = map[string]*wbImageList{}
	wbImages.Unlock()
}

// AgeWBImagesForTest makes every kept list look d older, so a test can
// watch the background refresh without waiting out the TTL.
func AgeWBImagesForTest(d time.Duration) {
	wbImages.Lock()
	for _, e := range wbImages.m {
		e.at = e.at.Add(-d)
	}
	wbImages.Unlock()
}
