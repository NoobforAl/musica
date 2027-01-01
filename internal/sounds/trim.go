package sounds

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/plan"
)

type stroke struct{ key, velocity int }

// brought is a sound file of the catalogue that a plan uses.
type brought struct {
	name string // of the instrument
	file File
}

// trim leaves out the recordings that a piece never plays, so that the engine needs less
// memory. It returns the instruments for which a recording is missing, and what to download for
// them: every note, but only as loud and in the ways that the piece needs. Then small changes
// of the piece need no other download.
func (c *Catalog) trim(p *plan.Plan, folder string, texts map[string]brought) map[string][]File {
	used := map[string]map[stroke]bool{} // by sound file
	pressed := map[string]bool{}         // the sound files of players who use the pedal
	for _, t := range p.Tracks {
		pressed[t.SFZ] = pressed[t.SFZ] || len(t.Pedals) > 0
	}
	own := map[string]string{} // who plays it
	for _, n := range p.Notes {
		file := p.Tracks[n.Track].SFZ
		if file == "" {
			continue
		}
		if used[file] == nil {
			used[file] = map[stroke]bool{}
		}
		used[file][stroke{n.Key, n.Velocity}] = true
		own[file] = "The sound file of " + p.Tracks[n.Track].Name
	}
	short, needed := map[string]bool{}, map[string]map[string]bool{}
	if p.Texts == nil {
		p.Texts = map[string]string{}
	}
	for place, b := range texts {
		text, err := plain(b.file)
		if err != nil {
			panic(err) // a test reads them all
		}
		all := trim(text, used[place], false)
		if !pressed[place] {
			all, _ = cut(all, func(find finder) bool { return !pedal(find) })
		}
		inst := c.Instruments[b.name]
		less, lacks := inst.without(folder, all)
		switch {
		case len(inst.missing(folder, inst.recordings(less))) > 0:
			short[b.name] = true
		case len(lacks) > 0:
			all = less
			p.Warnings = append(p.Warnings, fmt.Sprintf("New sounds for %s are missing: %s. To get them, run: musica sounds get %s", b.name, strings.Join(lacks, ", and "), b.name))
		}
		p.Texts[place] = all
		if needed[b.name] == nil {
			needed[b.name] = map[string]bool{}
		}
		for _, f := range inst.recordings(trim(text, used[place], true)) {
			needed[b.name][f.Path] = true
		}
	}
	for place, text := range p.Texts {
		if _, ok := texts[place]; !ok && used[place] != nil { // a file that came with the piece
			p.Texts[place] = trim(text, used[place], false)
			if silent := silent(p.Texts[place], used[place]); len(silent) > 0 {
				p.Warnings = append(p.Warnings, fmt.Sprintf("%s has no recording for %s, so you will not hear it.", own[place], strings.Join(silent, ", ")))
			}
		}
	}
	missing := map[string][]File{}
	for name := range short {
		inst := c.Instruments[name]
		var files []File
		for _, f := range inst.Files {
			// The licence always comes too.
			if needed[name][f.Path] || !slices.Contains([]string{".wav", ".flac", ".ogg"}, path.Ext(f.Path)) {
				files = append(files, f)
			}
		}
		missing[name] = inst.missing(folder, files)
	}
	return missing
}

// plain is a sound file of Musica in the form that ReadSFZ gives.
func plain(f File) (string, error) {
	r := &reader{folder: path.Dir(f.Path), defined: map[string]string{}}
	for line := range strings.Lines(uncomment(f.Text)) {
		if err := r.line(strings.TrimSpace(line), 0); err != nil {
			return "", err
		}
	}
	return r.out.String(), nil
}

// recordings are the files that a text plays.
func (i Instrument) recordings(text string) (out []File) {
	names := map[string]bool{}
	for line := range strings.Lines(text) {
		if name, ok := strings.CutPrefix(line, "sample="); ok {
			names[strings.TrimSuffix(name, "\n")] = true
		}
	}
	for _, f := range i.Files {
		if names[f.Path] {
			out = append(out, f)
		}
	}
	return out
}

// silent lists the notes that no region plays, from low to high.
func silent(text string, strokes map[stroke]bool) (out []string) {
	keys := map[int]bool{}
	for s := range strokes {
		if !keys[s.key] && !reaches(text, s) {
			keys[s.key] = true
		}
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		out = append(out, []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}[k%12]+strconv.Itoa(k/12-1))
	}
	return out
}

