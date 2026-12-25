// Package view writes a piece by measure or by part. The words of the composer move, but
// never change, and the music stays the same.
package view

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/ir"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// Options says what to write.
type Options struct {
	ByPart bool
	Only   []string // players to show; empty for all
}

// Turn returns a file in another view. It fails if the file has mistakes, or if the music
// would not be exactly the same.
func Turn(name, text string, load sema.Load, o Options) (string, error) {
	diags := &diag.List{}
	f := syntax.Parse(source.New(name, text), diags)
	music, places := sema.CompilePlaces(f, load, diags)
	if diags.Errors() > 0 {
		return "", errors.New("the file has mistakes")
	}
	if err := known(music, o.Only); err != nil {
		return "", err
	}
	var out strings.Builder
	done := 0
	for _, d := range f.Decls {
		c, ok := d.(*syntax.Composition)
		if !ok || places[c] == nil {
			continue
		}
		w := newWriter(f, c, places[c], o)
		out.WriteString(f.Source.Text[done:w.open])
		out.WriteString("{\n")
		w.block(c.Body, 0, len(places[c].Piece.Timeline.Measures))
		if w.err != nil {
			return "", w.err
		}
		out.WriteString(w.out.String())
		out.WriteString("}")
		done = w.close + 1
	}
	out.WriteString(f.Source.Text[done:])

	again := &diag.List{}
	g := syntax.Parse(source.New(name, out.String()), again)
	if again.Errors() == 0 {
		turned := format.File(g)
		if len(o.Only) > 0 {
			return turned, nil // only for reading
		}
		other := sema.Compile(syntax.Parse(source.New(name, turned), again), load, again)
		if again.Errors() == 0 {
			if err := same(music, other); err != nil {
				return "", err
			}
			if a, b := comments(f), comments(g); a != b {
				return "", errors.New("a comment would be lost")
			}
			return turned, nil
		}
	}
	return "", errors.New("Musica cannot write this piece in the other view: " + again.Sorted()[0].Message)
}

func known(m *ir.Music, only []string) error {
	var all []string
	for _, p := range m.Pieces {
		for _, x := range p.Players {
			if !slices.Contains(all, x.ID) {
				all = append(all, x.ID)
			}
		}
	}
	for _, n := range only {
		if !slices.Contains(all, n) {
			return fmt.Errorf("there is no player called %s. This file has: %s", n, strings.Join(all, ", "))
		}
	}
	return nil
}

func comments(f *syntax.File) string {
	var all []string
	for _, t := range f.Tokens {
		if t.Kind == syntax.Comment {
			all = append(all, t.Text)
		}
	}
	sort.Strings(all)
	return strings.Join(all, "\n")
}

type writer struct {
	f           *syntax.File
	p           *sema.Places
	o           Options
	out         strings.Builder
	err         error
	open, close int // the braces of the composition
	entries     map[int][]entry
	players     []string // in the order they are written
	deflt       string   // the player who needs no name in front
	width       int      // of the longest name, to line up the notes
	before      map[syntax.Stmt][]string
	after       map[syntax.Stmt][]string
	scope       int   // the measure after the block that is written, where its loudness ends
	written     int   // the measure after the last one that was written
	stops       []int // where the text of a statement can end
}

// entry is a line, words or loudness of a player in one measure.
type entry struct {
	player    string
	stmt      syntax.Stmt
	join      string
	text      string
	inMeasure bool
	first     bool // the first of a line outside measures in this measure
	to        int  // for loudness between measures: the measure after the last it covers
}

// notes reports whether it is a line of notes. The later measures of a long line have no
// statement of their own.
func (e entry) notes() bool {
	_, line := e.stmt.(*syntax.Line)
	return line || e.stmt == nil
}

func (e entry) loudness() bool {
	switch e.stmt.(type) {
	case *syntax.Loud, *syntax.At:
		return true
	}
	return false
}

func newWriter(f *syntax.File, c *syntax.Composition, p *sema.Places, o Options) *writer {
	w := &writer{f: f, p: p, o: o, entries: map[int][]entry{}, before: map[syntax.Stmt][]string{}, after: map[syntax.Stmt][]string{}}
	depth := 0
	w.open = -1
	for _, t := range f.Tokens {
		if t.Span.Start < c.Name.Span.End {
			continue
		}
		if t.Is("{") {
			if depth++; w.open < 0 {
				w.open = t.Span.Start
			}
		}
		if t.Is("}") {
			if depth--; depth == 0 {
				w.close = t.Span.Start
				break
			}
		}
	}
	w.comments(c.Body)
	w.read(c)
	return w
}

