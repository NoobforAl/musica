package lsp

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Changing notes that are written already: higher, longer, louder and so on. The text changes as
// little as possible. Before a change goes out, its music is compared with the old one, and no
// other note may be different.

// wish is what the editor sends. Measure is the number of the measure on the paper, if the user
// clicked there.
type wish struct {
	Range   textRange `json:"range"`
	Measure *int      `json:"measure"`
	Action  string    `json:"action"`
}

// written is one item of a line, where it stands in the text.
type written struct {
	it         *syntax.Item
	start, end int // from the note to its last mark, without the player and x4
	core       int // the end of the note itself, before its length
	marks      []syntax.Token
	with       source.Span // with f, or empty
	list       []syntax.Item
	at         int // in list
	inside     []*written
	voice      []*syntax.Line // the lines that share the measure with it
	scope      int            // notes of one scope take the octave from each other
	owner      string         // the pattern or the name that it belongs to
	pattern    bool
}

// stays reports whether an item has no notes to change.
func (w *written) stays() bool {
	return w.it.Kind == syntax.DynamicItem || w.it.Kind == syntax.EachItem
}

func (w *written) holds() bool {
	return w.it.Kind == syntax.GroupItem || w.it.Kind == syntax.RepeatItem
}

// writing is a text with its items and its music.
type writing struct {
	src  *source.File
	toks []syntax.Token
	all  []*written // in the order of the text, with groups before what is in them
	c    *studio.Checked
	at   map[int]*played // by the place of the note, worked out once
}

func (s *server) writingOf(f *file) *writing {
	c := s.check(f)
	w := &writing{src: c.File.Source, toks: c.File.Tokens, c: c}
	scope := 0
	for _, d := range c.File.Decls {
		switch d := d.(type) {
		case *syntax.Composition:
			w.lines(d.Body, &scope, "")
		case *syntax.Pattern:
			scope++
			w.lines(d.Body, &scope, d.Name.Text)
		case *syntax.Named:
			scope++
			w.items(d.Items, written{scope: scope, owner: d.Name.Text}, nil)
		}
	}
	return w
}

// lines looks for items in the blocks of a composition or of a pattern.
func (w *writing) lines(body []syntax.Stmt, scope *int, pattern string) {
	var voice []*syntax.Line
	for i, x := range body {
		switch x := x.(type) {
		case *syntax.Section:
			w.lines(x.Body, scope, pattern)
		case *syntax.Part:
			w.lines(x.Body, scope, pattern)
		case *syntax.Measure:
			w.lines(x.Body, scope, pattern)
		case *syntax.Repeat:
			w.lines(x.Body, scope, pattern)
			for _, e := range x.Ending {
				w.lines(e.Body, scope, pattern)
			}
		case *syntax.Line:
			if x.Bad {
				continue
			}
			if x.Join != "then" {
				voice = []*syntax.Line{x}
				for _, next := range body[i+1:] {
					if l, ok := next.(*syntax.Line); ok && l.Join == "then" {
						voice = append(voice, l)
					} else if ok {
						break
					}
				}
			}
			if pattern == "" {
				*scope++
			}
			w.items(x.Items, written{scope: *scope, owner: pattern, pattern: pattern != "", voice: voice}, nil)
		}
	}
}

func (w *writing) items(list []syntax.Item, like written, inside []*written) {
	for i := range list {
		x := like
		x.it, x.list, x.at, x.inside = &list[i], list, i, inside
		w.place(&x)
		w.all = append(w.all, &x)
		if x.holds() {
			w.items(x.it.Items, like, append(slices.Clone(inside), &x))
		}
	}
}

// place finds where an item begins and ends. Its marks are read from the words.
func (w *writing) place(x *written) {
	it := x.it
	x.start, x.core = it.Span.Start, it.Span.End
	if n := len(it.Prefix); n > 0 && it.Prefix[n-1].Span.End > x.start {
		x.start = it.Prefix[n-1].Span.End
		for x.start < x.core && strings.ContainsRune(" \t", rune(w.src.Text[x.start])) {
			x.start++
		}
	}
	for _, p := range it.Pitches {
		x.core = max(x.core, p.Name.Span.End)
		for _, d := range p.Add {
			x.core = max(x.core, d.Name.Span.End)
		}
	}
	if it.Text != nil {
		x.core = max(x.core, it.Text.Span.End)
	}
	for _, c := range it.Changes {
		x.core = max(x.core, c.Word.Span.End, c.Value.Span.End)
	}
	x.end = x.core
	if it.Length != nil {
		x.end = max(x.end, it.Length.Span.End)
	} else if it.Rhythm != nil {
		x.end = max(x.end, it.Rhythm.Name.Span.End)
	}
	if it.Kind == syntax.DynamicItem || it.Kind == syntax.SameItem {
		return
	}
	i, _ := slices.BinarySearchFunc(w.toks, x.end, func(t syntax.Token, at int) int { return cmp.Compare(t.Span.Start, at) })
	marks, loud := syntax.Words("mark"), syntax.Words("loudness")
	for ; i < len(w.toks); i++ {
		t := w.toks[i]
		if t.Kind != syntax.Word {
			break
		}
		if slices.Contains(marks, t.Text) {
			x.marks = append(x.marks, t)
		} else if i+1 < len(w.toks) && t.Text == "with" && slices.Contains(loud, w.toks[i+1].Text) {
			i++
			x.with = t.Span.To(w.toks[i].Span)
		} else {
			break
		}
		x.end = w.toks[i].Span.End
	}
}

