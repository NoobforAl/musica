package sounds

import (
	"slices"
	"strings"

	"muselang/internal/plan"
	"muselang/internal/timing"
)

// maxTracks is the most tracks that the engine takes.
const maxTracks = 256

// quick is the length below which a note is played short even without a mark. The held
// recordings need about this long to reach their full sound.
const quick = timing.PerSecond * 18 / 100

// Use gives the players of a plan the recorded sounds that are on this computer. A player who
// plays in several ways becomes several tracks. It returns the names of the instruments
// that could be downloaded.
func (c *Catalog) Use(p *plan.Plan, folder string) (missing []string) {
	notes := make([][]int, len(p.Tracks))
	for i, n := range p.Notes {
		notes[n.Track] = append(notes[n.Track], i)
	}
	gone := map[int]bool{}
	for t := range len(notes) {
		from := Instrument{Gain: 1, Styles: p.Tracks[t].Techniques}
		held := p.Tracks[t].Own
		file := func(style string) string { return from.Styles[style] }
		if name := p.Tracks[t].Instrument; held == "" && len(from.Styles) == 0 {
			ok := false
			if held, ok = c.SFZ(folder, name); !ok {
				if _, known := c.Instruments[name]; known && !slices.Contains(missing, name) {
					missing = append(missing, name)
				}
				continue
			}
			from = c.Instruments[name]
			file = func(style string) string {
				if from.Styles[style] == "" {
					return ""
				}
				return from.place(folder, from.Styles[style])
			}
		}
		p.Tracks[t].SFZ, p.Tracks[t].SFZGain = held, from.Gain
		if from.Styles["tremolo"] != "" {
			joinTremolo(p.Notes, notes[t], gone)
		}
		place := map[string]int{"": t}
		vowel := ""
		for _, i := range notes[t] {
			n := &p.Notes[i]
			if v := Vowel(n.Text); v != "" {
				vowel = v
			}
			style := n.Style
			switch {
			case from.Styles["eh"] != "":
				style = vowel
			case style == "" && n.Length < quick:
				style = "short"
			}
			sfz := file(style)
			if sfz == "" {
				continue
			}
			if _, ok := place[style]; !ok {
				if len(p.Tracks) == maxTracks {
					continue // the held sound is better than none
				}
				track := p.Tracks[t]
				track.SFZ, track.SFZGain = sfz, from.Gain
				place[style] = len(p.Tracks)
				p.Tracks = append(p.Tracks, track)
			}
			n.Track = place[style]
		}
	}
	if len(gone) > 0 {
		var left []plan.Note
		for i, n := range p.Notes {
			if !gone[i] {
				left = append(left, n)
			}
		}
		p.Notes = left
	}
	return missing
}

// joinTremolo makes one long note of each written tremolo, for recordings of players who
// tremble themselves.
func joinTremolo(notes []plan.Note, own []int, gone map[int]bool) {
	first := map[int]int{} // by key
	for _, i := range own {
		n := notes[i]
		if j, ok := first[n.Key]; ok && n.Again {
			notes[j].Length = n.Start + n.Length - notes[j].Start
			gone[i] = true
			continue
		}
		first[n.Key] = i
	}
}

// Vowel is the nearest recorded vowel of a sung syllable, or "" if it has none. The letters
// are read as in Latin and Italian, which is near enough for most other languages.
func Vowel(syllable string) string {
	s := strings.ToLower(syllable)
	s = strings.NewReplacer("qu", "q", "ae", "e", "æ", "e", "oe", "e", "œ", "e").Replace(s)
	for _, r := range s {
		switch {
		case strings.ContainsRune("aàáâãä", r):
			return "ah"
		case strings.ContainsRune("eèéêë", r):
			return "eh"
		case strings.ContainsRune("iìíîïy", r):
			return "ee"
		case strings.ContainsRune("oòóôõö", r):
			return "oh"
		case strings.ContainsRune("uùúûü", r):
			return "oo"
		}
	}
	return ""
}