func (w *writer) fail(at source.Span, why string) {
	if w.err == nil {
		w.err = fmt.Errorf("line %d: %s", w.f.Source.Line(at.Start), why)
	}
}

// ---- Reading ----

// each calls fn for every statement, from the top.
func each(body []syntax.Stmt, fn func(syntax.Stmt)) {
	for _, s := range body {
		fn(s)
		switch s := s.(type) {
		case *syntax.Section:
			each(s.Body, fn)
		case *syntax.Part:
			each(s.Body, fn)
		case *syntax.Measure:
			each(s.Body, fn)
		case *syntax.Repeat:
			each(s.Body, fn)
			for _, e := range s.Ending {
				fn(e)
				each(e.Body, fn)
			}
		case *syntax.Ending:
			each(s.Body, fn)
		}
	}
}

// comments gives each comment to a statement that will be written: one at the end of a line
// to the statement on that line, others to the statement below.
func (w *writer) comments(body []syntax.Stmt) {
	type anchor struct {
		at   int
		stmt syntax.Stmt
		kept bool // parts and measures are not written as they were
	}
	var all []anchor
	dropped := map[syntax.Stmt]bool{}
	each(body, func(s syntax.Stmt) {
		w.stops = append(w.stops, s.Where().Start)
		part, isPart := s.(*syntax.Part)
		if isPart { // its repeats are written out
			each(part.Body, func(s syntax.Stmt) {
				switch s.(type) {
				case *syntax.Repeat, *syntax.Ending:
					dropped[s] = true
				}
			})
		}
		_, measure := s.(*syntax.Measure)
		all = append(all, anchor{s.Where().Start, s, !isPart && !measure && !dropped[s]})
	})
	inside := map[int]int{} // for each opening brace, its closing one
	var open []int
	for _, t := range w.f.Tokens {
		if t.Is("{") {
			open = append(open, t.Span.Start)
		} else if t.Is("}") && len(open) > 0 {
			inside[open[len(open)-1]] = t.Span.Start
			open = open[:len(open)-1]
		}
	}
	skip := func(at int) bool { // inside a text that is copied whole
		for _, a := range all {
			start, end := w.reach(a.stmt)
			if a.kept && start < at && at < end {
				return true
			}
		}
		return false
	}
	for i, t := range w.f.Tokens {
		if t.Kind != syntax.Comment || t.Span.Start < w.open || t.Span.Start > w.close || skip(t.Span.Start) {
			continue
		}
		own := i == 0 || w.f.Tokens[i-1].Kind == syntax.NewLine
		var last, next *anchor
		for k := range all {
			a := &all[k]
			if !a.kept {
				continue
			}
			if a.at < t.Span.Start {
				last = a
			} else if next == nil {
				next = a
			}
		}
		end := w.close
		for from, to := range inside {
			if from < t.Span.Start && t.Span.Start < to && to < end {
				end = to
			}
		}
		sameLine := last != nil && w.f.Source.Line(last.at) == w.f.Source.Line(t.Span.Start)
		switch {
		case !own && sameLine:
			w.after[last.stmt] = append(w.after[last.stmt], t.Text)
		case next != nil && next.at < end || last == nil && next != nil:
			w.before[next.stmt] = append(w.before[next.stmt], t.Text)
		case last != nil:
			w.before[last.stmt] = append(w.before[last.stmt], t.Text)
		default:
			w.out.WriteString(t.Text + "\n")
		}
	}
}

// reach is where the text of a statement starts and ends. For a block it is only its head.
func (w *writer) reach(s syntax.Stmt) (start, end int) {
	start = s.Where().Start
	depth := 0
	_, credits := s.(*syntax.Credits)
	head := false
	switch s.(type) {
	case *syntax.Section, *syntax.Repeat, *syntax.Ending, *syntax.Part, *syntax.Measure:
		head = true
	}
	i := sort.Search(len(w.f.Tokens), func(i int) bool { return w.f.Tokens[i].Span.Start >= start })
	end = start
	for ; i < len(w.f.Tokens); i++ {
		t := w.f.Tokens[i]
		switch {
		case t.Kind == syntax.EOF:
			return start, end
		case depth == 0 && end > start && (t.Kind == syntax.NewLine || t.Kind == syntax.Comment || t.Is("}") || slices.Contains(w.stops, t.Span.Start)):
			return start, end
		case t.Is("{"):
			if head {
				return start, end
			}
			depth++
		case t.Is("}"):
			depth--
			if depth == 0 && credits {
				return start, t.Span.End
			}
		}
		if t.Kind != syntax.NewLine && t.Kind != syntax.Comment {
			end = t.Span.End
		}
	}
	return start, end
}

