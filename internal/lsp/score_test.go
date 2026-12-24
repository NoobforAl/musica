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
	if os.Getenv("MUSE_VEROVIO") == "" {
		found, _ := filepath.Glob("../../engine/build/release/verovio*")
		for _, f := range found {
			if info, err := os.Stat(f); err == nil && !info.IsDir() {
				t.Setenv("MUSE_VEROVIO", f)
			}
		}
		if os.Getenv("MUSE_VEROVIO") == "" {
			t.Skip("verovio is not built")
		}
	}
	_, e, song, _ := folderWithPiece(t)
	doc := object{"textDocument": object{"uri": song}}
	var got struct {
		Pages   []string
		Version int
	}
	e.ask("muse/score", doc, &got)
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
	e.ask("muse/score", object{"textDocument": object{"uri": song}, "print": true}, &page)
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
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": "composition"}}})
	if p := e.try("muse/score", doc, nil); p == nil || !strings.Contains(p.Message, "mistakes") {
		t.Error(p)
	}
}
