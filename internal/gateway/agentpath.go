package gateway

import (
	"context"
	"net/http"
	"strings"

	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/usage"
)

// agentPathCtx holds the agent a request's path named (takeAgentPath).
type agentPathCtx struct{}

// takeAgentPath is r without the AgentPath its path begins with, the agent
// it names kept for agentOf: /agent/openbot/v1/chat/completions is
// /v1/chat/completions from OpenBot. A path naming no agent owl knows is
// left as it is.
func takeAgentPath(r *http.Request) *http.Request {
	rest, ok := strings.CutPrefix(r.URL.Path, gwaddr.AgentPath)
	if !ok {
		return r
	}
	id, rest, _ := strings.Cut(rest, "/")
	if id == "" || !usage.IsAgent(id) {
		return r
	}
	r2 := r.Clone(context.WithValue(r.Context(), agentPathCtx{}, usage.AgentOf(id)))
	r2.URL.Path = "/" + rest
	if raw := r2.URL.RawPath; raw != "" {
		if rawRest, ok := strings.CutPrefix(raw, gwaddr.AgentPath+id); ok {
			r2.URL.RawPath = "/" + strings.TrimPrefix(rawRest, "/")
		} else {
			r2.URL.RawPath = ""
		}
	}
	r2.RequestURI = r2.URL.RequestURI()
	return r2
}

// pathAgent is the agent r's path named (takeAgentPath), or "".
func pathAgent(r *http.Request) string {
	id, _ := r.Context().Value(agentPathCtx{}).(string)
	return id
}