// chosen finds the items of a selection. Without one, it is the item at the cursor.
func (w *writing) chosen(from, to int) (out []*written) {
	if from >= to {
		var best, group *written
		for _, x := range w.all {
			if from < x.start || from > x.end || x.stays() {
				continue
			}
			if x.holds() {
				group = x
			} else if best == nil || from == x.start {
				best = x // between two notes without a space, the second one
			}
		}
		if best != nil {
			return []*written{best}
		}
		if group == nil {
			return nil
		}
		from, to = group.start, group.end
	}
	for _, x := range w.all {
		if x.start < to && x.end > from && !x.holds() && !x.stays() {
			out = append(out, x)
		}
	}
	return out
}

// played is a place in the music that has the notes of an item.
type played struct {
	note   *ir.Note
	piece  *ir.Piece
	cell   *ir.Cell
	key    theory.Key
	unit   int64 // of the meter: 4 for quarters
	player *instrument.Instrument
}

// pieces are all pieces of the music, also patterns that main plays alone.
func pieces(m *ir.Music) []*ir.Piece {
	out := slices.Clone(m.Pieces)
	if m.Main != nil {
		for _, p := range m.Main.Plays {
			if p.Made != nil {
				out = append(out, p.Made)
			}
		}
	}
	return out
}

// inside calls fn for each note below a node. Uses of the same node are looked at once.
func inside(n ir.Node, seen map[ir.Node]bool, fn func(*ir.Note)) {
	if seen[n] {
		return
	}
	seen[n] = true
	switch n := n.(type) {
	case *ir.Note:
		fn(n)
	case *ir.Sequence:
		for _, x := range n.Items {
			inside(x, seen, fn)
		}
	case *ir.Parallel:
		for _, x := range n.Voices {
			inside(x, seen, fn)
		}
	case *ir.Tuplet:
		inside(n.Child, seen, fn)
	case *ir.Repeat:
		inside(n.Child, seen, fn)
	case *ir.Instance:
		inside(n.Body, seen, fn)
	}
}

// played finds an item in the music. In a measure with the same notes as another one it is only
// found if there is no better place.
func (w *writing) played(x *written) *played {
	if w.at == nil {
		w.at = map[int]*played{}
		for _, p := range pieces(w.c.Music) {
			for _, c := range p.Cells {
				w.find(p, c)
			}
		}
	}
	return w.at[x.start]
}

func (w *writing) find(p *ir.Piece, c *ir.Cell) {
	if c.Measure >= len(p.Timeline.Measures) {
		return
	}
	m := p.Timeline.Measures[c.Measure]
	here := played{piece: p, cell: c, unit: m.Meter.Unit, key: p.Timeline.KeyAt(m.Start)}
	if who := p.Player(c.Player); who != nil {
		here.player = who.Plays()
	}
	seen := map[ir.Node]bool{}
	for _, v := range c.Voices {
		inside(v, seen, func(n *ir.Note) {
			if n.Origin.File != w.src.Name {
				return
			}
			if old := w.at[n.Origin.Start]; old == nil || old.cell.SameAs != nil && c.SameAs == nil {
				x := here
				x.note = n
				w.at[n.Origin.Start] = &x
			}
		})
	}
}

// level is how loud the notes around it are.
func (p *played) level() string {
	loud := ""
	p.piece.Events(p.cell.Player, p.cell.Start, p.cell.Start.Add(p.cell.Voices[0].Length()), func(e ir.Event) bool {
		if e.Note == nil || e.Note.Origin != p.note.Origin {
			return true
		}
		loud = p.piece.Level(p.cell.Player, e.Line)(e.At)
		return false
	})
	return cmp.Or(loud, "mf")
}

// ---- What can be changed ----