func (w *writer) text(s syntax.Stmt) string {
	start, end := w.reach(s)
	return w.f.Source.Text[start:end]
}

func (w *writer) shown(player string) bool {
	return player == "" || len(w.o.Only) == 0 || slices.Contains(w.o.Only, player)
}

func (w *writer) read(c *syntax.Composition) {
	named := 0
	each(c.Body, func(s syntax.Stmt) {
		if x, ok := s.(*syntax.Setting); ok && x.Word == "instrument" {
			named++
			w.deflt = x.Values[0].Text
		}
	})
	if named > 1 {
		w.deflt = ""
	}
	starts := map[string]int{}
	for _, e := range w.p.Entries {
		if !w.shown(e.Player) {
			continue
		}
		if l, ok := e.Stmt.(*syntax.Line); ok {
			if at, ok := starts[e.Player]; !ok || e.Measure < at {
				if !ok {
					w.players = append(w.players, e.Player)
				}
				starts[e.Player] = e.Measure
			}
			if e.Lengths != nil {
				w.loose(e, l)
				continue
			}
			text := w.line(l, e.Player)
			w.entries[e.Measure] = append(w.entries[e.Measure], entry{player: e.Player, stmt: l, join: l.Join, text: text, inMeasure: true})
			continue
		}
		x := entry{player: e.Player, stmt: e.Stmt, inMeasure: e.InMeasure, to: e.End}
		switch s := e.Stmt.(type) {
		case *syntax.Loud:
			x.text = s.Word
		case *syntax.Sings:
			x.text, x.inMeasure = strings.TrimSpace(strings.TrimPrefix(w.text(s), "sings")), true
		default:
			x.text = w.text(s)
		}
		w.entries[e.Measure] = append(w.entries[e.Measure], x)
	}
	// Players who only have loudness come last.
	var silent []string
	add := func(p string) {
		if p != "" && w.shown(p) && !slices.Contains(w.players, p) && !slices.Contains(silent, p) {
			silent = append(silent, p)
		}
	}
	for _, e := range w.p.Entries {
		add(e.Player)
	}
	each(c.Body, func(s syntax.Stmt) {
		if x, ok := s.(*syntax.At); ok && x.From == x.To {
			if l, ok := x.Do.(*syntax.Loud); ok {
				add(l.Player.Text)
			}
		}
		if x, ok := s.(*syntax.Loud); ok {
			add(x.Player.Text)
		}
	})
	sort.Strings(silent)
	for _, p := range silent {
		starts[p] = math.MaxInt
	}
	w.players = append(w.players, silent...)
	for _, p := range w.players {
		if p != w.deflt {
			w.width = max(w.width, len(p)+2)
		}
	}
	sort.SliceStable(w.players, func(i, j int) bool { return starts[w.players[i]] < starts[w.players[j]] })
	// An accepted warning counts for everyone in the measure, so it always stands with the
	// first player there.
	for i, list := range w.entries {
		for k := range list {
			if _, ok := list[k].stmt.(*syntax.Allow); ok {
				list[k].player = w.leader(i, list[k].player)
			}
		}
	}
}

// leader is the first player in a measure, or other if there is none.
func (w *writer) leader(i int, other string) string {
	for _, p := range w.players {
		if slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player == p && e.notes() }) {
			return p
		}
	}
	if len(w.players) > 0 {
		return w.players[0]
	}
	return other
}

// line is the text of a line without its player and without then or also.
func (w *writer) line(l *syntax.Line, player string) string {
	start, end := w.reach(l)
	if l.Join != "" {
		start += len(l.Join)
	}
	return strings.TrimSpace(w.without(start, end, l.Items, player))
}

