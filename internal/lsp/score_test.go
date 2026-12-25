package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestScore(t *testing.T) {
	if os.Getenv("MUSICA_VEROVIO") == "" {
		found, _ := filepath.Glob("../../engine/build/release/verovio*")
		for _, f := range found {
			if info, err := os.Stat(f); err == nil && !info.IsDir() {
				t.Setenv("MUSICA_VEROVIO", f)
			}
		}
		if os.Getenv("MUSICA_VEROVIO") == "" {
			t.Skip("verovio is not built")
		}
	}
	folder, e, song, _ := folderWithPiece(t)
	doc := object{"textDocument": object{"uri": song}}
	var got struct {
		Pages   []string
		Version int
	}
	e.ask("musica/score", doc, &got)
	i := strings.Index(pieceText, "kick quarter")
	if len(got.Pages) == 0 || got.Version != 1 {
		t.Fatalf("%d pages of version %d", len(got.Pages), got.Version)
	}
	want := fmt.Sprintf(`id="m%d-\d+-3-\d+" class="note"`, i) // it is in measure 3
	if !regexp.MustCompile(want).MatchString(strings.Join(got.Pages, "")) {
		t.Errorf("no %s in the pages", want)
	}
	var page struct {
		Page  string
		Pages []string
	}
	e.ask("musica/score", object{"textDocument": object{"uri": song}, "print": true}, &page)
	if !strings.HasPrefix(page.Page, "<!DOCTYPE html>") || regexp.MustCompile(`id="m\d+-`).MatchString(page.Page) {
		t.Error("the page to print is not right")
	}
	if len(page.Pages) == 0 || !strings.Contains(page.Pages[0], `<svg width="210mm"`) || !strings.Contains(page.Pages[0], `fill="white"`) {
		t.Error("the pictures of the pages are not right")
	}
	lines := func(pages []string) int { return strings.Count(strings.Join(pages, ""), `class="system"`) }
	if a, b := lines(got.Pages), lines(page.Pages); a == 0 || a != b {
		t.Errorf("%d lines of music in the panel, but %d on paper", a, b)
	}
	// One player alone, with how the music is played.
	type answer struct {
		Player  string
		Players []playerName
		Parts   []struct {
			Picture string
			Steps   []struct{ Touches []struct{ From, String int } }
		}
	}
	var alone answer
	guitar := e.open(filepath.Join(folder, "guitar.muse"), "composition G {\n    instrument Guitar\n    measure 1 { E2 half G3 half }\n}\n")
	e.ask("musica/score", object{"textDocument": object{"uri": guitar}}, &alone)
	if len(alone.Players) != 1 || alone.Player != alone.Players[0].ID || len(alone.Parts) != 1 || alone.Parts[0].Picture != "strings" {
		t.Fatalf("%+v", alone)
	}
	if s := alone.Parts[0].Steps; len(s) != 2 || s[0].Touches[0].String != 6 || s[1].Touches[0].String != 3 {
		t.Errorf("%+v", s)
	}
	alone = answer{}
	e.ask("musica/score", object{"textDocument": object{"uri": guitar}, "player": ""}, &alone)
	if alone.Player != "" || len(alone.Parts) > 0 {
		t.Errorf("everyone: %+v", alone)
	}
	alone = answer{}
	e.ask("musica/score", object{"textDocument": object{"uri": song}, "player": "nobody"}, &alone)
	if alone.Player != "" || len(alone.Players) < 2 {
		t.Errorf("someone who is not there: %+v", alone)
	}

	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": "composition"}}})
	if p := e.try("musica/score", doc, nil); p == nil || !strings.Contains(p.Message, "mistakes") {
		t.Error(p)
	}
}