// noPitch says why a note cannot become higher or lower, or "".
func (w *writing) noPitch(x *written) string {
	switch x.it.Kind {
	case syntax.RestItem:
		return "A rest has no height."
	case syntax.PluckItem:
		return "pluck takes its notes from the chord " + x.it.Name.Text + ". Write another chord there."
	}
	if len(x.it.Pitches) == 0 {
		return "This text takes the note before it. Change that one, or write a note before the text."
	}
	for _, p := range x.it.Pitches {
		if _, _, ok := theory.ParsePitch(p.Name.Text); len(p.Add) > 0 {
			return fmt.Sprintf("This note is made from %s, so it cannot be changed alone. Change %s or the distance after it.", p.Name.Text, p.Name.Text)
		} else if !ok || p.From.Text != "" {
			if at := w.played(x); at != nil && at.note.Drum != "" {
				return "A drum has no height. Write another drum, such as snare."
			}
			return fmt.Sprintf("%s is a name that stands for a note, so it cannot be changed here. Change it where it gets its note.", p.Name.Text)
		}
	}
	return ""
}

// elsewhere says why an item has no notes of its own, or "".
func (w *writing) elsewhere(x *written) string {
	switch {
	case x.it.Kind == syntax.SameItem && x.it.Count > 0:
		return fmt.Sprintf("These are the notes of measure %d. Change them there.", x.it.Count)
	case x.it.Kind == syntax.SameItem:
		return "These are the notes of the measure before. Change them there."
	case x.it.Kind == syntax.CallItem:
		return fmt.Sprintf("These notes come from the pattern %s. Change them there.", x.it.Name.Text)
	case len(x.it.Changes) > 0:
		return fmt.Sprintf("These notes come from the name %s. Change them there.", w.name(x))
	case x.it.Kind == syntax.NoteItem && len(x.it.Pitches) == 1:
		p := x.it.Pitches[0]
		for _, d := range w.c.File.Decls {
			if d, ok := d.(*syntax.Named); ok && p.From.Text == "" && d.Name.Text == p.Name.Text && d.Kind.Text != "note" {
				return fmt.Sprintf("These notes come from the name %s. Change them there.", p.Name.Text)
			}
		}
	}
	return ""
}

func (w *writing) name(x *written) string {
	if len(x.it.Pitches) > 0 {
		return x.it.Pitches[0].Name.Text
	}
	return x.it.Name.Text
}

// copied says why a note on the paper cannot be changed: its measure is the same as another one.
func (w *writing) copied(x *written, number int) string {
	same := 0
	for _, p := range pieces(w.c.Music) {
		for _, c := range p.Cells {
			if c.Measure >= len(p.Timeline.Measures) || p.Timeline.Measures[c.Measure].Number != number {
				continue
			}
			found := false
			for _, v := range c.Voices {
				inside(v, map[ir.Node]bool{}, func(n *ir.Note) {
					found = found || n.Origin.File == w.src.Name && n.Origin.Start == x.start
				})
			}
			if found && c.SameAs == nil {
				return ""
			} else if found {
				same = *c.SameAs
			}
		}
	}
	if same == 0 {
		return ""
	}
	return fmt.Sprintf("Measure %d has the same notes as measure %d. Change them there, and both will change.", number, same)
}

// choose reads a wish, and finds its notes.
func (s *server) choose(f *file, params json.RawMessage) (*writing, []*written, wish, error) {
	var p wish
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, nil, p, &problem{badParams, err.Error()}
	}
	w := s.writingOf(f)
	found := w.chosen(offset(w.src, p.Range.Start), offset(w.src, p.Range.End))
	if len(found) == 0 {
		return nil, nil, p, refuse("There is no note here. Put the cursor on a note, or select some.")
	}
	for _, x := range found {
		why := w.elsewhere(x)
		if why == "" && p.Measure != nil {
			why = w.copied(x, *p.Measure)
		}
		if why != "" {
			return nil, nil, p, refuse("%s", why)
		}
	}
	return w, found, p, nil
}

// markOf is a mark that the notes can have.
type markOf struct {
	Mark string `json:"mark"`
	On   bool   `json:"on"`
}

// offered are the marks for the menu, with the common ones first.
var offered = []string{"staccato", "accent", "tenuto", "legato", "tie", "trill", "tremolo", "hold", "pizzicato", "bowed", "muted", "strum"}

