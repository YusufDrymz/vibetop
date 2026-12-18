// Package pricing estimates USD cost from token usage.
//
// The prices are estimates and may be outdated: they are hand-maintained,
// list prices in USD per million tokens, and some entries are guesses for
// models whose pricing was not verified (marked "estimate"). Treat the
// result as an order-of-magnitude indicator, not an invoice.
package pricing

import (
	"strings"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// price is USD per million tokens.
type price struct {
	Input, Output, CacheRead, CacheWrite float64
}

// table maps a model-name prefix to its price. The longest matching prefix
// wins, so specific entries override family entries.
var table = map[string]price{
	// Claude, Anthropic list prices as of 2026-11. Cache write is priced at
	// the 1-hour TTL rate (2x input), which is what Claude Code uses.
	"claude-fable-5-2":  {8, 40, 0.20, 16},
	"claude-fable-5-1":  {10, 50, 0.25, 20},
	"claude-fable-5":    {10, 50, 0.25, 20}, // cache read: estimate
	"claude-opus-5-5":   {4, 20, 0.20, 8},
	"claude-opus-5":     {5, 25, 0.50, 10},
	"claude-opus-4-8":   {5, 25, 0.50, 10},
	"claude-opus-4-7":   {5, 25, 0.50, 10},
	"claude-opus-4-6":   {5, 25, 0.50, 10},
	"claude-opus-4-5":   {5, 25, 0.50, 10},
	"claude-opus-4":     {15, 75, 1.50, 30}, // Opus 4 / 4.1
	"claude-sonnet-5-5": {2, 10, 0.10, 4},
	"claude-sonnet-5":   {2, 10, 0.20, 4},
	"claude-sonnet-4-6": {3, 15, 0.30, 6},
	"claude-sonnet-4":   {3, 15, 0.30, 6},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01, 0.20},
	"claude-haiku-4":    {1, 5, 0.10, 2}, // Haiku 4.5
	"claude-3-7-sonnet": {3, 15, 0.30, 6},
	"claude-3-5-sonnet": {3, 15, 0.30, 6},
	"claude-3-5-haiku":  {0.80, 4, 0.08, 1.60},

	// OpenAI. No separate cache write charge.
	// gpt-6.2-sol: Standard tier, short context (<272K input), from
	// developers.openai.com/api/docs/models/gpt-6.2-sol (2026-12).
	"gpt-6.2-sol": {2, 10, 0.10, 2.50},
	"gpt-5":       {1.25, 10, 0.125, 0},
	"gpt-5-mini":  {0.25, 2, 0.025, 0},
	"gpt-5-nano":  {0.05, 0.40, 0.005, 0},
	"gpt-5-codex": {1.25, 10, 0.125, 0},
	"gpt-5.1":     {1.25, 10, 0.125, 0}, // estimate
	"gpt-5.2":     {1.75, 14, 0.175, 0}, // estimate
	"codex-mini":  {1.50, 6, 0.375, 0},
	"codex":       {1.25, 10, 0.125, 0}, // estimate for other codex variants
	"o4-mini":     {1.10, 4.40, 0.275, 0},

	// Google Gemini, list prices for prompts <= 200k tokens, from
	// https://ai.google.dev/gemini-api/docs/pricing, checked 2026-12-18.
	// Standard tier, prompts up to 200K tokens. Gemini 2.5 rows were not
	// re-checked. Gemini CLI reports no cache writes, so that column is 0.
	"gemini-3.1-pro":        {2, 12, 0.20, 0},
	"gemini-3.1-flash-lite": {0.25, 1.50, 0.025, 0},
	"gemini-3.7-flash":      {0.75, 3.75, 0.075, 0}, // introductory rate until 2026-12-31; cache read estimate
	"gemini-3.8-flash":      {0.75, 3.75, 0.075, 0}, // introductory rate until 2026-12-31; cache read estimate
	"gemini-3-pro":          {2, 12, 0.20, 0},
	"gemini-3-flash":        {0.50, 3, 0.05, 0},
	"gemini-2.5-pro":        {1.25, 10, 0.125, 0},
	"gemini-2.5-flash":      {0.30, 2.50, 0.03, 0},
	"gemini-2.5-flash-lite": {0.10, 0.40, 0.01, 0},
}

// Cost returns the estimated USD cost of usage for model, and false when the
// model is not in the price table.
func Cost(model string, u agent.Usage) (float64, bool) {
	p, ok := lookup(model)
	if !ok {
		return 0, false
	}
	c := float64(u.Input)*p.Input +
		float64(u.Output)*p.Output +
		float64(u.CacheRead)*p.CacheRead +
		float64(u.CacheWrite)*p.CacheWrite
	return c / 1e6, true
}

func lookup(model string) (price, bool) {
	model = strings.ToLower(strings.TrimSpace(model))
	// Strip provider prefixes such as "anthropic/" or "openai/".
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}
	best, bestLen := price{}, 0
	for prefix, p := range table {
		if len(prefix) > bestLen && strings.HasPrefix(model, prefix) {
			best, bestLen = p, len(prefix)
		}
	}
	return best, bestLen > 0
}
