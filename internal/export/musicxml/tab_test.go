package musicxml

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	checker "github.com/go-muse/musicxml"

	"musicalang/internal/hands"
	"musicalang/internal/ir"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/theory"
)

// lowest plays each note on the string where its fret is lowest. It stands in for the package
// hands, so that better fingers there do not change these tests.
func lowest(x *hands.Part) {
	for i := range x.Steps {
		var used []int
		for k := range slices.Backward(x.Steps[i].Touches) {
			n := &x.Steps[i].Touches[k]
			n.String, n.Known = 0, false
			for o, open := range x.Open {
				p, _, _ := theory.ParsePitch(open)
				s, fret := len(x.Open)-o, n.Key-p.MIDI()
				if fret >= 0 && fret < 20 && !slices.Contains(used, s) && (!n.Known || fret < n.Fret) {
					n.String, n.Fret, n.Finger, n.Known = s, fret, min(4, fret), true
				}
			}
			used = append(used, n.String)
		}
	}
}

// show writes a piece with the hands that change makes, and checks the file.
func show(t *testing.T, p *ir.Piece, change func(*hands.Part)) (*xml.Node, []string) {
	t.Helper()
	s := &score{p: p, o: Options{Hands: true, Places: "a.muse"}}
	s.read = func(player string) (*hands.Part, error) {
		x, err := hands.Build(p, player, "a.muse")
		if err == nil {
			change(x)
		}
		return x, err
	}
	var b bytes.Buffer
	notes, err := s.write(&b)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := checker.Decode(bytes.NewReader(b.Bytes()))
	if err == nil {
		err = checker.Validate(doc)
	}
	if err != nil {
		t.Errorf("not valid MusicXML: %v", err)
	}
	root, err := xml.Read(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range root.Get("part").All("measure") {
		for _, n := range m.All("note") {
			id := n.Is("id")
			if !n.Has("rest") && (id == "" || seen[id]) {
				t.Errorf("the id %q is missing or used twice", id)
			}
			seen[id] = true
		}
	}
	return root, notes
}

// staffOf gives a part with the notes of one staff only.
func staffOf(part *xml.Node, staff string) *xml.Node {
	out := xml.El("part")
	for _, m := range part.All("measure") {
		x, first := xml.El("measure", attr("number", m.Is("number"))), true
		for _, k := range m.Kids {
			switch {
			case k.Name == "attributes" || k.Name == "note" && k.Say("staff") == staff:
				x.Add(k)
				first = false
			case k.Name == "backup" && !first && x.Kids[len(x.Kids)-1].Name == "note":
				x.Add(k)
			}
		}
		if last := x.Kids[len(x.Kids)-1]; last.Name == "backup" {
			x.Kids = x.Kids[:len(x.Kids)-1]
		}
		out.Add(x)
	}
	return out
}

func piece(t *testing.T, instrument, music string) *ir.Piece {
	return compile(t, "a.muse", "composition A {\ninstrument "+instrument+"\n"+music+"\n}").Pieces[0]
}

const busy = `measure 1 { mf E2 quarter D4 eighth E4 eighth rest quarter G4 quarter }
measure 2 { { E4 F4 G4 } quarter C4 quarter chord C3 E3 G3 C4 E4 half tie }
measure 3 { chord C3 E3 G3 C4 E4 half E5 half }
measure 4 { rest whole }
measure 5 { E4 quarter F4 quarter G4 half
	also E2 half A2 half }`

// Every note of the tablature sounds the pitch that is written above it.
func TestTablature(t *testing.T) {
	for _, c := range []struct{ instrument, music string }{
		{"Guitar", busy},
		{"BassGuitar", "measure 1 { E1 G1 A#1 D2 each quarter }"},
		{"Ukulele", "measure 1 { G4 C4 E4 A4 each quarter }\nmeasure 2 { chord G4 C4 E4 C5 whole }"},
		{"Banjo", "measure 1 { D3 G3 B3 D4 each quarter }\nmeasure 2 { G4 E4 G4 A4 each quarter }"},
	} {
		t.Run(c.instrument, func(t *testing.T) {
			p := piece(t, c.instrument, c.music)
			root, notes := show(t, p, lowest)
			part := root.Get("part")
			if len(notes) > 0 {
				t.Error(notes)
			}
			above, err := heard(staffOf(part, "1"))
			if err != nil {
				t.Error(err)
			}
			below, err := heard(staffOf(part, "2"))
			if err != nil {
				t.Error(err)
			}
			if !slices.Equal(above, below) || len(below) == 0 {
				t.Errorf("the staves differ:\n%v\n%v", above, below)
			}
			a := part.Get("measure/attributes")
			move := a.Int("transpose/chromatic", 0) + 12*a.Int("transpose/octave-change", 0)
			tuning := a.Get("staff-details").All("staff-tuning")
			if len(tuning) != len(p.Players[0].Plays().Open) || a.Int("staff-details/staff-lines", 0) != len(tuning) {
				t.Fatal("wrong lines")
			}
			if clef := a.All("clef")[1]; clef.Say("sign") != "TAB" || clef.Is("number") != "2" {
				t.Error("no clef")
			}
			sounds := func(n *xml.Node, name string) int {
				step := strings.Index("C D EF G A B", n.Say(name+"step"))
				return 12*(n.Int(name+"octave", 0)+1) + step + n.Int(name+"alter", 0)
			}
			for _, m := range part.All("measure") {
				for _, d := range m.All("direction") {
					if d.Say("staff") != "1" {
						t.Error("words at the tablature")
					}
				}
				for _, n := range m.All("note") {
					if n.Say("staff") != "2" || n.Has("rest") {
						continue
					}
					line := tuning[len(tuning)-n.Int("notations/technical/string", 0)]
					got := sounds(line, "tuning-") + n.Int("notations/technical/fret", -99)
					if len(tuning) == 5 && n.Say("notations/technical/string") == "5" && n.Int("notations/technical/fret", 0) > 0 {
						got -= 5 // the short string of a banjo begins at the fifth fret
					}
					if want := sounds(n, "pitch/") + move; got != want {
						t.Errorf("measure %s: the string sounds %d, not %d", m.Is("number"), got, want)
					}
				}
			}
		})
	}
}

// numbers lists the fingers in each measure, with > for a string.
func numbers(t *testing.T, p *ir.Piece, change func(*hands.Part)) string {
	t.Helper()
	root, _ := show(t, p, change)
	var out []string
	for _, m := range root.Get("part").All("measure") {
		row := []string{}
		for _, n := range m.All("note") {
			if n.Has("rest") {
				continue
			}
			x := "-"
			if f := n.Get("notations/technical/fingering"); f != nil {
				x = f.Is("placement")[:1] + f.Text
			}
			if s := n.Say("notations/technical/string"); s != "" {
				x += ">" + s
			}
			row = append(row, x)
		}
		out = append(out, strings.Join(row, " "))
	}
	return strings.Join(out, " / ")
}

func TestFingers(t *testing.T) {
	set := func(picture hands.Picture, list ...hands.Touch) func(*hands.Part) {
		return func(p *hands.Part) {
			p.Picture = picture
			i := 0
			for s := range p.Steps {
				for k := range p.Steps[s].Touches {
					x := &p.Steps[s].Touches[k]
					y := list[i]
					x.String, x.Fret, x.Finger, x.Press, x.Slide, x.Known = y.String, y.Fret, y.Finger, y.Press, y.Slide, true
					i++
				}
			}
			if i != len(list) {
				t.Errorf("%d notes, not %d", i, len(list))
			}
		}
	}
	finger := func(string, fret, finger int) hands.Touch {
		return hands.Touch{String: string, Fret: fret, Finger: finger}
	}
	press := func(p ...string) hands.Touch { return hands.Touch{Press: p} }
	for _, c := range []struct {
		name, instrument, music string
		change                  func(*hands.Part)
		want                    string
	}{
		{"open strings, a note that comes again, and a high position", "Violin", "measure 1 { G3 A3 A3 C5 }\nmeasure 2 { D5 E5 F5 C4 }",
			set(hands.Strings, finger(4, 0, 0), finger(4, 2, 1), finger(4, 2, 1), finger(3, 10, 1), finger(3, 12, 2), finger(3, 14, 3), finger(3, 15, 3), finger(4, 5, 3)),
			"a0 a1 - a1>3 / a2 a3 a3 a3"},
		{"ties", "Violin", "measure 1 { A4 whole tie }\nmeasure 2 { A4 whole }", set(hands.Strings, finger(3, 7, 4)), "a4>3 / -"},
		{"the thumb", "Cello", "measure 1 { A4 whole }", set(hands.Strings, finger(1, 12, 5)), "aT"},
		{"a chord on a piano", "Piano", "measure 1 { chord C4 E4 G4 whole }", set(hands.Keys, finger(0, 0, 1), finger(0, 0, 3), finger(0, 0, 5)), "a1 a3 a5"},
		{"both hands", "Piano", "measure 1 { E5 whole\nalso C3 whole }", set(hands.Keys, finger(0, 0, 5), finger(0, 0, 3)), "a3 b5"},
		{"valves", "Trumpet", "measure 1 { C4 D4 E4 F4 }", set(hands.Valves, press("1", "3"), press("1", "2"), press(), press("1")), "a13 a12 a0 a1"},
		{"a horn", "Horn", "measure 1 { C4 half D4 half }", set(hands.Valves, press("thumb"), press("1", "2", "thumb")), "aT aT12"},
		{"a slide", "Trombone", "measure 1 { C3 half D3 half }", set(hands.Slide, hands.Touch{Slide: 6}, hands.Touch{Slide: 4}), "a6 a4"},
		{"holes", "Flute", "measure 1 { C5 whole }", set(hands.Holes, press("thumb")), "-"},
	} {
		if got := numbers(t, piece(t, c.instrument, c.music), c.change); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// A note that nobody can play gets no number, and the tablature has a gap there.
func TestUnknown(t *testing.T) {
	root, notes := show(t, piece(t, "Guitar", "measure 1 { E4 half chord E4 G4 half }"), func(p *hands.Part) {
		lowest(p)
		p.Steps[0].Touches[0].Known = false
		p.Steps[1].Touches[0].Known = false
	})
	var out []string
	for _, n := range root.Get("part/measure").All("note") {
		if n.Say("staff") == "2" {
			out = append(out, fmt.Sprint(n.Is("print-object"), n.Say("pitch/step"), n.Has("chord"), n.Say("notations/technical/fret")))
		}
	}
	if got := strings.Join(out, " "); got != "nofalse Gfalse3" || len(notes) != 1 {
		t.Error(got, notes)
	}
}

// The real hands give a valid file for every example.
func TestExampleHands(t *testing.T) {
	for _, m := range examples(t) {
		for _, p := range m.Pieces {
			draw(t, p, Options{Hands: true})
		}
	}
}
