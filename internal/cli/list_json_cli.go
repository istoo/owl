package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/provider"
	stats "github.com/istoo/owl/internal/usage"
)

func takeJSONFlag(args []string) (bool, []string) {
	if i := slices.Index(args, "--json"); i >= 0 {
		return true, slices.Delete(slices.Clone(args), i, i+1)
	}
	return false, args
}

func writeIndentedJSON(out io.Writer, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(b))
	return err
}

type agentListItem struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Detected   bool              `json:"detected"`
	CLIMissing bool              `json:"cli_missing,omitempty"`
	Hidden     bool              `json:"hidden,omitempty"`
	Path       string            `json:"path,omitempty"`
	Values     map[string]string `json:"values,omitempty"`
	Failover   string            `json:"failover,omitempty"`
}

func writeAgentsJSON(out io.Writer, agents []*agent.Agent, detectedOnly bool, dimFrom int) error {
	items := make([]agentListItem, 0, len(agents))
	for i, a := range agents {
		det := detectedOnly || a.Detected()
		it := agentListItem{
			ID:         a.ID,
			Name:       a.Name,
			Detected:   det,
			CLIMissing: a.CLIMissing(),
			Hidden:     dimFrom >= 0 && i >= dimFrom,
		}
		if det {
			it.Path = tilde(a.Path)
			if !it.CLIMissing {
				it.Values = a.Values()
				it.Failover = a.FailoverSaid()
			}
		}
		items = append(items, it)
	}
	return writeIndentedJSON(out, items)
}

type providerListItem struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Preset    string   `json:"preset,omitempty"`
	Host      string   `json:"host,omitempty"`
	Off       bool     `json:"off,omitempty"`
	HasKey    bool     `json:"has_key"`
	Account   bool     `json:"account,omitempty"`
	Models    int      `json:"models"`
	Available int      `json:"available"`
	Uses      []string `json:"uses,omitempty"`
	Fallback  []string `json:"fallback,omitempty"`
	ListError string   `json:"list_error,omitempty"`
}

func writeProvidersJSON(out io.Writer) error {
	all := provider.All()
	if len(all) == 0 && len(provider.Excluded()) == 0 {
		if bad := provider.FileError(); bad != nil {
			return bad
		}
	}
	uses := usesByProvider()
	items := make([]providerListItem, 0, len(all))
	for _, p := range all {
		items = append(items, providerListItem{
			ID:        p.ID,
			Name:      p.Name,
			Preset:    p.Preset,
			Host:      p.Host(),
			Off:       p.Off,
			HasKey:    p.Key != "" || len(p.Keys) > 0,
			Account:   p.Account != nil,
			Models:    len(p.Exposed()),
			Available: len(p.Available()),
			Uses:      uses[p.ID],
			Fallback:  p.Fallback,
			ListError: p.ListError(),
		})
	}
	return writeIndentedJSON(out, items)
}

type groupListItem struct {
	ID       string   `json:"id"`
	Ref      string   `json:"ref"`
	Name     string   `json:"name"`
	Routing  string   `json:"routing"`
	Affinity string   `json:"affinity,omitempty"`
	Auto     bool     `json:"auto,omitempty"`
	Hidden   bool     `json:"hidden,omitempty"`
	Members  []string `json:"members"`
	Picked   string   `json:"picked,omitempty"`
	Rules    int      `json:"rules,omitempty"`
	Note     string   `json:"note,omitempty"`
	Uses     []string `json:"uses,omitempty"`
}

func writeGroupsJSON(out io.Writer) error {
	all := provider.Groups()
	uses := groupUses()
	items := make([]groupListItem, 0, len(all))
	for _, g := range all {
		members := g.Members
		if members == nil {
			members = []string{}
		}
		items = append(items, groupListItem{
			ID:       g.ID,
			Ref:      g.Ref(),
			Name:     g.Name,
			Routing:  g.Routing,
			Affinity: g.Affinity,
			Auto:     g.Auto,
			Hidden:   g.Hidden,
			Members:  members,
			Picked:   g.Picked(),
			Rules:    len(g.Rules),
			Note:     g.Note,
			Uses:     uses[g.Ref()],
		})
	}
	return writeIndentedJSON(out, items)
}

type modelListItem struct {
	ID       string   `json:"id"`
	Model    string   `json:"model,omitempty"`
	Name     string   `json:"name,omitempty"`
	Provider string   `json:"provider,omitempty"`
	Group    string   `json:"group,omitempty"`
	Efforts  []string `json:"efforts,omitempty"`
}

type modelsListResponse struct {
	Agent       string          `json:"agent,omitempty"`
	Models      []modelListItem `json:"models"`
	HiddenCount int             `json:"hidden_count,omitempty"`
}

func writeModelsJSON(out io.Writer, agentID string, entries, hidden []provider.Entry) error {
	items := make([]modelListItem, 0, len(entries))
	for _, e := range entries {
		items = append(items, modelListItem{
			ID:       e.ID,
			Model:    e.Model,
			Name:     e.Name,
			Provider: e.Provider.ID,
			Group:    e.Group,
			Efforts:  e.Efforts,
		})
	}
	return writeIndentedJSON(out, modelsListResponse{
		Agent:       agentID,
		Models:      items,
		HiddenCount: len(hidden),
	})
}

type usageJSONResponse struct {
	Period  string        `json:"period"`
	Gateway stats.Summary `json:"gateway"`
	Direct  stats.Summary `json:"direct"`
	Path    string        `json:"path"`
}
