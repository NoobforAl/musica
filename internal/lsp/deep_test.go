package lsp

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type deepAnswer struct {
	Version  int
	Style    string
	Files    []string
	Findings []diagnostic
	Pieces   []struct {
		Piece   string
		Ratings []ratingView
		Tension []struct {
			Measure int
			Total   float64
			Place   *location
			Note    *int
		}
	}
}

func TestDeep(t *testing.T) {
	folder, e, song, basic := folderWithPiece(t)
	var names struct {
		Styles []styleName
		Usual  string
	}
	e.ask("musica/styles", object{"textDocument": object{"uri": song}}, &names)
	if len(names.Styles) < 8 || names.Usual != "general" || names.Styles[0].About == "" {
		t.Errorf("%+v", names)
	}

	var got deepAnswer
	e.ask("musica/deep", object{"textDocument": object{"uri": song}}, &got)
	if got.Version != 1 || got.Style != "general" || len(got.Files) != 2 || !strings.Contains(strings.Join(got.Files, " "), basic) {
		t.Errorf("version %d, style %s, files %v", got.Version, got.Style, got.Files)
	}
	if len(got.Pieces) == 0 || len(got.Pieces[0].Ratings) != 6 || len(got.Pieces[0].Tension) != 3 {
		t.Fatalf("%+v", got.Pieces)
	}
	for _, r := range got.Pieces[0].Ratings {
		if r.Value == nil && r.About == "" {
			t.Errorf("%s has no rating, and no reason", r.Subject)
		}
	}
	// Measure 2 begins in a pattern of another file. Its place is where the pattern is used.
	measures := got.Pieces[0].Tension
	src := e.texts[song]
	if m := measures[0]; m.Note == nil || *m.Note != strings.Index(src, "D5 half") {
		t.Errorf("measure 1: %+v", m)
	}
	want := e.spotOf(song, "^te.Leap(A4)")["position"].(position)
	if m := measures[1]; m.Measure != 2 || m.Note != nil || m.Place == nil || m.Place.URI != song || m.Place.Range.Start.Line != want.Line {
		t.Errorf("measure 2: %+v", m)
	}

	// Findings are notes, with their places, and the style decides which ones there are.
	leaps := "composition L {\n    instrument Violin\n    measure 1 { C4 quarter A5 quarter C5 quarter B5 quarter }\n    measure 2 { C5 whole }\n}\n"
	jumps := e.open(filepath.Join(folder, "leaps.muse"), leaps)
	e.ask("musica/deep", object{"textDocument": object{"uri": jumps}, "style": "jazz"}, &got)
	if got.Style != "jazz" || len(got.Findings) == 0 {
		t.Fatalf("%s: %+v", got.Style, got.Findings)
	}
	for _, f := range got.Findings {
		if f.Severity != 3 || !strings.HasPrefix(f.Code, "M") || f.Range.Start.Line < 2 {
			t.Errorf("%+v", f)
		}
	}

	refused := func(params object, want string) {
		t.Helper()
		if p := e.try("musica/deep", params, nil); p == nil || !strings.Contains(p.Message, want) {
			t.Errorf("%+v, not %s", p, want)
		}
	}
	refused(object{"textDocument": object{"uri": jumps}, "style": "polka"}, "style")
	empty := e.open(filepath.Join(folder, "empty.muse"), "// nothing\n")
	refused(object{"textDocument": object{"uri": empty}}, "no composition")
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": "composition"}}})
	refused(object{"textDocument": object{"uri": song}}, "mistakes")
}

// Someone can stop a long check, and a newer one stops the one before.
func TestDeepStops(t *testing.T) {
	folder, e, _, _ := folderWithPiece(t)
	var b strings.Builder
	b.WriteString("composition Long {\n    instrument Piano\n")
	for i := range 6000 {
		fmt.Fprintf(&b, "    measure { %c4 eighth %c5 eighth %c4 quarter %c5 eighth %c4 eighth %c4 quarter }\n", "CDEFGAB"[i%7], "CDEFGAB"[i*3%7], "CDEFGAB"[i*5%7], "CDEFGAB"[i*i%7], "CDEFGAB"[i/7%7], "CDEFGAB"[i/49%7])
	}
	b.WriteString("}\n")
	long := e.open(filepath.Join(folder, "long.muse"), numbered(b.String()))
	e.ask("musica/music", object{"textDocument": object{"uri": long}}, nil)
	send := func() json.RawMessage {
		e.id++
		id := json.RawMessage(fmt.Sprint(e.id))
		e.c.write(&message{ID: id, Method: "musica/deep", Params: encode(object{"textDocument": object{"uri": long}})})
		return id
	}
	early := map[string]*message{} // both are stopped, so the answers come in any order
	answer := func(id json.RawMessage) *message {
		for early[string(id)] == nil {
			if m := e.next("an answer"); m.Method == "" {
				early[string(m.ID)] = m
			}
		}
		return early[string(id)]
	}
	first := send()
	second := send()
	e.c.notify("$/cancelRequest", object{"id": second})
	for _, id := range []json.RawMessage{first, second} {
		if m := answer(id); m.Error == nil || m.Error.Code != cancelled {
			t.Errorf("%s was not stopped: %+v", id, m.Error)
		}
	}
	var got deepAnswer
	e.ask("musica/deep", object{"textDocument": object{"uri": long}}, &got)
	if len(got.Pieces) != 1 || len(got.Pieces[0].Tension) != 6000 {
		t.Error("the check after a stopped one is not complete")
	}
}
