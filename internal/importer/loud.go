package importer

import (
	"slices"

	"musicalang/internal/instrument"
)

// level is the loudness in force: a word, and cresc or dim if one is open.
type level struct{ word, wedge string }

func (l level) same(x level) bool {
	full := func(w string) string {
		if w == "" {
			return "mf" // as if nothing was written
		}
		return w
	}
	return full(l.word) == full(x.word) && l.wedge == x.wedge
}

// marked is the loudness of a player as Musica will understand what is written so far. A word in
// the top line is for all lines, and one in an "also" line only for that line.
type marked struct {
	all  level
	own  map[int]level // of a line, where it differs
	said map[int]bool  // the signs that the top line has shown to all
}

func (w *marked) at(line int) level {
	if l, ok := w.own[line]; ok {
		return l
	}
	return w.all
}

// say writes a word in a line.
func (w *marked) say(n *note, line int, word string) {
	n.before = append(n.before, word)
	now := w.at(line)
	if instrument.Louder(word) >= 0 {
		now = level{word: word}
		if line == 0 {
			w.all, w.own = now, nil
			return
		}
	} else if now.wedge = word; line == 0 {
		w.all = now
		for k, l := range w.own { // it goes on from the level that each line has
			w.own[k] = level{l.word, word}
		}
		return
	}
	if w.own == nil {
		w.own = map[int]level{}
	}
	w.own[line] = now
}

// louds puts the loudness words of a measure into its lines. A word that is already true for a
// line, because the top line said it, is not written again.
func (w *marked) louds(lines []*voice, measure int) {
	early(lines, measure)
	type place struct {
		*note
		line int
	}
	var notes []place
	for k, v := range lines {
		for _, n := range v.items {
			if !n.rest() || n.loud != nil {
				notes = append(notes, place{n, k})
			}
		}
	}
	slices.SortStableFunc(notes, func(a, b place) int { return a.at.Cmp(b.at) })
	for _, n := range notes {
		want := level{n.level, n.wedge}
		if !slices.ContainsFunc(n.loud, func(l loud) bool { return !w.said[l.event] }) && w.at(n.line).same(want) {
			continue
		}
		for _, l := range n.loud {
			now := w.at(n.line)
			if w.said[l.event] && (now.word == l.word && now.wedge == "" || now.wedge == l.word) {
				continue
			}
			w.say(n.note, n.line, l.word)
			if n.line == 0 {
				w.said[l.event] = true
			}
		}
		if n.rest() || w.at(n.line).same(want) {
			continue
		}
		// The line has changed its place, or the top line has said something else.
		n.before = slices.DeleteFunc(n.before, func(x string) bool { return x == want.wedge })
		if word := want.word; word == "" {
			w.say(n.note, n.line, "mf")
		} else if len(n.before) == 0 || n.before[len(n.before)-1] != word {
			w.say(n.note, n.line, word)
		}
		if want.wedge != "" {
			w.say(n.note, n.line, want.wedge)
		}
	}
}

// early moves words to a rest where they stand on the page: cresc and dim, which begin there, and
// words of the top line if another line has notes before the top line has one.
func early(lines []*voice, measure int) {
	for k, v := range lines {
		for _, n := range v.items {
			if n.rest() {
				continue
			}
			for i, l := range n.loud {
				if l.measure != measure || !l.at.Less(n.at) {
					break
				}
				rest := slices.IndexFunc(v.items, func(x *note) bool { return x.rest() && x.at.Cmp(l.at) == 0 })
				if rest < 0 {
					continue
				}
				end := i
				for end < len(n.loud) && n.loud[end].measure == measure && n.loud[end].at.Cmp(l.at) == 0 {
					end++
				}
				if instrument.Louder(n.loud[end-1].word) < 0 || k == 0 && sounds(lines[1:], l.at, n.at) {
					v.items[rest].loud, n.loud = n.loud[:end], n.loud[end:]
					break
				}
			}
		}
	}
}

// sounds reports whether a note begins between two places.
func sounds(lines []*voice, from, to rat) bool {
	return slices.ContainsFunc(lines, func(v *voice) bool {
		return slices.ContainsFunc(v.items, func(x *note) bool { return !x.rest() && !x.at.Less(from) && x.at.Less(to) })
	})
}