// note says what is at a place, and what can be done with it.
func (s *server) note(f *file, params json.RawMessage) (any, error) {
	w, found, _, err := s.choose(f, params)
	if err != nil {
		return nil, err
	}
	first := found[0]
	title := strings.Join(strings.Fields(w.src.Text[first.start:first.end]), " ")
	if len(found) > 1 {
		title = fmt.Sprintf("%d notes", len(found))
	}
	hint := ""
	switch {
	case first.pattern:
		hint = fmt.Sprintf("This is in the pattern %s. It changes everywhere the pattern is used.", first.owner)
	case first.owner != "":
		hint = fmt.Sprintf("This belongs to the name %s. It changes everywhere the name is used.", first.owner)
	case len(found) == 1 && first.it.Times > 1:
		hint = fmt.Sprintf("This is written once and played %d times. All of them change.", first.it.Times)
	}
	pitch, loud := "", ""
	marks := []markOf{}
	notes := slices.DeleteFunc(slices.Clone(found), func(x *written) bool { return x.it.Kind == syntax.RestItem })
	if len(notes) == 0 {
		pitch = w.noPitch(first)
	}
	for _, x := range notes {
		pitch = cmp.Or(pitch, w.noPitch(x))
	}
	if len(notes) > 0 {
		at := w.played(notes[0])
		loud = w.loudOf(notes[0], at)
		for _, m := range offered {
			if m == "strum" && len(notes[0].it.Pitches) < 2 {
				continue
			}
			if at != nil && len(at.player.Ignored([]string{m})) > 0 {
				continue
			}
			marks = append(marks, markOf{m, !slices.ContainsFunc(notes, func(x *written) bool { return !w.hasMark(x, m) })})
		}
	}
	return object{"title": title, "hint": hint, "pitch": pitch, "loud": loud, "marks": marks, "rest": len(notes) > 0,
		"range": rangeOf(w.src, source.Span{Start: first.start, End: found[len(found)-1].end})}, nil
}

// hasMark also sees marks after each.
func (w *writing) hasMark(x *written, mark string) bool {
	if slices.ContainsFunc(x.marks, func(t syntax.Token) bool { return t.Text == mark }) {
		return true
	}
	at := w.played(x)
	return at != nil && (mark == "tie" && at.note.Tie || slices.Contains(at.note.Marks, mark))
}

func (w *writing) loudOf(x *written, at *played) string {
	if x.it.With != "" {
		return x.it.With
	}
	if at == nil {
		return "mf"
	}
	return cmp.Or(at.note.With, at.level())
}

// ---- Changes ----

// spanEdit puts a new text in a place.
type spanEdit struct {
	at   source.Span
	text string
}

// change works out the new text. Actions are up, down, octaveUp, octaveDown, halfUp, halfDown,
// longer, shorter, louder, softer, rest and the marks.
func (s *server) change(f *file, params json.RawMessage) (any, error) {
	w, found, p, err := s.choose(f, params)
	if err != nil {
		return nil, err
	}
	var edits []spanEdit
	switch p.Action {
	case "up", "down", "octaveUp", "octaveDown", "halfUp", "halfDown":
		edits, err = w.move(found, p.Action)
	case "longer", "shorter":
		edits, err = w.stretch(found, p.Action == "longer", offset(w.src, p.Range.Start), offset(w.src, p.Range.End))
	case "louder", "softer":
		edits, err = w.louder(found, p.Action == "louder")
	case "rest":
		edits, err = w.silence(found)
	default:
		if !slices.Contains(offered, p.Action) {
			return nil, &problem{badParams, "unknown action " + p.Action}
		}
		edits, err = w.mark(found, p.Action)
	}
	if err != nil {
		return nil, err
	}
	slices.SortFunc(edits, func(a, b spanEdit) int { return cmp.Compare(a.at.Start, b.at.Start) })
	text, out := w.src.Text, []textEdit{}
	start, end := found[0].start, found[len(found)-1].end
	first, last := start, end
	for _, e := range slices.Backward(edits) {

		text = text[:e.at.Start] + e.text + text[e.at.End:]
	}
	for _, e := range edits {
		out = append(out, textEdit{rangeOf(w.src, e.at), e.text})
		more := len(e.text) - (e.at.End - e.at.Start)
		if e.at.End <= start && e.at != (source.Span{Start: start, End: start}) {
			first += more
		}
		if e.at.End <= end {
			last += more
		}
	}
	if p.Action != "longer" && p.Action != "shorter" {
		if err := s.onlyThese(f, w, text, found); err != nil {
			return nil, err
		}
	}
	// The places in bytes are for the paper, and the range for the text.
	now := source.New(f.name, text)
	return object{"edits": out, "from": first, "to": last, "range": rangeOf(now, source.Span{Start: first, End: last})}, nil
}

