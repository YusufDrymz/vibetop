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
	// Claude. Cache read is 0.1x input, 5-minute cache write is 1.25x input.
	"claude-opus-5":   {5, 25, 0.50, 6.25},   // estimate
	"claude-sonnet-5": {3, 15, 0.30, 3.75},   // estimate
	"claude-haiku-5":  {1, 5, 0.10, 1.25},    // estimate
	"claude-fable-5":  {10, 50, 1.00, 12.50}, // estimate

	"claude-opus-4":     {15, 75, 1.50, 18.75}, // Opus 4 / 4.1
	"claude-opus-4-5":   {5, 25, 0.50, 6.25},
	"claude-sonnet-4":   {3, 15, 0.30, 3.75},
	"claude-haiku-4":    {1, 5, 0.10, 1.25}, // Haiku 4.5
	"claude-3-7-sonnet": {3, 15, 0.30, 3.75},
	"claude-3-5-sonnet": {3, 15, 0.30, 3.75},
	"claude-3-5-haiku":  {0.80, 4, 0.08, 1.00},

	// OpenAI. No separate cache write charge.
	"gpt-5":       {1.25, 10, 0.125, 0},
	"gpt-5-mini":  {0.25, 2, 0.025, 0},
	"gpt-5-nano":  {0.05, 0.40, 0.005, 0},
	"gpt-5-codex": {1.25, 10, 0.125, 0},
	"gpt-5.1":     {1.25, 10, 0.125, 0}, // estimate
	"gpt-5.2":     {1.75, 14, 0.175, 0}, // estimate
	"codex-mini":  {1.50, 6, 0.375, 0},
	"codex":       {1.25, 10, 0.125, 0}, // estimate for other codex variants
	"o4-mini":     {1.10, 4.40, 0.275, 0},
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
