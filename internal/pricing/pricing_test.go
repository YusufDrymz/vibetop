package pricing

import (
	"math"
	"testing"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestCost(t *testing.T) {
	m := agent.Usage{Input: 1_000_000, Output: 1_000_000, CacheRead: 1_000_000, CacheWrite: 1_000_000}
	tests := []struct {
		model string
		want  float64
		ok    bool
	}{
		{"claude-sonnet-5-5", 2 + 10 + 0.10 + 4, true},
		{"claude-opus-5-5", 4 + 20 + 0.20 + 8, true},
		{"claude-opus-5", 5 + 25 + 0.50 + 10, true},
		{"claude-sonnet-4-20250514", 3 + 15 + 0.30 + 6, true},
		{"claude-opus-4-1-20250805", 15 + 75 + 1.5 + 30, true},
		{"claude-opus-4-5-20251101", 5 + 25 + 0.5 + 10, true},
		{"claude-haiku-4-5", 1 + 5 + 0.1 + 2, true},
		{"gemini-3.1-pro-preview", 2 + 12 + 0.20, true},
		{"gpt-6.2-sol", 2 + 10 + 0.10 + 2.50, true},
		{"gpt-5-mini", 0.25 + 2 + 0.025, true},
		{"gpt-5-codex", 1.25 + 10 + 0.125, true},
		{"openai/gpt-5", 1.25 + 10 + 0.125, true},
		{"unknown-model", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := Cost(tt.model, m)
		if ok != tt.ok || math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("Cost(%q) = %v,%v want %v,%v", tt.model, got, ok, tt.want, tt.ok)
		}
	}
}