// move changes the height. A note without a number takes the octave of the one before, so the
// next note gets its number if it would change.
func (w *writing) move(found []*written, action string) (edits []spanEdit, err error) {
	found = slices.DeleteFunc(slices.Clone(found), func(x *written) bool { return x.it.Kind == syntax.RestItem })
	if len(found) == 0 {
		return nil, refuse("A rest has no height.")
	}
	for _, x := range found {
		if why := w.noPitch(x); why != "" {
			return nil, refuse("%s", why)
		}
	}
	var high error
	edits = w.octaves(found, func(x *written, p theory.Pitch) *theory.Pitch {
		key := theory.Key{}
		if at := w.played(x); at != nil {
			key = at.key
		}
		switch action {
		case "up":
			p = key.Above(p)
		case "down":
			p = key.Below(p)
		case "octaveUp":
			p.Octave++
		case "octaveDown":
			p.Octave--
		case "halfUp":
			p = key.Spell(p.MIDI() + 1)
		case "halfDown":
			p = key.Spell(p.MIDI() - 1)
		}
		if p.Octave < 0 || p.Octave > 9 || p.MIDI() > 127 {
			high = refuse("There is no note beyond this one.")
		}
		return &p
	})
	return edits, high
}

// octaves writes new pitches for some notes, or takes them away if to gives nil, and keeps the
// octaves of all others in their scopes.
func (w *writing) octaves(found []*written, to func(*written, theory.Pitch) *theory.Pitch) (edits []spanEdit) {
	scopes := map[int]bool{}
	for _, x := range found {
		scopes[x.scope] = true
	}
	const unknown, lost = -1, -2
	scope, before, now := -1, unknown, unknown // the octave that the next note takes, in the old and the new text
	for _, x := range w.all {
		if !scopes[x.scope] || len(x.it.Pitches) == 0 {
			continue
		}
		if x.scope != scope {
			scope, before, now = x.scope, unknown, unknown
		}
		var at *played
		mine := slices.Contains(found, x)
		for i, written := range x.it.Pitches {
			p, octave, ok := theory.ParsePitch(written.Name.Text)
			if !ok || written.From.Text != "" {
				if before = unknown; mine {
					now = lost
				} else {
					now = unknown
				}
				continue
			}
			if octave == "" {
				if p.Octave = before; before < 0 {
					p.Octave = 4
					if at = w.played(x); at != nil && i < len(at.note.Pitches) && len(written.Add) == 0 {
						p.Octave = at.note.Pitches[i].Octave
					}
				}
				if before == unknown && now == unknown {
					now = p.Octave // both texts take it from the same place
				}
			}
			before = p.Octave
			if !mine {
				if octave == "" && now != p.Octave {
					edits = append(edits, spanEdit{written.Name.Span, written.Name.Text + strconv.Itoa(p.Octave)})
				}
				now = p.Octave
				continue
			}
			q := to(x, p)
			if q == nil {
				continue
			}
			text := named(*q, written.Name.Text)
			if octave != "" || q.Octave != now {
				text += strconv.Itoa(q.Octave)
			}
			now = q.Octave
			edits = append(edits, spanEdit{written.Name.Span, text})
		}
	}
	return edits
}

// named writes the name of a pitch without its octave, as Sol if the old one was such a name.
func named(p theory.Pitch, old string) string {
	name := p.Class()
	if len(old) > 1 && old[1] >= 'a' && old[1] <= 'z' && old[1] != 'b' {
		name = [...]string{"Do", "Re", "Mi", "Fa", "Sol", "La", "Si"}[p.Step] + name[1:]
	}
	return name
}

// silence makes rests.
func (w *writing) silence(found []*written) ([]spanEdit, error) {
	found = slices.DeleteFunc(slices.Clone(found), func(x *written) bool { return x.it.Kind == syntax.RestItem })
	if len(found) == 0 {
		return nil, refuse("This is a rest already.")
	}
	edits := w.octaves(found, func(*written, theory.Pitch) *theory.Pitch { return nil })
	for _, x := range found {
		edits = append(edits, spanEdit{source.Span{Start: x.start, End: x.core}, "rest"})
		if after := x.beforeMarks(); after < x.end {
			edits = append(edits, spanEdit{source.Span{Start: after, End: x.end}, ""})
		}
	}
	return edits, nil
}

// beforeMarks is where the marks of a note can begin.
func (w *written) beforeMarks() int {
	if w.it.Length != nil {
		return w.it.Length.Span.End
	}
	return w.core
}

// without takes a word away, with the space before it.
func (w *writing) without(at source.Span) spanEdit {
	start := len(strings.TrimRight(w.src.Text[:at.Start], " \t"))
	return spanEdit{source.Span{Start: start, End: at.End}, ""}
}

