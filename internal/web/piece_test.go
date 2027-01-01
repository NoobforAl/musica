package web

import (
	"bytes"
	"strings"
	"testing"
)

const song = `// 𝄞 é
composition "One" {
    instrument Violin
    measure 1 { cresc C4 half  G4 half }
    measure 2 { f C5 whole }
}
composition "Two" {
    instrument DrumKit
    measure 1 { rest whole }
}
`

func TestPiece(t *testing.T) {
	w := Wish{Files: map[string]string{"song.muse": song}, Name: "song.muse"}
	p := New(w)
	if p.Mistakes || p.Problem != "" {
		t.Fatalf("%+v", p)
	}
	if p.Chosen != "One" || len(p.Pieces) != 2 || len(p.Sheets) != 1 || len(p.Notes) != 3 || len(p.Tracks) != 1 {
		t.Errorf("%+v", p)
	}
	if p.Notes[0].Loud >= p.Notes[1].Loud || p.Notes[1].Loud >= p.Notes[2].Loud {
		t.Errorf("cresc is not heard: %+v", p.Notes)
	}
	// Places count as in a browser, where é is one unit and the clef is two.
	in := strings.Index(song, "C4")
	in -= len("𝄞 é") - 4
	found := p.Sounding("")
	if len(found) != 3 || found[0].From != in {
		t.Errorf("C4 is at %d: %+v", in, found)
	}
	colours := map[int]string{}
	for _, x := range Words(song) {
		colours[x.From] = x.Class
	}
	if colours[in] != "note" || colours[0] != "comment" {
		t.Error(colours)
	}
	w.Piece = "Two"
	if p := New(w); p.Chosen != "Two" {
		t.Errorf("%+v", p)
	}
}

func TestFilesTogether(t *testing.T) {
	w := Wish{Name: "song.muse", Files: map[string]string{
		"song.muse":    "use \"motifs\" as m\ncomposition Song {\n    instrument Piano\n    measure 1 { m.Walk }\n}\n",
		"motifs.muse":  "pattern Walk { C4 half  E4 half }\n",
		"missing.muse": "use \"nowhere\" as m\n",
	}}
	if p := New(w); p.Mistakes || len(p.Notes) != 2 {
		t.Errorf("%+v", p)
	}
	w.Files["ideas/motifs.muse"] = w.Files["motifs.muse"]
	w.Files["folder.muse"] = "use \"ideas\"\ncomposition Song {\n    instrument Piano\n    measure 1 { motifs.Walk }\n}\n"
	w.Name = "folder.muse"
	if p := New(w); p.Mistakes || len(p.Notes) != 2 {
		t.Errorf("%+v", p)
	}
	w.Name = "missing.muse"
	if p := New(w); !p.Mistakes {
		t.Errorf("%+v", p)
	}
}

func TestExport(t *testing.T) {
	w := Wish{Files: map[string]string{"song.muse": song}, Name: "song.muse"}
	for kind, begin := range map[string]string{"midi": "MThd", "musicxml": "<?xml"} {
		if b, err := Export(w, kind); err != nil || !bytes.HasPrefix(b, []byte(begin)) {
			t.Errorf("%s: %v %.20q", kind, err, b)
		}
	}
	w.Files["song.muse"] = "composition"
	if _, err := Export(w, "midi"); err == nil {
		t.Error("a file with mistakes was written")
	}
}