// trim takes a text of ReadSFZ, in which each header and each setting has its own line. It
// returns the whole text if nothing would be left. With anyKey, only the loudness counts.
func trim(text string, strokes map[stroke]bool, anyKey bool) string {
	if short, kept := cut(text, func(find finder) bool { return plays(find, strokes, anyKey) }); kept {
		return short
	}
	return text
}

func reaches(text string, s stroke) bool {
	_, kept := cut(text, func(find finder) bool { return plays(find, map[stroke]bool{s: true}, false) })
	return kept
}

// finder gives the value of the first of these settings that a region has, or "".
type finder func(names ...string) string

// struck reports whether a region is heard when a key goes down, and not when it goes up.
func struck(find finder) bool { return !strings.HasPrefix(find("trigger"), "release") }

// pedal reports whether a region is the noise of the pedal. The engine starts it with this
// controller.
func pedal(find finder) bool { return find("on_hicc300") != "" }

// without leaves out the recordings that came later, if some of their kind are missing. Who has
// the rest keeps that. It also returns what will not be heard.
func (i Instrument) without(folder, text string) (string, []string) {
	var lacks []string
	for _, later := range []struct {
		what string
		is   func(finder) bool
	}{
		{"what is heard when a key goes up", func(find finder) bool { return !struck(find) }},
		{"the noise of the pedal", pedal},
	} {
		these, some := cut(text, later.is)
		if !some || len(i.missing(folder, i.recordings(these))) == 0 {
			continue
		}
		if less, kept := cut(text, func(find finder) bool { return !later.is(find) }); kept {
			text, lacks = less, append(lacks, later.what)
		}
	}
	return text, lacks
}

// ready reports whether an instrument can be played, perhaps without the recordings that came
// later.
func (i Instrument) ready(folder string) bool {
	missing := i.missing(folder, i.Files)
	if len(missing) == 0 {
		return true
	}
	later := map[string]bool{}
	for _, f := range i.Files {
		if f.Text == "" {
			continue
		}
		text, err := plain(f)
		if err != nil {
			return false
		}
		text, _ = cut(text, func(find finder) bool { return !struck(find) || pedal(find) })
		for _, r := range i.recordings(text) {
			later[r.Path] = true
		}
	}
	return !slices.ContainsFunc(missing, func(f File) bool { return !later[f.Path] })
}

// cut keeps only some of the regions. It reports whether any is left.
func cut(text string, keep func(finder) bool) (string, bool) {
	type block struct {
		name string
		body strings.Builder
		set  map[string]string
	}
	var out strings.Builder
	levels := []string{"global", "master", "group", "region"}
	above := map[string]map[string]string{} // settings that hold for the regions below
	kept := false
	var now *block
	finish := func() {
		if now == nil {
			return
		}
		level := -1
		for i, l := range levels {
			if l == now.name {
				level = i
			}
		}
		if now.name != "region" {
			if level >= 0 {
				above[now.name] = now.set
				for _, l := range levels[level+1:] {
					delete(above, l)
				}
			}
		} else {
			find := func(names ...string) string {
				for _, level := range slices.Backward(levels) {
					set := above[level]
					if level == "region" {
						set = now.set
					}
					for _, n := range names {
						if v := set[n]; v != "" {
							return v
						}
					}
				}
				return ""
			}
			if !keep(find) {
				return
			}
			kept = true
		}
		out.WriteString("<" + now.name + ">\n" + now.body.String())
	}
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "<") {
			finish()
			now = &block{name: strings.Trim(line, "<>\n"), set: map[string]string{}}
			continue
		}
		if now == nil {
			return "", false
		}
		now.body.WriteString(line)
		name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		now.set[name] = value
	}
	finish()
	return out.String(), kept
}

// plays reports whether a note reaches a region. In doubt, it does.
func plays(find finder, strokes map[stroke]bool, anyKey bool) bool {
	number := func(normal int, names ...string) (int, bool) {
		v := find(names...)
		if v == "" {
			return normal, true
		}
		n, err := strconv.Atoi(v)
		return n, err == nil
	}
	low, a := number(0, "lokey", "key")
	high, b := number(127, "hikey", "key")
	soft, c := number(0, "lovel")
	loud, d := number(127, "hivel")
	if !a || !b || !c || !d || high < low {
		return true
	}
	for s := range strokes {
		if (anyKey || s.key >= low && s.key <= high) && s.velocity >= soft && s.velocity <= loud {
			return true
		}
	}
	return false
}