// without copies a piece of the text and leaves out the name of the player.
func (w *writer) without(start, end int, items []syntax.Item, player string) string {
	var cut []source.Span
	var look func([]syntax.Item)
	look = func(items []syntax.Item) {
		for _, it := range items {
			for _, n := range it.Prefix {
				if n.Text == player {
					cut = append(cut, n.Span)
				}
			}
			look(it.Items)
		}
	}
	look(items)
	text := w.f.Source.Text
	var out strings.Builder
	at := start
	for _, c := range cut {
		if c.Start < at || c.End > end {
			continue
		}
		out.WriteString(text[at:c.Start])
		for at = c.End; at < end && strings.ContainsRune(" \t\u00a0", rune(text[at])); at++ {
		}
	}
	out.WriteString(text[at:end])
	return out.String()
}

var timesEnd = regexp.MustCompile(`\s+x[0-9]+$`)

// loose cuts a line that stands outside measures into measures.
func (w *writer) loose(e sema.Entry, l *syntax.Line) {
	measures := w.p.Piece.Timeline.Measures
	m, used := e.Measure, e.Offset
	first := used.IsZero()
	_, lineEnd := w.reach(l)
	type piece struct {
		text   string
		length timing.Rat
		open   bool // it has no length of its own
		group  int  // up to which "each" it belongs
	}
	var pieces []piece
	eaches := map[int]string{}
	group, unit := 0, 0
	for i := range l.Items {
		it := &l.Items[i]
		end := lineEnd
		if i+1 < len(l.Items) {
			end = l.Items[i+1].Span.Start
			if p := l.Items[i+1].Prefix; len(p) > 0 {
				end = min(end, p[0].Span.Start)
			}
		}
		start := it.Span.Start
		if len(it.Prefix) > 0 {
			start = min(start, it.Prefix[0].Span.Start)
		}
		text := strings.TrimSpace(w.without(start, end, l.Items[i:i+1], e.Player))
		if it.Kind == syntax.EachItem {
			eaches[group] = text
			group++
			continue
		}
		copies := it.Times
		if copies > 1 {
			text = timesEnd.ReplaceAllString(text, "")
		}
		if it.Kind == syntax.PluckItem {
			var all timing.Rat
			for range max(1, len(it.Numbers)) * it.Times {
				all = all.Add(e.Lengths[unit])
				unit++
			}
			pieces = append(pieces, piece{text, all.Div(timing.R(int64(it.Times), 1)), it.Length == nil, group})
			for range it.Times - 1 {
				pieces = append(pieces, pieces[len(pieces)-1])
			}
			continue
		}
		for range copies {
			open := it.Length == nil && it.Kind != syntax.DynamicItem && it.Kind != syntax.CallItem
			pieces = append(pieces, piece{text, e.Lengths[unit], open, group})
			unit++
		}
	}
	var chunk []piece
	begun := false
	flush := func() {
		if len(chunk) == 0 {
			return
		}
		var words []string
		for i := 0; i < len(chunk); {
			n := 1
			for i+n < len(chunk) && chunk[i+n] == chunk[i] {
				n++
			}
			text := chunk[i].text
			if n > 1 {
				text += fmt.Sprintf(" x%d", n)
			}
			words = append(words, text)
			i += n
			if i == len(chunk) || chunk[i].group != chunk[i-1].group {
				g := chunk[i-1].group
				if each := eaches[g]; each != "" && slices.ContainsFunc(chunk, func(p piece) bool { return p.group == g && p.open }) {
					words = append(words, each)
				}
			}
		}
		join := "then"
		if first {
			join = ""
		}
		var stmt syntax.Stmt = l
		if begun {
			stmt = nil
		}
		w.entries[m] = append(w.entries[m], entry{player: e.Player, stmt: stmt, join: join, text: strings.Join(words, "  "), inMeasure: true, first: first})
		begun, chunk = true, nil
	}
	for _, p := range pieces {
		if used.Add(p.length).Cmp(measures[m].Length) > 0 && !used.IsZero() {
			w.fail(l.Span, "a note here goes on into the next measure. Write it as two notes with tie, then try again.")
			return
		}
		chunk = append(chunk, p)
		used = used.Add(p.length)
		if used.Less(measures[m].Length) {
			continue
		}
		flush()
		for m < len(measures) && !used.Less(measures[m].Length) {
			used = used.Sub(measures[m].Length)
			m++
		}
		first = true
		if !used.IsZero() {
			w.fail(l.Span, "a note here goes on into the next measure. Write it as two notes with tie, then try again.")
			return
		}
		if m == len(measures) {
			break
		}
	}
	flush()
}

// ---- Writing ----

