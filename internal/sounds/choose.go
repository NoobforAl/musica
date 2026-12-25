package sounds

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

// maxTracks is the most tracks that the engine takes.
const maxTracks = 256

// quick is the length below which a note is played short even without a mark. The held
// recordings need about this long to reach their full sound.
const quick = timing.PerSecond * 18 / 100

// Use gives the players of a plan the recorded sounds that are on this computer. A player who
// plays in several ways becomes several tracks. It returns what to download for the
// instruments that lack a recording, and those keep their simple sound.
func (c *Catalog) Use(p *plan.Plan, folder string) map[string][]File {
	c = c.largest(folder)
	missing := map[string][]File{}
	for {
		tried := *p
		tried.Tracks, tried.Notes, tried.Texts = slices.Clone(p.Tracks), slices.Clone(p.Notes), maps.Clone(p.Texts)
		tried.Warnings = slices.Clone(p.Warnings)
		texts := c.assign(&tried, folder, missing)
		more := c.trim(&tried, folder, texts)
		if len(more) == 0 {
			*p = tried
			return missing
		}
		maps.Copy(missing, more)
	}
}

// assign chooses a sound file for each note, as if all recordings were there, but not for the
// instruments in without. It returns the texts of the sound files that Musica brings itself.
func (c *Catalog) assign(p *plan.Plan, folder string, without map[string][]File) map[string]brought {
	texts := map[string]brought{}
	notes := make([][]int, len(p.Tracks))
	for i, n := range p.Notes {
		notes[n.Track] = append(notes[n.Track], i)
	}
	gone := map[int]bool{}
	for t := range len(notes) {
		if p.Tracks[t].Plugin != nil {
			continue // it plays its own sound
		}
		from := Instrument{Gain: 1, Styles: p.Tracks[t].Techniques}
		held := p.Tracks[t].Own
		file := func(style string) string { return from.Styles[style] }
		if name := p.Tracks[t].Instrument; held == "" && len(from.Styles) == 0 {
			if p.Tracks[t].Design != nil {
				continue // it sounds as someone described it
			}
			var known bool
			if from, known = c.Instruments[name]; !known || without[name] != nil {
				continue
			}
			bring := func(sfz string) string {
				if sfz == "" {
					return ""
				}
				// Not a real file: the engine gets the text, and counts the recordings from here.
				place := filepath.Join(folder, from.Source, path.Base(sfz))
				for _, f := range from.Files {
					if f.Path == sfz {
						texts[place] = brought{name, f}
					}
				}
				return place
			}
			held = bring(from.SFZ)
			file = func(style string) string { return bring(from.Styles[style]) }
		}
		p.Tracks[t].SFZ, p.Tracks[t].SFZGain = held, from.Gain
		if from.Styles["tremolo"] != "" {
			joinTremolo(p.Notes, notes[t], gone)
		}
		place := map[string]int{"": t}
		vowel, plucked := "", false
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
				if style == "pluck" && !plucked {
					plucked = true
					p.Warnings = append(p.Warnings, p.Tracks[t].Name+" has no plucked sound, so pizzicato sounds like normal notes.")
				}
				continue
			}
			if _, ok := place[style]; !ok {
				if len(p.Tracks)+len(p.Buses) == maxTracks {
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
	return texts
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
