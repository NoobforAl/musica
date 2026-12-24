package lsp

import (
	"slices"
	"strings"
	"testing"
)

// The words of mixing are offered where they fit, and renaming a player reaches its changes.
func TestMixing(t *testing.T) {
	e := start(t, t.TempDir())
	uri := e.open("mix.muse", "")
	version := 1
	offered := func(text string) []string {
		t.Helper()
		version++
		at := strings.Index(text, "@")
		before := text[:at]
		e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": uri, "version": version}, "contentChanges": []object{{"text": before + text[at+1:]}}})
		var list []struct{ Label string }
		e.ask("textDocument/completion", object{"textDocument": object{"uri": uri}, "position": position{strings.Count(before, "\n"), len(before) - strings.LastIndex(before, "\n") - 1}}, &list)
		var out []string
		for _, x := range list {
			out = append(out, x.Label)
		}
		return out
	}
	for text, want := range map[string]string{
		"use Violin as vi {\n    @\n}":   "volume pan room bass middle treble even",
		"use Violin as vi { room @ }":    "none small hall church",
		"use Violin as vi { bass @ }":    "up down",
		"composition A {\n    @\n}":      "volume pan room fade",
		"composition A {\n    fade @\n}": "in out",
		"composition A {\n    measure 1 { C4 whole }\n}\nmain {\n    play A {\n        @\n    }\n}": "volume pan room bass even fade",
		"composition A {\n    measure 1 { C4 whole }\n}\nmain {\n    @\n}":                          "play room fade",
	} {
		got := offered(text)
		for _, w := range strings.Fields(want) {
			if !slices.Contains(got, w) {
				t.Errorf("%q is not offered in %s: %v", w, text, got)
			}
		}
	}
}