// mark adds a mark to all notes, or takes it away if all of them have it.
func (w *writing) mark(found []*written, mark string) (edits []spanEdit, err error) {
	found = slices.DeleteFunc(slices.Clone(found), func(x *written) bool { return x.it.Kind == syntax.RestItem })
	if len(found) == 0 {
		return nil, refuse("A rest has no marks.")
	}
	add := slices.ContainsFunc(found, func(x *written) bool { return !w.hasMark(x, mark) })
	for _, x := range found {
		own := slices.IndexFunc(x.marks, func(t syntax.Token) bool { return t.Text == mark })
		switch {
		case add && !w.hasMark(x, mark):
			at := x.beforeMarks()
			for _, m := range x.marks {
				at = max(at, m.Span.End)
			}
			edits = append(edits, spanEdit{source.Span{Start: at, End: at}, " " + mark})
		case !add && own < 0:
			return nil, refuse("%s is written for several notes together. Remove it there.", mark)
		case !add:
			edits = append(edits, w.without(x.marks[own].Span))
		}
	}
	return edits, nil
}

// louder writes with f after a note, or takes it away when the note is as loud as the others.
func (w *writing) louder(found []*written, up bool) (edits []spanEdit, err error) {
	levels := []string{"ppp", "pp", "p", "mp", "mf", "f", "ff", "fff"}
	found = slices.DeleteFunc(slices.Clone(found), func(x *written) bool { return x.it.Kind == syntax.RestItem })
	if len(found) == 0 {
		return nil, refuse("A rest has no loudness.")
	}
	for _, x := range found {
		at := w.played(x)
		i := slices.Index(levels, w.loudOf(x, at))
		if up {
			i++
		} else {
			i--
		}
		if i < 0 || i >= len(levels) {
			continue
		}
		around := "mf"
		if at != nil {
			around = at.level()
		}
		each := at != nil && x.it.With == "" && at.note.With != "" // it comes from each
		switch {
		case levels[i] == around && x.it.With != "":
			edits = append(edits, w.without(x.with))
		case x.it.With != "":
			edits = append(edits, spanEdit{x.with, "with " + levels[i]})
		case levels[i] != around || each:
			edits = append(edits, spanEdit{source.Span{Start: x.end, End: x.end}, " with " + levels[i]})
		}
	}
	if len(edits) == 0 {
		return nil, refuse("There is nothing beyond this loudness.")
	}
	return edits, nil
}

// ---- Lengths ----

var ladder = []struct {
	name   string
	length timing.Rat
}{
	{"thirtysecond", timing.R(1, 32)}, {"sixteenth", timing.R(1, 16)}, {"sixteenth.", timing.R(3, 32)}, {"eighth", timing.R(1, 8)}, {"eighth.", timing.R(3, 16)},
	{"quarter", timing.R(1, 4)}, {"quarter.", timing.R(3, 8)}, {"half", timing.R(1, 2)}, {"half.", timing.R(3, 4)}, {"whole", timing.R(1, 1)}, {"whole.", timing.R(3, 2)},
}

// lengthLike writes a length in the way of another one: quarter, q or 1. It gives "" if there is
// no such word.
func lengthLike(r timing.Rat, old *syntax.Length, unit int64) string {
	if old != nil && old.Number {
		text := r.Times(unit).Decimal()
		if again, ok := timing.ParseDecimal(text); ok && again.Cmp(r.Times(unit)) == 0 {
			return text
		}
		return ""
	}
	for _, l := range ladder {
		if l.length.Cmp(r) == 0 {
			if old != nil && len(strings.TrimRight(old.Text, ".")) == 1 {
				return l.name[:1] + strings.TrimLeft(l.name, "abcdefghijklmnopqrstuvwxyz")
			}
			return l.name
		}
	}
	return ""
}

func lengthOf(l *syntax.Length, unit int64) (timing.Rat, bool) {
	if l.Number {
		r, ok := timing.ParseDecimal(l.Text)
		return r.Mul(timing.R(1, unit)), ok
	}
	return timing.ParseLength(l.Text)
}

