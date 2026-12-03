package provider

// The hooks below are what the gateway asks the agent package about a
// request, and what an owl tells of its agents. The gateway must not
// import the agent package (ADR 0003: the gateway is a lower tier); the
// agent package sets each of them in its init beside the function it
// supplies, and the gateway reads the variable. Nil reads as the sentence
// says: no stand-in, no group, no own models.

// StandIn is the model an agent is set to use in place of one it named that
// owl doesn't serve it: Claude Code asks for claude-haiku-… by name for
// its small tasks, whatever its haiku tier is set to, and that goes to the
// tier's model rather than to some provider that happens to list the name.
// "" leaves the model as asked. Set by the agent package's init
// (agent.StandIn).
var StandIn func(agent, model string) string

// SetToGroup reports whether owl set one of agent's fields to the
// routing group gid ("group/<id>"): the user picked that found group for
// the agent, so a bare model's name it asks for by (#750) stays on the
// group rather than going to the agent's own subscription (ownFirst).
// Set by the agent package's init; nil reads as no.
var SetToGroup func(agent, gid string) bool

// ClassifierStandIn is the model Claude Code's auto mode classifier goes
// to in place of the tier's it named, while that tier follows a main model
// /model has moved since owl wrote it; "" leaves it as asked. Set by the
// agent package's init (agent.ClassifierStandIn).
var ClassifierStandIn func(agent, model string) string

// CodexOwnOnly reports whether the Codex asking for its model list at
// CodexPath reaches owl for account failover alone, not connected to
// it (agent.CodexOwnOnly): it is then handed only its own models (#1385).
// Set by the agent package's init; nil, every Codex gets owl's models too.
var CodexOwnOnly func() bool

// CodexModelNow is the model this machine's Codex is set to
// (agent.CodexModelNow); nil, none.
var CodexModelNow func() string

// CodexSideModel is the model this machine's Codex is set to when it is
// one of owl's, picked beside Codex's ChatGPT sign-in, "" otherwise
// (agent.CodexSideModel).
var CodexSideModel func() string

// CodexSideSet says whether Codex's own config names the model for a side
// call ("memories": [memories] extract_model or consolidation_model), true when the config can't be
// read; nil leaves every such call as Codex sent it (agent.CodexSideSet).
var CodexSideSet func(which string) bool

// SharedAgentModels is the models this owl's agents are on as another
// owl is told them (JSON, provider.AgentModels), set by the agent
// package: the gateway doesn't read agents' configs.
var SharedAgentModels func() ([]byte, error)
