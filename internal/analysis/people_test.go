package analysis

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

var (
	bwv     = regexp.MustCompile(`(?m)^BWV:\s*(\S+)`)
	numeral = regexp.MustCompile(`^([b#]*)(VII|VI|V|IV|III|II|I|vii|vi|v|iv|iii|ii|i)(/?o|\+)?`)
	keyForm = regexp.MustCompile(`^([A-Ga-g])([b#]*):$`)
)

// degree is the root of a Roman numeral in semitones above the tonic, or -1.
func degree(s string, minor bool) int {
	s, of, applied := strings.Cut(regexp.MustCompile(`\d(/\d)*`).ReplaceAllString(s, ""), "/")
	if applied && strings.HasPrefix(of, "o") { // vii/o7 is a chord, not an applied one
		s += "/o"
		_, of, applied = strings.Cut(of, "/")
	}
	if applied {
		if base := degree(of, minor); base >= 0 {
			if up := degree(s, false); up >= 0 {
				return (base + up) % 12
			}
		}
		return -1
	}
	m := numeral.FindStringSubmatch(s)
	if m == nil {
		return -1
	}
	at := slices.Index([]string{"I", "II", "III", "IV", "V", "VI", "VII"}, strings.ToUpper(m[2]))
	up := [7]int{0, 2, 4, 5, 7, 9, 11}[at]
	if minor {
		up = [7]int{0, 2, 3, 5, 7, 8, 10}[at]
		if at == 6 && strings.Contains(m[3], "o") {
			up = 11
		}
	}
	return (up + strings.Count(m[1], "#") - strings.Count(m[1], "b") + 12) % 12
}

// Musicians wrote down the chords and keys of these chorales. MUSICA_ANALYSES is a folder with
// their files in the form RomanText; MUSICA_SCORES has the notes.
func TestLikePeople(t *testing.T) {
	folder := os.Getenv("MUSICA_ANALYSES")
	if folder == "" {
		t.Skip("set MUSICA_ANALYSES and MUSICA_SCORES")
	}
	files, _ := filepath.Glob(filepath.Join(folder, "bach*.rntxt"))
	all := scores(t)
	pieces, home, unwritten, chords, right, shown := 0, 0, 0, 0, 0, 0
	inKey, other := 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m := bwv.FindStringSubmatch(string(b))
		if m == nil || all["bach-bwv"+m[1]+".mxl"] == nil {
			continue
		}
		p := all["bach-bwv"+m[1]+".mxl"]
		s, _ := read(context.Background(), p)
		a := &analyzer{score: s, style: styles["baroque"], outside: map[foreign]int{}}
		if err := a.findChords(context.Background()); err != nil {
			t.Fatal(err)
		}
		a.findKeys()
		pieces++
		had, good := chords, right
		var key, first theory.Key
		type chordAt struct {
			at   timing.Rat
			root int
			key  theory.Key
			text string
		}
		var said []chordAt
		meter := a.bars[len(a.bars)/2].Meter
		for line := range strings.Lines(string(b)) {
			words := strings.Fields(line)
			if len(words) == 0 || words[0][0] != 'm' {
				continue
			}
			n, err := strconv.Atoi(words[0][1:])
			if err != nil {
				continue // another reading of the same measure
			}
			beat := timing.R(1, 1)
			for _, w := range words[1:] {
				if x, err := strconv.ParseFloat(strings.TrimPrefix(w, "b"), 64); err == nil && w[0] == 'b' {
					beat = timing.R(int64(x*4+0.5), 4)
					continue
				}
				if k := keyForm.FindStringSubmatch(w); k != nil {
					tonic, _, _ := theory.ParsePitch(strings.ToUpper(k[1]) + k[2])
					key = theory.NewKey(tonic, k[1] == strings.ToLower(k[1]))
					if first.Tonic == "" {
						first = key
					}
					continue
				}
				up := degree(w, key.Minor)
				if up < 0 {
					continue
				}
				at := timing.R(int64(n), 1).Mul(meter.Length()).Add(beat.Sub(timing.R(1, 1)).Mul(timing.R(1, meter.Unit)))
				said = append(said, chordAt{at, (key.Lowest() + up) % 12, key, fmt.Sprintf("%s measure %d beat %s: people %s", m[1], n, beat, w)})

			}
		}
		// Some files are another version, with repeats written out or in another key. The length and
		// the last bass note tell.
		last := said[len(said)-1]
		end := last.at.Sub(said[0].at)
		if d := p.End().Sub(end); d.Sign() <= 0 || timing.R(2, 1).Less(d) || a.chords[len(a.chords)-1].bass != last.root {
			t.Logf("%s is another version", m[1])
			other++
			continue
		}
		// Both begin with the same chord, also when there is a pickup.
		find := func(x chordAt) int {
			i, on := slices.BinarySearchFunc(a.times, x.at.Sub(said[0].at), timing.Rat.Cmp)
			if !on {
				i--
			}
			return i
		}
		for _, x := range said {
			i := find(x)
			if i < 0 || i >= len(a.slices) {
				continue
			}
			chords++
			c, k := a.chords[a.chordAt[i]], a.keyOf[a.slices[i].bar]
			if k.Lowest() == x.key.Lowest() && k.Minor == x.key.Minor {
				inKey++
			}
			if c.shape != nil && c.root == x.root {
				right++
			} else if shown < 60 {
				shown++
				t.Logf("%s in %s, Musica %s in %s", x.text, x.key, c.name, k)
			}
		}
		t.Logf("%s: %d of %d roots; first key %s, Musica %s, without the written one %s", m[1], right-good, chords-had, first, a.home, a.fits[0].Key)
		if a.home.Lowest() == first.Lowest() && a.home.Minor == first.Minor {
			home++
		}
		if a.fits[0].Lowest() == first.Lowest() && a.fits[0].Minor == first.Minor {
			unwritten++
		}
	}
	t.Logf("%d pieces, %d left out: key %d, key without the written one %d; root of the chord %d of %d (%.0f%%); key at that place %d (%.0f%%)",
		pieces-other, other, home, unwritten, right, chords, 100*float64(right)/float64(chords), inKey, 100*float64(inKey)/float64(chords))
}
