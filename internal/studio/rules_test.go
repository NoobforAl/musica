package studio

import (
	"slices"
	"testing"

	"musicalang/internal/analysis"
	"musicalang/internal/lint"
	"musicalang/internal/listening"
	"musicalang/internal/sema"
)

// Every rule can be accepted with allow, and nothing else.
func TestAllowKnowsEveryRule(t *testing.T) {
	var want []string
	for _, r := range slices.Concat(lint.Rules, analysis.Rules, listening.Rules) {
		want = append(want, r.Code)
	}
	got := slices.Clone(sema.Rules)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("sema.Rules has\n%v, but the rules are\n%v", got, want)
	}
}
