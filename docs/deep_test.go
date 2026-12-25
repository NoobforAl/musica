package docs

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/analysis"
	"musicalang/internal/listening"
)

// The page about the deep check names every finding, measurement and style, with its numbers.
func TestDeepCheck(t *testing.T) {
	b, err := os.ReadFile("deep-check.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, r := range slices.Concat(analysis.Rules, listening.Rules) {
		if !strings.Contains(text, fmt.Sprintf("| %s | %s |", r.Code, r.Title)) {
			t.Error(r.Code, "is missing, or has another title")
		}
	}
	for _, name := range analysis.Styles() {
		if !strings.Contains(text, "| `"+name+"` |") {
			t.Error("the style", name, "is missing")
		}
	}
	for _, name := range analysis.Measurements() {
		low, high, weight := analysis.Usual(name)
		if !strings.Contains(text, fmt.Sprintf("| %v to %v | %v", low, high, weight)) || !strings.Contains(text, "| `"+name+"` |") {
			t.Errorf("%s: usual %v to %v, weight %v", name, low, high, weight)
		}
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "| `"+name+"`") && !strings.Contains(line, fmt.Sprintf("| %v to %v | %v", low, high, weight)) {
				t.Errorf("%s has other numbers: %s", name, line)
			}
		}
	}
}