func (w *writer) write(s syntax.Stmt, text string) {
	if s != nil {
		for _, c := range w.before[s] {
			w.out.WriteString(c + "\n")
		}
		if c := w.after[s]; len(c) > 0 {
			text += "    " + strings.Join(c, " ")
		}
		// Something can be written several times, but its comments only once.
		delete(w.before, s)
		delete(w.after, s)
	}
	w.out.WriteString(text + "\n")
}

func (w *writer) number(i int) int {
	if w.p.Pickup {
		return i
	}
	return i + 1
}

// block writes what is inside a composition, section, repeat or ending.
func (w *writer) block(body []syntax.Stmt, start, end int) {
	type inner struct {
		stmt     syntax.Stmt
		from, to int
	}
	var blocks []inner
	var shared []syntax.Stmt
	for _, s := range body {
		switch s := s.(type) {
		case *syntax.Section, *syntax.Repeat:
			blocks = append(blocks, inner{s, w.p.At[s], w.p.End[s]})
		case *syntax.Part, *syntax.Measure:
		default:
			shared = append(shared, s)
		}
	}
	at := start
	for i := 0; i <= len(blocks); i++ {
		to := end
		if i < len(blocks) {
			to = blocks[i].from
		}
		// Settings belong before the block they were written above.
		var mine []syntax.Stmt
		limit := w.close
		if i < len(blocks) {
			limit = blocks[i].stmt.Where().Start
		}
		for len(shared) > 0 && shared[0].Where().Start < limit {
			mine = append(mine, shared[0])
			shared = shared[1:]
		}
		w.stretch(mine, at, to, end)
		if i == len(blocks) {
			break
		}
		b := blocks[i]
		w.out.WriteString("\n")
		w.write(b.stmt, w.text(b.stmt)+" {")
		switch s := b.stmt.(type) {
		case *syntax.Section:
			w.block(s.Body, b.from, b.to)
		case *syntax.Repeat:
			main := b.to
			if len(s.Ending) > 0 {
				main = w.p.At[s.Ending[0]]
			}
			w.block(s.Body, b.from, main)
			for _, e := range s.Ending {
				w.write(e, w.text(e)+" {")
				w.block(e.Body, w.p.At[e], w.p.End[e])
				w.out.WriteString("}\n")
			}
		}
		w.out.WriteString("}\n")
		at = b.to
	}
}

// stretch writes the measures from a to b, which have no block between them. end is the end
// of the block around them.
func (w *writer) stretch(shared []syntax.Stmt, a, b, end int) {
	w.scope = end
	place := map[int][]syntax.Stmt{} // what stands before a measure
	into := map[int][]entry{}        // what goes in front of the lines of a measure
	for _, s := range shared {
		at := min(max(w.p.At[s], a), b)
		if x, ok := s.(*syntax.At); ok { // it stands at the measure it is about
			if i := x.From - w.number(0); i >= a && i < b {
				at = i
			} else if _, ok := x.Do.(*syntax.Setting); ok && i >= b {
				at = b // it is about a measure in a later block
			}
		}
		if x, ok := s.(*syntax.Loud); ok && x.Player.Text != "" && w.shown(x.Player.Text) && at < b && !w.sounds(x.Player.Text, b, w.scope) {
			into[at] = append(into[at], entry{player: x.Player.Text, stmt: s, text: x.Word, to: w.scope})
			continue
		}
		if w.hidden(s) {
			continue
		}
		if x, ok := s.(*syntax.Loud); ok && w.o.ByPart && x.Player.Text == "" && at > a && at == end-1 {
			into[at] = append(into[at], entry{stmt: s, text: x.Word, inMeasure: true, to: end}) // "at measure" and the last one
			continue
		}
		if x, ok := s.(*syntax.Allow); ok && w.o.ByPart {
			if who := w.leader(at, ""); who != "" && at < b {
				into[at] = append(into[at], entry{player: who, stmt: x, text: w.text(x)})
				continue
			}
		}
		if x, ok := s.(*syntax.At); ok && x.From == x.To {
			// Loudness of one measure goes into that measure.
			if l, ok := x.Do.(*syntax.Loud); ok && w.shown(l.Player.Text) {
				if i := x.From - w.number(0); i >= a && i < b && !w.overruled(shared, x) {
					into[i] = append(into[i], entry{player: l.Player.Text, stmt: s, text: l.Word, inMeasure: true})
					continue
				}
			}
		}
		place[at] = append(place[at], s)
	}
	for i, list := range into {
		w.entries[i] = append(list, w.entries[i]...)
	}
	for i := a; i < b; i++ {
		if !slices.ContainsFunc(place[i], func(s syntax.Stmt) bool { x, ok := s.(*syntax.At); return ok && x.To > x.From && isLoud(x.Do) }) {
			w.narrow(i) // otherwise it stays above, so that the longer one still wins
		}
	}
	if w.o.ByPart {
		for i := a; i <= b; i++ {
			if i > a { // with "at measure" the last one wins, so the smaller come later
				sort.SliceStable(place[i], func(x, y int) bool { return wide(place[i][x]) < wide(place[i][y]) })
			}
			k := 0
			for ; k < len(place[i]) && wide(place[i][k]) < 2; k++ {
				w.write(place[i][k], w.moved(place[i][k], i, a, end))
			}
			if i < b {
				w.lift(i, i > a && k > 0 && wide(place[i][0]) == 0)
			}
			for _, s := range place[i][k:] {
				w.write(s, w.moved(s, i, a, end))
			}
			if i < b {
				w.liftMeasure(i)
			}
		}
		w.parts(a, b)
		return
	}
	for i := a; i <= b; i++ {
		// What stands before a measure counts from the end of the last one that is written.
		between := i < b && slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player != "" && !e.inMeasure })
		if i > a && w.written < i && (between || slices.ContainsFunc(place[i], func(s syntax.Stmt) bool { _, at := s.(*syntax.At); return !at })) {
			w.empty(i - 1)
		}
		k := 0
		for ; k < len(place[i]) && wide(place[i][k]) < 2; k++ {
			w.write(place[i][k], w.text(place[i][k]))
		}
		if i < b {
			w.lift(i, false)
		}
		for _, s := range place[i][k:] {
			w.write(s, w.text(s))
		}
		if i < b {
			w.measure(i, i == b-1 || slices.ContainsFunc(place[i], func(s syntax.Stmt) bool { _, ok := s.(*syntax.Allow); return ok }))
		}
	}
}

