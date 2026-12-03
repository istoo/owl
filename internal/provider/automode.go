package provider

import (
	"slices"

	"github.com/istoo/owl/internal/catalog"
)

// AutoModeReviewed reports whether a request for model on p can have its
// actions reviewed by Anthropic for Claude Code's auto mode: the Claude
// subscription (the bridge hands the review to Claude Code's own binary),
// a Claude model (Anthropic's API, a relay in front of it, Bedrock's or
// Vertex's names for it), or anything on Anthropic's own API. No other
// vendor runs Anthropic's classifier, and owl answers none on its
// behalf: another subscription's or a plugin's Claude model (Copilot,
// Kiro, Cursor…) is that vendor's service, which turns the safeguards
// away (#1756) or drops them, so it isn't reviewed by its name alone.
func AutoModeReviewed(p Provider, model string) bool {
	if HostOf(p.Base(Anthropic)) == "api.anthropic.com" {
		return true
	}
	if p.Account != nil {
		return p.Account.Agent == "claude"
	}
	return catalog.AnthropicModel.MatchString(model)
}

// AutoModeReviewable reports whether Claude Code, asking for model at p
// through owl, can have its actions reviewed: AutoModeReviewed, on a
// route that reaches the Messages API. A Claude model p serves only on
// Chat or Responses (a relay with no Anthropic endpoint, or one the user
// set to be asked on another API) is asked translated, and a translation
// carries neither the safeguards nor their results (nexnull on Discord).
// The agent's wiring asks this before a request is made; serverReview,
// on the Messages route already, asks AutoModeReviewed.
func AutoModeReviewable(p Provider, model string) bool {
	if !AutoModeReviewed(p, model) {
		return false
	}
	if p.Account != nil {
		return true // the Claude subscription, through Claude Code's own binary
	}
	if p.Base(Anthropic) == "" {
		return false
	}
	apis := p.APIs(model)
	return apis == nil || slices.Contains(apis, Anthropic)
}

// AutoModeAnswered reports whether Claude Code, asking for model at p
// through owl, surely gets the review's results back: AutoModeReviewable
// on Anthropic's own API, or on the Claude subscription. A relay in front
// of Anthropic is sent the safeguards (AutoModeReviewed) but may drop the
// results, which 2.1.322 with its telemetry off reads as no check at all.
func AutoModeAnswered(p Provider, model string) bool {
	if !AutoModeReviewable(p, model) {
		return false
	}
	if p.Account != nil {
		return p.Account.Agent == "claude"
	}
	return HostOf(p.Base(Anthropic)) == "api.anthropic.com"
}