// stretch makes notes longer or shorter, to the next length with or without a dot. The measure
// can become too full by that, and then the usual message says so.
func (w *writing) stretch(found []*written, longer bool, from, to int) (edits []spanEdit, err error) {
	var targets []*written
	for _, x := range found {
		for _, g := range x.inside {
			whole := from <= g.start && to >= g.end || from >= to && len(found) > 1
			if g.it.Length != nil && whole {
				x = g
				break
			}
			if g.it.Kind == syntax.GroupItem || x.it.Length == nil {
				return nil, refuse("These notes share one length. Put the cursor on the length after the }, or select all of it.")
			}
		}
		if !slices.Contains(targets, x) {
			targets = append(targets, x)
		}
	}
	given := map[*written]bool{}
	together := map[int]bool{} // the words each that got a new length
	for _, x := range targets {
		unit, marks := int64(4), ""
		at := w.played(x)
		if at == nil {
			at = w.near(x)
		}
		if at != nil {
			unit = at.unit
		}
		like, now, ok := x.it.Length, timing.Rat{}, false
		if like != nil {
			now, ok = lengthOf(like, unit)
		} else if i := slices.IndexFunc(x.list[x.at:], func(it syntax.Item) bool { return it.Kind == syntax.EachItem }); i >= 0 {
			each, at := x.list[x.at+i], x.list[x.at+i].Span.Start
			if together[at] {
				continue
			}
			if like = each.Length; like == nil {
				return nil, refuse("The lengths come from the rhythm %s. Change it there, or write a length after each note.", each.Rhythm.Name.Text)
			}
			now, ok = lengthOf(like, unit)
			if x.all(x.at+i, targets) {
				together[at] = true
				old := *x
				x = &old
				x.it = &syntax.Item{Length: like} // all notes before each, so it changes itself
			} else if y := w.item(&x.list[x.at+i]); y != nil {
				marks = strings.TrimRight(w.src.Text[like.Span.End:y.end], " \t") // a note with its own length does not get these
			}
		} else {
			now, ok = w.shared(x)
			like = styleOf(x)
			if ok {
				ok = w.write(x, now, like, unit, targets, given, &edits)
			}
		}
		if !ok || now.Sign() <= 0 {
			return nil, refuse("This note has no length of its own yet. Write one first, such as quarter.")
		}
		text := ""
		for _, l := range ladder {
			if longer && now.Less(l.length) {
				text = lengthLike(l.length, like, unit)
				break
			} else if !longer && l.length.Less(now) {
				text = lengthLike(l.length, like, unit)
			}
		}
		if text == "" {
			return nil, refuse("There is no %s length.", map[bool]string{true: "longer", false: "shorter"}[longer])
		}
		if x.it.Length != nil {
			edits = append(edits, spanEdit{x.it.Length.Span, text})
		} else {
			edits = append(edits, spanEdit{source.Span{Start: x.core, End: x.core}, " " + text + marks})
		}
	}
	return edits, nil
}

// item finds what was made for an item of a line.
func (w *writing) item(it *syntax.Item) *written {
	if i := slices.IndexFunc(w.all, func(x *written) bool { return x.it == it }); i >= 0 {
		return w.all[i]
	}
	return nil
}

// all reports whether the notes that get their length from each, at a place in the list, are all
// among some others.
func (w *written) all(each int, others []*written) bool {
	for i := each - 1; i >= 0 && w.list[i].Kind != syntax.EachItem; i-- {
		it := &w.list[i]
		if it.Length != nil || it.Kind == syntax.DynamicItem || it.Kind == syntax.CallItem {
			continue
		}
		if !slices.ContainsFunc(others, func(x *written) bool { return x.it == it }) {
			return false
		}
	}
	return true
}

// styleOf is a length that is written beside a note, to write new ones in the same way.
func styleOf(x *written) *syntax.Length {
	for _, l := range x.voice {
		for i := range l.Items {
			if l.Items[i].Length != nil {
				return l.Items[i].Length
			}
		}
	}
	return nil
}

// together are the items of the lines that share a measure, without what is inside { }.
func (w *writing) together(x *written) (out []*written) {
	for _, y := range w.all {
		if len(y.inside) == 0 && len(x.voice) > 0 && len(y.voice) > 0 && y.voice[0] == x.voice[0] {
			out = append(out, y)
		}
	}
	return out
}

// near finds something that is played in the same lines, for a rest.
func (w *writing) near(x *written) *played {
	for _, y := range w.together(x) {
		if at := w.played(y); at != nil {
			return at
		}
	}
	return nil
}

// shares reports whether an item has no length, and so takes its part of the measure.
func (w *written) shares() bool {
	if w.stays() || w.it.Length != nil || w.it.Kind == syntax.CallItem || w.it.Kind == syntax.SameItem || len(w.inside) > 0 {
		return false
	}
	if w.it.Kind == syntax.RepeatItem && slices.ContainsFunc(w.it.Items, func(it syntax.Item) bool { return it.Length != nil || it.Kind == syntax.EachItem }) {
		return false
	}
	return !slices.ContainsFunc(w.list[w.at:], func(it syntax.Item) bool { return it.Kind == syntax.EachItem })
}

// shared is the length of the notes that share a measure.
func (w *writing) shared(x *written) (timing.Rat, bool) {
	if x.owner != "" {
		return timing.Rat{}, false
	}
	for _, y := range w.together(x) {
		if !y.shares() || y.holds() {
			continue
		}
		if at := w.played(y); at != nil {
			return at.note.Dur, true
		}
	}
	return timing.Rat{}, false
}