// wide orders statements before a measure: loudness for everyone, for one player, the rest.
func wide(s syntax.Stmt) int {
	if x, ok := s.(*syntax.Loud); ok {
		if x.Player.Text == "" {
			return 0
		}
		return 1
	}
	return 2
}

func isLoud(s syntax.Stmt) bool {
	_, ok := s.(*syntax.Loud)
	return ok
}

// overruled reports whether a later "at measure" for more measures starts at the same one.
func (w *writer) overruled(shared []syntax.Stmt, one *syntax.At) bool {
	return slices.ContainsFunc(shared, func(s syntax.Stmt) bool {
		x, ok := s.(*syntax.At)
		if !ok || x.From != one.From || x.To == x.From || x.Where().Start < one.Where().Start {
			return false
		}
		return isLoud(x.Do)
	})
}

// narrow moves loudness before a measure into the measure, if it is only for that one and
// cannot stand before it: because the player goes on later, or because loudness for everyone
// has moved. The smaller come later, because the last one wins.
func (w *writer) narrow(i int) {
	all := slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player == "" && e.to > 0 })
	var first, second, rest []entry
	for _, e := range w.entries[i] {
		_, loud := e.stmt.(*syntax.Loud)
		switch {
		case loud && e.player == "" && e.to > 0:
			first = append(first, e)
		case loud && !e.inMeasure && e.player != "" && e.to == i+1 && (all || w.sounds(e.player, e.to, w.scope)):
			e.inMeasure = true
			second = append(second, e)
		default:
			rest = append(rest, e)
		}
	}
	w.entries[i] = slices.Concat(first, inOrder(second), rest)
}

// inOrder sorts as the lines stand in the file.
func inOrder(list []entry) []entry {
	sort.SliceStable(list, func(i, j int) bool { return list[i].stmt.Where().Start < list[j].stmt.Where().Start })
	return list
}

// covers writes loudness of a player for the measures from i.
func (w *writer) covers(i int, e entry) string {
	text := w.shortName(e.player) + e.text
	if e.to-1 > i {
		return fmt.Sprintf("at measure %d to %d %s", w.number(i), w.number(e.to-1), text)
	}
	return fmt.Sprintf("at measure %d %s", w.number(i), text)
}

