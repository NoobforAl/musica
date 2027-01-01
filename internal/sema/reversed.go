package sema

import (
	"maps"
	"slices"

	"musicalang/internal/ir"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// before is what the music so far says about the next note of a line. In reversed music that
// note comes first, so it takes the tie and the legato. The loudness word stands where the next
// one was, so that it still covers the same notes. So does the word for the pedal.
type before struct {
	word        string
	pedal       *ir.Dynamic
	tie, legato bool
}

// turner reads music forwards and builds it backwards, line by line.
type turner struct {
	now   map[int]before
	lines map[[2]int]int // the numbers of the lines inside patterns
}

func newTurner() *turner { return &turner{now: map[int]before{}, lines: map[[2]int]int{}} }

// reversed turns music around. Lengths and marks stay with their notes. A tie or legato that
// leads out of the music goes to the last note, so turning it twice changes nothing.
func reversed(n ir.Node) ir.Node {
	if n.Count() > maxNotes {
		return n // copying would take too long, and using it is an error in any case
	}
	t := newTurner()
	t.turn(n, 0)
	t.open()
	out := t.turn(n, 0)
	maps.DeleteFunc(t.now, func(_ int, x before) bool { return x.word == "" && x.pedal == nil })
	out, _ = t.start(out, 0)
	return out
}

// copies counts what a change makes, up to a limit.
func copies(n ir.Node, c syntax.Change) int {
	switch c.Word.Text {
	case "stretched":
		return 1 // the notes are shared
	case "reversed":
		return turnedSize(n, maxCopied)
	}
	return size(n, maxCopied)
}

// turnedSize counts what turning a node around can make, up to a limit.
func turnedSize(n ir.Node, most int) int {
	all := 1
	var in []ir.Node
	switch n := n.(type) {
	case *ir.Note:
		return size(n, most)
	case *ir.Sequence:
		in = n.Items
	case *ir.Parallel:
		in = n.Voices
	case *ir.Tuplet:
		in = []ir.Node{n.Child}
	case *ir.Instance:
		in = []ir.Node{n.Body}
	case *ir.Repeat:
		if in = []ir.Node{n.Child}; n.Times > 1 {
			in = append(in, n.Child) // the first time may differ from the others
		}
	}
	for _, c := range in {
		if all > most {
			break
		}
		all += turnedSize(c, most-all)
	}
	return all
}

// open keeps what the last notes say, for the first ones. Music that ends with the pedal up most
// likely began so too.
func (t *turner) open() {
	for line, x := range t.now {
		x.word = ""
		if x.pedal != nil && x.pedal.Word != ir.PedalUp {
			x.pedal = nil
		}
		t.now[line] = x
	}
}

// branch numbers the lines of a pattern. The first goes on with the line around it.
func (t *turner) branch(line, i int) int {
	if i == 0 {
		return line
	}
	k := [2]int{line, i}
	if _, known := t.lines[k]; !known {
		t.lines[k] = len(t.lines) + 1
	}
	return t.lines[k]
}

func (t *turner) turn(n ir.Node, line int) ir.Node {
	switch n := n.(type) {
	case *ir.Note:
		was, legato := t.now[line], slices.Contains(n.Marks, "legato")
		t.now[line] = before{was.word, was.pedal, n.Tie, legato}
		if n.Tie == was.tie && legato == was.legato {
			return n
		}
		x := *n
		x.Tie = was.tie
		if legato != was.legato {
			x.Marks = slices.DeleteFunc(slices.Clone(n.Marks), func(m string) bool { return m == "legato" })
			if was.legato {
				x.Marks = append(x.Marks, "legato")
			}
		}
		return &x
	case *ir.Dynamic:
		was := t.now[line]
		if n.IsPedal() {
			t.now[line] = before{was.word, n, was.tie, was.legato}
			if was.pedal == nil {
				return ir.NewSequence([]ir.Node{})
			}
			return was.pedal
		}
		t.now[line] = before{n.Word, was.pedal, was.tie, was.legato}
		if was.word == "" {
			return ir.NewSequence([]ir.Node{})
		}
		return turnedWord(was.word)
	case *ir.Sequence:
		out := make([]ir.Node, 0, len(n.Items))
		for _, x := range n.Items {
			y := t.turn(x, line)
			if _, word := x.(*ir.Dynamic); word {
				if _, still := y.(*ir.Dynamic); !still {
					continue
				}
			}
			out = append(out, y)
		}
		slices.Reverse(out)
		return ir.NewSequence(out)
	case *ir.Parallel:
		out := make([]ir.Node, len(n.Voices))
		for i, x := range n.Voices {
			out[i] = t.turn(x, t.branch(line, i))
		}
		return ir.NewParallel(out)
	case *ir.Tuplet:
		return ir.NewTuplet(n.Ratio, t.turn(n.Child, line))
	case *ir.Instance:
		x := *n
		x.Body = t.turn(n.Body, line)
		return &x
	case *ir.Repeat:
		was := maps.Clone(t.now)
		first := t.turn(n.Child, line)
		if n.Times < 2 || maps.Equal(was, t.now) {
			return ir.NewRepeat(n.Times, first)
		}
		// The first time follows other music than the later ones. Now it is the last.
		return ir.NewSequence([]ir.Node{ir.NewRepeat(n.Times-1, t.turn(n.Child, line)), first})
	}
	return n
}

// turnedWord is a loudness word in reversed music: what grew now fades.
func turnedWord(word string) *ir.Dynamic {
	switch word {
	case "cresc":
		word = "dim"
	case "dim":
		word = "cresc"
	}
	return &ir.Dynamic{Word: word}
}

// words are those that no note has taken yet.
func (x before) words() (out []ir.Node) {
	if x.pedal != nil {
		out = append(out, x.pedal)
	}
	if x.word != "" {
		out = append(out, turnedWord(x.word))
	}
	return out
}

// start puts the words that are left where their lines begin. line is the one that n
// stands in.
func (t *turner) start(n ir.Node, line int) (ir.Node, bool) {
	if x, ok := t.now[line]; ok {
		delete(t.now, line)
		n, _ = t.start(n, line)
		items := x.words()
		if s, ok := n.(*ir.Sequence); ok {
			return ir.NewSequence(append(items, s.Items...)), true
		}
		return ir.NewSequence(append(items, n)), true
	}
	all := func(from []ir.Node, at func(int) int) (out []ir.Node, changed bool) {
		out = from
		for i, x := range from {
			if len(t.now) == 0 {
				break
			}
			if y, ok := t.start(x, at(i)); ok {
				if !changed {
					out, changed = slices.Clone(from), true
				}
				out[i] = y
			}
		}
		return out, changed
	}
	switch n := n.(type) {
	case *ir.Sequence:
		if list, ok := all(n.Items, func(int) int { return line }); ok {
			return ir.NewSequence(list), true
		}
	case *ir.Parallel:
		if list, ok := all(n.Voices, func(i int) int { return t.branch(line, i) }); ok {
			return ir.NewParallel(list), true
		}
	case *ir.Tuplet:
		if y, ok := t.start(n.Child, line); ok {
			return ir.NewTuplet(n.Ratio, y), true
		}
	case *ir.Instance:
		if y, ok := t.start(n.Body, line); ok {
			x := *n
			x.Body = y
			return &x, true
		}
	case *ir.Repeat:
		if n.Times < 1 {
			break
		}
		if y, ok := t.start(n.Child, line); ok {
			return ir.NewSequence([]ir.Node{y, ir.NewRepeat(n.Times-1, n.Child)}), true
		}
	}
	return n, false
}

// reversedUnits is the same for notes that have no length yet, one unit after the other.
func reversedUnits(units []unit) []unit {
	t := newTurner()
	for _, u := range units {
		t.turn(u.build(u.long()), 0)
	}
	t.open()
	var out []unit
	for _, u := range units {
		was := maps.Clone(t.now)
		n := t.turn(u.build(u.long()), 0)
		if s, ok := n.(*ir.Sequence); ok && u.zero && len(s.Items) == 0 {
			continue // no word comes to this place
		}
		build, long := u.build, u.long()
		u.build = func(r timing.Rat) ir.Node { // equal uses share it
			if long != r {
				n, long = (&turner{maps.Clone(was), t.lines}).turn(build(r), 0), r
			}
			return n
		}
		out = append(out, u)
	}
	for _, word := range t.now[0].words() {
		for _, u := range units {
			if u.zero { // any of them, for its place in the text
				u.build = func(timing.Rat) ir.Node { return word }
				out = append(out, u)
				break
			}
		}
	}
	slices.Reverse(out)
	return out
}
