package importer

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"testing"

	"musicalang/internal/export/musicxml"
	"musicalang/internal/ir"
	"musicalang/internal/perform"
)

// strengths lists how hard each note is struck, by time and then by key.
func strengths(t testing.TB, p *ir.Piece) (out []string) {
	t.Helper()
	x, err := perform.Piece(p)
	if err != nil {
		t.Fatal(err)
	}
	notes := slices.Clone(x.Notes)
	sort.SliceStable(notes, func(i, j int) bool {
		if c := notes[i].At.Cmp(notes[j].At); c != 0 {
			return c < 0
		}
		return notes[i].Key < notes[j].Key
	})
	for _, n := range notes {
		out = append(out, fmt.Sprint(n.Key, ":", n.Velocity))
	}
	return out
}

const pianoPiece = "use Piano as pf\ncomposition T {\n%s\n}\n"

func TestLoudnessComesBack(t *testing.T) {
	for _, body := range []string{
		"measure 1 {\npf. f C5 half D5 half\nalso pf. p C3 whole\n}\nmeasure 2 {\npf. C5 whole\nalso pf. C3 whole\n}\nmeasure 3 {\npf. ff C5 whole\nalso pf. C3 whole\n}",
		"measure 1 {\npf. p cresc C5 D5 E5 F5 each quarter\nalso pf. ff dim C3 D3 E3 F3 each quarter\n}\nmeasure 2 {\npf. f C5 whole\nalso pf. p C3 whole\n}",
		"measure 1 {\npf. p C5 D5 E5 F5 each quarter\nalso pf. p cresc C3 D3 E3 F3 each quarter\n}\nmeasure 2 {\npf. C5 D5 each half\nalso pf. C3 D3 each half\n}\nmeasure 3 {\npf. C5 whole\nalso pf. ff p C3 whole\n}",
		"measure 1 {\npf. rest half  f C5 half\nalso pf. p C3 half D3 half\n}\nmeasure 2 {\npf. C5 whole\nalso pf. C3 whole\n}",
		"section A { measure 1 {\npf. C5 whole\nalso pf. p C3 whole\n} }\nsection B { measure 2 {\npf. C5 whole\nalso pf. C3 whole\n} }",
		"measure 1 {\npf. f C4 whole\nalso pf. p C6 whole\n}\nmeasure 2 {\npf. C4 whole\nalso pf. C6 whole\n}", // the lower line is the top one
	} {
		p := compile(t, "test.muse", fmt.Sprintf(pianoPiece, body)).Pieces[0]
		q, text := journey(t, p)
		if a, b := strengths(t, p), strengths(t, q); !slices.Equal(a, b) {
			t.Errorf("%s\nbefore %v\nafter  %v\n%s", body, a, b, text)
		}
	}
}

// Words at any place. If the lines keep their places, every strength comes back. If they come and
// go, a cresc can go on in another place, but the words must still count for the same notes.
func TestRandomLoudnessComesBack(t *testing.T) {
	t.Run("the same lines", func(t *testing.T) { randomLoudness(t, false) })
	t.Run("lines that come and go", func(t *testing.T) { randomLoudness(t, true) })
}

func randomLoudness(t *testing.T, comeAndGo bool) {
	t.Parallel()
	bad := 0
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		var b strings.Builder
		lines := 1 + r.IntN(3)
		for m := range 5 {
			fmt.Fprintf(&b, "measure %d {\n", m+1)
			if comeAndGo {
				lines = 1 + r.IntN(3)
			}
			for k := range lines {
				if k > 0 {
					b.WriteString("also ")
				}
				b.WriteString("pf.")
				for j := range 4 {
					if k > 0 && j > 0 && r.IntN(5) == 0 { // without a word, which the next one could replace unheard
						b.WriteString(" rest quarter")
						continue
					}
					kind := r.IntN(8)
					if !comeAndGo && j%2 == min(k, 1) {
						kind = 7 // at the same place, two words can mean what no page shows
					}
					switch kind {
					case 0:
						b.WriteString(" " + []string{"ppp", "p", "mf", "f", "ff"}[r.IntN(5)])
					case 1:
						if comeAndGo {
							break
						}
						b.WriteString([]string{" cresc", " dim"}[r.IntN(2)])
					}
					fmt.Fprintf(&b, " %c%d quarter", "CDEFGAB"[r.IntN(7)], 6-2*k)
				}
				b.WriteString("\n")
			}
			b.WriteString("}\n")
		}
		p := compile(t, "test.muse", fmt.Sprintf(pianoPiece, b.String())).Pieces[0]
		q, text := journey(t, p)
		if a, c := strengths(t, p), strengths(t, q); !slices.Equal(a, c) {
			bad++
			t.Logf("seed %d\n%s\nbefore %v\nafter  %v\n%s", seed, b.String(), a, c, text)
		}
	}
	// A page cannot show two cresc in a row, or cresc and then dim without a word between them, as
	// exactly as Musica plays them.
	if bad > 3 || comeAndGo && bad > 0 {
		t.Errorf("%d pieces changed", bad)
	}
}

// Other programs write the words of a piano in different ways.
func TestLoudnessOfOtherPrograms(t *testing.T) {
	note := func(step, octave, voice, staff string) string {
		return `<note><pitch><step>` + step + `</step><octave>` + octave + `</octave></pitch><duration>4</duration><voice>` + voice + `</voice><type>whole</type><staff>` + staff + `</staff></note>`
	}
	word := func(name, where string) string {
		return `<direction><direction-type><dynamics><` + name + `/></dynamics></direction-type>` + where + `</direction>`
	}
	for _, c := range []struct{ name, right, left, want string }{
		{"one word for both hands", word("f", "<staff>1</staff>"), "", "48:92 72:92"},
		{"with the first voice", word("f", "<voice>1</voice><staff>1</staff>"), "", "48:92 72:92"},
		{"without a place", word("f", ""), "", "48:92 72:92"},
		{"a word for the lower staff", word("f", "<staff>1</staff>"), word("p", "<staff>2</staff>"), "48:48 72:92"},
		{"with its voice", word("f", "<voice>1</voice><staff>1</staff>"), word("p", "<voice>5</voice><staff>2</staff>"), "48:48 72:92"},
		{"only the lower staff", "", word("p", "<staff>2</staff>"), "48:48 72:76"},
	} {
		x := `<measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time><staves>2</staves></attributes>` +
			c.right + note("C", "5", "1", "1") + `<backup><duration>4</duration></backup>` + c.left + note("C", "3", "5", "2") + `</measure>`
		r, err := MusicXML(bytes.Replace(score(x), []byte("Violin"), []byte("Piano"), 1))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(strengths(t, compile(t, c.name, r.Text).Pieces[0]), " "); got != c.want {
			t.Errorf("%s: %s, want %s\n%s", c.name, got, c.want, r.Text)
		}
	}
}

// Loudness of a line must not touch the numbers of the measures.
func TestNumbersWithLoudness(t *testing.T) {
	p := compile(t, "test.muse", fmt.Sprintf(pianoPiece, "pickup quarter\nmeasure 0 { pf. C5 }\nmeasure 1 {\npf. f C5 whole\nalso pf. p C3 whole\n}")).Pieces[0]
	var x bytes.Buffer
	if _, err := musicxml.Write(&x, p, musicxml.Options{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<measure number="0" implicit="yes">`, `<measure number="1">`} {
		if !strings.Contains(x.String(), want) {
			t.Errorf("no %s", want)
		}
	}
}
