package midi_test

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/gomidi/midi/v2/smf"

	"musicalang/internal/diag"
	"musicalang/internal/export/midi"
	"musicalang/internal/perform"
	"musicalang/internal/plan"
	"musicalang/internal/samples"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

const root = "../../../"

var update = flag.Bool("update", false, "write the golden files again")

func perform1(t *testing.T, name, text string) *plan.Plan {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), samples.Load(root), diags)
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted())
	}
	p, err := perform.Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// list reads a MIDI file back and writes it as text.
func list(t *testing.T, data []byte) string {
	t.Helper()
	s, err := smf.ReadFrom(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i, tr := range s.Tracks {
		fmt.Fprintf(&b, "track %d\n", i)
		at := 0
		for _, e := range tr {
			at += int(e.Delta)
			fmt.Fprintf(&b, "%d %s\n", at, e.Message)
		}
	}
	return b.String()
}

// golden is the name of a stored result. A project is called after its folder.
func golden(name string) string {
	name = strings.TrimSuffix(name, "/song.muse")
	return root + "testdata/golden/" + strings.TrimSuffix(filepath.Base(name), ".muse")
}

func TestGolden(t *testing.T) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	files = append(files, root+"examples/revolutionary/song.muse")
	if len(files) < 11 {
		t.Fatal("examples not found")
	}
	for _, f := range files {
		name := strings.TrimPrefix(filepath.ToSlash(f), root)
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if _, err := midi.Write(&out, perform1(t, name, string(text))); err != nil {
			t.Fatal(name, err)
		}
		stored := golden(name) + ".midi.txt"
		got := list(t, out.Bytes())
		if *update {
			if err := os.WriteFile(stored, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(stored)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s changed. If that is right, run: go test ./internal/export/midi -update", name)
		}
	}
}

// One key can only sound once in a channel, and nothing may be left sounding.
func TestSameKeyInBothHands(t *testing.T) {
	p := perform1(t, "a.muse", "use Piano as pf\ncomposition A {\nmeasure 1 {\npf.C4 half C4 half\nalso pf.C4 quarter C4 half. tenuto\n}\n}")
	var out bytes.Buffer
	if _, err := midi.Write(&out, p); err != nil {
		t.Fatal(err)
	}
	on, notes := 0, 0
	for l := range strings.SplitSeq(list(t, out.Bytes()), "\n") {
		if strings.Contains(l, "NoteOn") {
			on++
			notes++
		} else if strings.Contains(l, "NoteOff") {
			on--
		}
		if on < 0 || on > 1 {
			t.Fatal("overlapping keys at", l)
		}
	}
	if on != 0 || notes != 3 {
		t.Errorf("%d notes, %d left sounding", notes, on)
	}
}

// The pedal is controller 64, and the keys go up as written. Where it goes up and down at once,
// the old notes end between the two.
func TestPedal(t *testing.T) {
	p := perform1(t, "a.muse", "use Piano as pf\ncomposition A {\nmeasure 1 {\npf. pedal C4 half tenuto pedal D4 quarter pedal up rest quarter\n}\n}")
	var out bytes.Buffer
	if _, err := midi.Write(&out, p); err != nil {
		t.Fatal(err)
	}
	var got []string
	for l := range strings.SplitSeq(list(t, out.Bytes()), "\n") {
		if strings.Contains(l, "Note") || strings.Contains(l, "controller: 64") {
			at, _, _ := strings.Cut(l, " ")
			what := "on"
			switch {
			case strings.Contains(l, "value: 127"):
				what = "down"
			case strings.Contains(l, "value: 0"):
				what = "up"
			case strings.Contains(l, "NoteOff"):
				what = "off"
			}
			got = append(got, at+" "+what)
		}
	}
	half, off := 2*960, 3*960-48
	want := fmt.Sprintf("0 down, 0 on, %d up, %d off, %d down, %d on, %d off, %d up", half, half, half, half, off, 3*960)
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("got  %s\nwant %s\n%s", s, want, list(t, out.Bytes()))
	}
}

func TestManyPlayers(t *testing.T) {
	var use, notes strings.Builder
	for i, name := range strings.Fields("Violin Viola Cello Contrabass Harp Flute Oboe Clarinet Bassoon Horn Trumpet Trombone Tuba Timpani Guitar Piano Organ DrumKit") {
		fmt.Fprintf(&use, "use %s as pl%d\n", name, i)
		note := "C4"
		if name == "DrumKit" {
			note = "kick"
		}
		fmt.Fprintf(&notes, "pl%d.%s whole\n", i, note)
	}
	p := perform1(t, "a.muse", use.String()+"composition A {\nmeasure 1 {\n"+notes.String()+"}\n}")
	var out bytes.Buffer
	shared, err := midi.Write(&out, p)
	if err != nil || shared != 2 {
		t.Errorf("%d shared, %v", shared, err)
	}
	if text := list(t, out.Bytes()); !strings.Contains(text, "NoteOn channel: 9 key: 36") {
		t.Error("the drums are not on channel 10")
	}
}
