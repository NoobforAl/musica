package playability

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Recordings of real guitarists, with one note on each line: start, end and key. A # starts
// the next recording. What they played can be played, so every problem is a false alarm.
func TestRealGuitarists(t *testing.T) {
	name := os.Getenv("MUSICA_GUITAR")
	if name == "" {
		t.Skip("MUSICA_GUITAR is not set")
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	type sound struct {
		from, to float64
		key      int
	}
	var all [][]sound
	for in := bufio.NewScanner(f); in.Scan(); {
		if strings.HasPrefix(in.Text(), "#") {
			all = append(all, nil)
			continue
		}
		var s sound
		if _, err := fmt.Sscan(in.Text(), &s.from, &s.to, &s.key); err != nil {
			t.Fatal(err)
		}
		all[len(all)-1] = append(all[len(all)-1], s)
	}
	neck := Neck{Open: []int{40, 45, 50, 55, 59, 64}, Frets: 21}
	for _, level := range []string{"beginner", "intermediate", "advanced", "professional"} {
		moments := 0
		kinds := map[Kind]int{}
		for _, notes := range all {
			var list []Moment
			for i := 0; i < len(notes); {
				m := Moment{Time: notes[i].from}
				for _, h := range notes[:i] {
					if h.to > m.Time+0.03 {
						m.Notes = append(m.Notes, Note{Key: h.key, Line: -1, Held: true})
					}
				}
				for ; i < len(notes) && notes[i].from == m.Time; i++ {
					m.Notes = append(m.Notes, Note{Key: notes[i].key, Line: -1})
				}
				list = append(list, m)
			}
			moments += len(list)
			for _, p := range Strings(neck, list, Profiles[level]) {
				kinds[p.Kind]++
			}
		}
		t.Logf("%-12s %d moments: %d stretches, %d with too many fingers, %d moves, %d too fast", level, moments, kinds[Stretch], kinds[Fingers], kinds[Move], kinds[Fast])
	}
}