// write gives the other notes of the measure the length that they have now, so that they keep it.
func (w *writing) write(x *written, now timing.Rat, like *syntax.Length, unit int64, targets []*written, given map[*written]bool, edits *[]spanEdit) bool {
	text := lengthLike(now, like, unit)
	if text == "" {
		return false
	}
	for _, y := range w.together(x) {
		if y.shares() && !given[y] && !slices.Contains(targets, y) {
			given[y] = true
			*edits = append(*edits, spanEdit{source.Span{Start: y.core, End: y.core}, " " + text})
		}
	}
	return true
}

// ---- Only these notes ----

// onlyThese compiles the new text, and refuses it if something else would change too.
func (s *server) onlyThese(f *file, w *writing, text string, found []*written) error {
	c := studio.Compile(f.name, text, s.load(f, s.openText))
	if c.Diags.Errors() > w.c.Diags.Errors() {
		known := map[string]bool{}
		for _, d := range w.c.Diags.Sorted() {
			known[d.Message] = true
		}
		for _, d := range c.Diags.Sorted() {
			if !known[d.Message] && strings.HasPrefix(d.Code, "E") {
				return refuse("This is not possible here. %s", d.Message)
			}
		}
		return refuse("This is not possible here, because it would make a mistake.")
	}
	a, b := pieces(w.c.Music), pieces(c.Music)
	same := &comparison{src: w.src, seen: map[[2]ir.Node]bool{}}
	for _, x := range found {
		same.ours = append(same.ours, x.start)
	}
	ok := len(a) == len(b)
	for i := 0; ok && i < len(a); i++ {
		ok = len(a[i].Cells) == len(b[i].Cells)
		for k := 0; ok && k < len(a[i].Cells); k++ {
			x, y := a[i].Cells[k], b[i].Cells[k]
			ok = x.Measure == y.Measure && x.Player == y.Player && x.Covers == y.Covers && len(x.Voices) == len(y.Voices)
			for v := 0; ok && v < len(x.Voices); v++ {
				ok = same.node(x.Voices[v], y.Voices[v])
			}
		}
	}
	if !ok && same.line > 0 {
		return refuse("This would also change the note in line %d, so nothing was done.", same.line)
	} else if !ok {
		return refuse("This would also change other notes, so nothing was done.")
	}
	return nil
}

// comparison looks for differences apart from the notes that the user changes.
type comparison struct {
	src  *source.File
	ours []int
	seen map[[2]ir.Node]bool
	line int // of a note that is different
}

func (c *comparison) mine(n *ir.Note) bool {
	return n.Origin.File == c.src.Name && slices.Contains(c.ours, n.Origin.Start)
}

func (c *comparison) all(a, b []ir.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !c.node(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (c *comparison) node(a, b ir.Node) bool {
	if c.seen[[2]ir.Node{a, b}] {
		return true // equal, or there was an answer already
	}
	c.seen[[2]ir.Node{a, b}] = true
	if a.Length().Cmp(b.Length()) != 0 {
		return false
	}
	switch a := a.(type) {
	case *ir.Note:
		if c.mine(a) {
			_, rest := b.(*ir.Rest)
			_, note := b.(*ir.Note)
			return rest || note
		}
		if y, ok := b.(*ir.Note); ok {
			x, y := *a, *y
			x.Origin, y.Origin = ir.Origin{}, ir.Origin{}
			if reflect.DeepEqual(x, y) {
				return true
			}
		}
		if a.Origin.File == c.src.Name {
			c.line = a.Origin.Line
		}
		return false
	case *ir.Rest:
		_, ok := b.(*ir.Rest)
		return ok
	case *ir.Dynamic:
		y, ok := b.(*ir.Dynamic)
		return ok && a.Word == y.Word
	case *ir.Sequence:
		y, ok := b.(*ir.Sequence)
		return ok && c.all(a.Items, y.Items)
	case *ir.Parallel:
		y, ok := b.(*ir.Parallel)
		return ok && c.all(a.Voices, y.Voices)
	case *ir.Tuplet:
		y, ok := b.(*ir.Tuplet)
		return ok && a.Ratio == y.Ratio && c.node(a.Child, y.Child)
	case *ir.Repeat:
		y, ok := b.(*ir.Repeat)
		return ok && a.Times == y.Times && c.node(a.Child, y.Child)
	case *ir.Instance:
		y, ok := b.(*ir.Instance)
		return ok && a.Pattern == y.Pattern && c.node(a.Body, y.Body)
	}
	return false
}
