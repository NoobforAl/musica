package sema

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"musicalang/internal/ir"
	"musicalang/internal/timing"
)

// Passages that are hard to write down, with notes worked out by hand.
func TestHardPassages(t *testing.T) {
	for _, c := range []struct{ name, body, player, want string }{
		{"5 against 3", "meter 3/4\nmeasure 1 {\npf.{ C5 D5 E5 F5 G5 } half.\nalso pf.C3 D3 E3\n}", "pf",
			"0:3/20:C5 3/20:3/20:D5 3/10:3/20:E5 9/20:3/20:F5 3/5:3/20:G5 0:1/4:C3 1/4:1/4:D3 1/2:1/4:E3"},
		{"a changing meter", "meter 5/16\nmeasure 1 { vi.C5 eighth D5 eighth. }\nat measure 2 meter 7/8\nmeasure 2 { vi.E5 half F5 quarter. }", "vi",
			"0:1/8:C5 1/8:3/16:D5 5/16:1/2:E5 13/16:3/8:F5"},
		{"a tie over the bar", "measure 1 { vi.C5 half D5 half tie }\nmeasure 2 { vi.D5 whole }", "vi",
			"0:1/2:C5 1/2:1/2:D5 1:1:D5"},
		{"a triplet over the bar", "part vi { C5 half. { D5 E5 F5 } half G5 half. }", "vi",
			"0:3/4:C5 3/4:1/6:D5 11/12:1/6:E5 13/12:1/6:F5 5/4:3/4:G5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := notes(piece(t, c.body), c.player, nil); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// randomNotes writes a line of music that is whole sixteenths long, and its length.
func randomNotes(r *rand.Rand) (string, timing.Rat) {
	var out []string
	var total timing.Rat
	pitch := func() string { return string("CDEFGAB"[r.IntN(7)]) + []string{"", "#", "b"}[r.IntN(3)] + "4" }
	group := func(n int) string {
		all := make([]string, n)
		for i := range all {
			all[i] = pitch()
		}
		return "{ " + strings.Join(all, " ") + " }"
	}
	for range 2 + r.IntN(6) {
		n := []int64{1, 2, 4, 8}[r.IntN(4)]
		length := map[int64]string{1: "sixteenth", 2: "eighth", 4: "quarter", 8: "half"}[n]
		switch r.IntN(6) {
		case 0:
			out = append(out, "rest "+length)
		case 1:
			out = append(out, group(3+r.IntN(5))+" "+length)
		case 2:
			out = append(out, "{ "+pitch()+" "+group(3+r.IntN(3))+" "+pitch()+" } "+length)
		case 3:
			out = append(out, "chord C4 E4 "+length)
		default:
			out = append(out, pitch()+" "+length)
		}
		total = total.Add(timing.R(n, 16))
	}
	return strings.Join(out, "  "), total
}

// changed plays a random pattern with changes. The meter is so short that every length fits.
func changed(t *testing.T, pattern, changes string) *ir.Piece {
	t.Helper()
	m, l := compile("test.muse", "pattern Motif { "+pattern+" }\ncomposition T {\ninstrument Piano\nmeter 1/16\npart Piano { Motif "+changes+" }\n}\n")
	if l.Errors() > 0 {
		t.Fatalf("%s\n%s", pattern, show(l))
	}
	return m.Pieces[0]
}

// keys writes what sounds, without the names of the notes.
func keys(p *ir.Piece) string {
	var out strings.Builder
	p.Events("Piano", timing.Rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			fmt.Fprint(&out, e.At, ":", e.Length)
			for _, x := range e.Note.Pitches {
				fmt.Fprint(&out, ":", x.MIDI())
			}
			out.WriteByte(' ')
		}
		return true
	})
	return out.String()
}

// What must be true of every pattern, whatever stands in it.
func TestChangesOfAnyPattern(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 60 {
		text, total := randomNotes(r)
		plain := changed(t, text, "")
		if plain.End() != total {
			t.Fatalf("%s\nlasts %v, want %v", text, plain.End(), total)
		}
		if a, b := notes(plain, "Piano", nil), notes(changed(t, text, "reversed reversed"), "Piano", nil); a != b {
			t.Errorf("reversed twice\ngot  %s\nwant %s", b, a)
		}
		if a, b := keys(plain), keys(changed(t, text, "mirrored E4 mirrored E4")); a != b {
			t.Errorf("mirrored twice\ngot  %s\nwant %s", b, a)
		}
		if got := changed(t, text, "stretched 3").End(); got != total.Times(3) {
			t.Errorf("%s\nstretched 3 lasts %v, want %v", text, got, total.Times(3))
		}
	}
}