// lift writes loudness of single players above the parts, if it could not stand in the part:
// because all is set, and it must win over loudness for everyone, or because the player goes
// on after it ends.
func (w *writer) lift(i int, all bool) {
	before := func(e entry) bool {
		_, loud := e.stmt.(*syntax.Loud)
		return loud && !e.inMeasure && e.player != ""
	}
	lifted := map[string]bool{} // all of a player or nothing, so that the last one still wins
	for _, e := range w.entries[i] {
		if before(e) && (all || w.sounds(e.player, e.to, w.scope)) {
			lifted[e.player] = true
		}
	}
	var up, rest []entry
	for _, e := range w.entries[i] {
		if before(e) && lifted[e.player] {
			up = append(up, e)
		} else {
			rest = append(rest, e)
		}
	}
	for _, e := range inOrder(up) {
		w.write(e.stmt, w.covers(i, e))
	}
	w.entries[i] = rest
}

// liftMeasure writes loudness of one measure above the parts, if some of it is for everyone.
func (w *writer) liftMeasure(i int) {
	if !slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player == "" && e.loudness() }) {
		return
	}
	w.entries[i] = slices.DeleteFunc(w.entries[i], func(e entry) bool {
		if !e.inMeasure || !e.loudness() {
			return false
		}
		e.to = i + 1
		w.write(e.stmt, w.covers(i, e))
		return true
	})
}

// hidden reports whether a statement is only about players that are not shown.
func (w *writer) hidden(s syntax.Stmt) bool {
	if x, ok := s.(*syntax.At); ok {
		s = x.Do
	}
	switch x := s.(type) {
	case *syntax.Loud:
		return !w.shown(x.Player.Text)
	case *syntax.Setting:
		return x.Player.Text != "" && !w.shown(x.Player.Text)
	}
	return false
}

// sounds reports whether a player has notes in these measures.
func (w *writer) sounds(player string, from, to int) bool {
	for i := from; i < to; i++ {
		if slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player == player && e.notes() }) {
			return true
		}
	}
	return false
}

func (w *writer) plays(player string, from, to int) bool {
	for i := from; i < to; i++ {
		if slices.ContainsFunc(w.entries[i], func(e entry) bool { return e.player == player }) {
			return true
		}
	}
	return false
}

// moved is the text of a setting that no longer stands before its measure.
func (w *writer) moved(s syntax.Stmt, at, start, end int) string {
	text := w.text(s)
	if at == start {
		return text
	}
	switch x := s.(type) {
	case *syntax.Loud:
		if at >= end {
			return text
		}
		if end-1 > at {
			return fmt.Sprintf("at measure %d to %d %s", w.number(at), w.number(end-1), text)
		}
		return fmt.Sprintf("at measure %d %s", w.number(at), text)
	case *syntax.Setting:
		if x.Word == "tempo" || x.Word == "meter" || x.Word == "key" {
			return fmt.Sprintf("at measure %d %s", w.number(at), text)
		}
		if x.Word == "volume" || x.Word == "pan" || x.At.End > 0 {
			if at >= len(w.p.Piece.Timeline.Measures) {
				w.fail(x.Where(), "this stands after the last measure, so it changes nothing. Remove it first")
			}
			return fmt.Sprintf("at measure %d %s", w.number(at), text)
		}
	}
	return text
}

// group sorts what stands in a measure: loudness first, then line by line for each player.
func (w *writer) group(i int, player string) (between, loud, lines []entry) {
	for _, e := range w.entries[i] {
		if e.player != player {
			continue
		}
		_, isLoud := e.stmt.(*syntax.Loud)
		_, isAt := e.stmt.(*syntax.At)
		switch {
		case !e.inMeasure:
			between = append(between, e)
		case isLoud || isAt:
			loud = append(loud, e)
		default:
			lines = append(lines, e)
		}
	}
	sort.SliceStable(between, func(i, j int) bool {
		_, a := between[i].stmt.(*syntax.Allow)
		_, b := between[j].stmt.(*syntax.Allow)
		if a != b {
			return a
		}
		return !a && between[i].stmt.Where().Start < between[j].stmt.Where().Start
	})
	return between, loud, lines
}

