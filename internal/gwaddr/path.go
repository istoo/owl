package gwaddr

import "strings"

// CodexPath is where Codex's built-in OpenAI provider reaches owl, as its
// `openai_base_url`. Codex keeps its own sign-in and sends what it would send
// the ChatGPT backend: a request for one of its own models goes on there as
// it came, one for a owl model (a catalog id, provider/model) is served
// like any other, and the model list is OpenAI's with owl's added. Ending
// in /backend-api/codex keeps Codex treating it as that backend.
const CodexPath = "/backend-api/codex"

// AgentPath is the prefix of a gateway address that names the agent
// calling it, for an agent that can be given neither a key of its own
// (TokenFor) nor a User-Agent: OpenBot seals the key of an endpoint it
// lists in safeStorage, which owl doesn't open, and hands the endpoint
// to the OpenCode it runs, whose requests say "opencode/…". So its
// requests were counted and listed as OpenCode's (SSNQT on X). Given
// <gateway>/agent/openbot/v1, the gateway reads /agent/openbot off the
// path and serves the rest as it is.
const AgentPath = "/agent/"

// AgentURL is the gateway at gw, as the agent id reaches it (AgentPath).
func AgentURL(gw, id string) string { return strings.TrimRight(gw, "/") + AgentPath + id }