func (w *writer) measure(i int, always bool) {
	type each struct {
		player string
		lines  []entry
	}
	var all []each
	allowed := false // a warning is accepted here, so the measure must be written
	var loud []entry // in the order it was written, because the last one wins
	for _, e := range w.entries[i] {
		if e.inMeasure && e.loudness() {
			loud = append(loud, e)
		}
	}
	for _, e := range w.entries[i] {
		if _, ok := e.stmt.(*syntax.Allow); ok {
			allowed = true
			w.write(e.stmt, e.text)
		}
	}
	for _, p := range w.players {
		between, _, lines := w.group(i, p)
		for _, e := range between {
			if x, ok := e.stmt.(*syntax.Loud); ok {
				w.write(e.stmt, w.named(p, "")+x.Word)
			}
		}
		if len(lines) > 0 {
			all = append(all, each{p, lines})
		}
	}
	if len(all)+len(loud) == 0 {
		if always || allowed {
			w.empty(i)
		}
		return
	}
	w.written = i + 1
	count := len(loud)
	for _, x := range all {
		count += len(x.lines)
	}
	if count == 1 && len(all) == 1 && len(all[0].lines) == 1 {
		if e := all[0].lines[0]; !strings.Contains(e.text, "\n") && len(w.before[e.stmt])+len(w.after[e.stmt]) == 0 {
			fmt.Fprintf(&w.out, "measure %d { %s }\n", w.number(i), strings.TrimSpace(w.shortName(all[0].player)+e.text))
			return
		}
	}
	if count > 2 {
		w.out.WriteString("\n") // room between long measures
	}
	fmt.Fprintf(&w.out, "measure %d {\n", w.number(i))
	for _, e := range loud {
		w.write(e.stmt, w.named(e.player, "")+e.text)
	}
	for _, x := range all {
		for _, e := range x.lines {
			if _, words := e.stmt.(*syntax.Sings); words {
				w.write(e.stmt, fmt.Sprintf("%-*s", w.width, "sings ")+e.text)
				continue
			}
			w.write(e.stmt, w.named(x.player, e.join)+e.text)
		}
	}
	w.out.WriteString("}\n")
}

func (w *writer) empty(i int) {
	fmt.Fprintf(&w.out, "measure %d { }\n", w.number(i))
	w.written = i + 1
}

func (w *writer) shortName(player string) string {
	if player == w.deflt || player == "" {
		return ""
	}
	return player + ". "
}

// named is the start of a line for a player.
func (w *writer) named(player, join string) string {
	if join != "" {
		join += " "
	}
	if player == w.deflt || player == "" {
		return join
	}
	name := player + ". "
	if join == "" {
		name += strings.Repeat(" ", max(0, w.width-len(name)))
	}
	return join + name
}

func (w *writer) parts(a, b int) {
	lastUsed := false
	for _, p := range w.players {
		if b > a && slices.ContainsFunc(w.entries[b-1], func(e entry) bool { return e.player == p && (e.inMeasure || !e.loudness()) }) {
			lastUsed = true
		}
	}
	first := true
	for _, p := range w.players {
		if !w.plays(p, a, b) {
			continue
		}
		fmt.Fprintf(&w.out, "\npart %s {\n", p)
		w.written = a
		waiting := -1 // the last measure with something in front of it
		for i := a; i < b; i++ {
			between, loud, lines := w.group(i, p)
			if len(between) > 0 {
				if w.written < i {
					w.empty(i - 1)
				}
				waiting = i
			}
			allowed := false
			for _, e := range between {
				if _, ok := e.stmt.(*syntax.Allow); ok {
					allowed = true
				}
				w.write(e.stmt, e.text)
			}
			all := append(loud, lines...)
			if len(all) > 0 {
				w.written = i + 1
			}
			switch {
			case len(all) == 0 && allowed:
				w.empty(i)
			case len(all) == 0:
			case len(all) == 1 && !strings.Contains(all[0].text, "\n") && len(w.before[all[0].stmt])+len(w.after[all[0].stmt]) == 0:
				fmt.Fprintf(&w.out, "measure %d { %s }\n", w.number(i), all[0].text)
			default:
				fmt.Fprintf(&w.out, "measure %d {\n", w.number(i))
				for _, e := range all {
					text := e.text
					if e.join != "" {
						text = e.join + " " + text
					}
					if _, words := e.stmt.(*syntax.Sings); words {
						text = "sings " + text
					}
					w.write(e.stmt, text)
				}
				w.out.WriteString("}\n")
			}
		}
		if waiting >= w.written { // cresc and dim lead to it, also if it is silent
			w.empty(waiting)
		}
		if first && !lastUsed && b > a && w.written < b { // keep the silence at the end
			w.empty(b - 1)
		}
		first = false
		w.out.WriteString("}\n")
	}
	if first && b > a {
		w.empty(b - 1)
	}
}
