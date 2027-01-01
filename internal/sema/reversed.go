package sema

import (
	"maps"
	"slices"

	"musicalang/internal/ir"
	"musicalang/internal/timing"
)

// before is what the music so far says about the next note of a line. In reversed music that
// note comes first, so it takes the tie and the legato. The loudness word stands where the next
// one was, so that it still covers the same notes.
type before struct {
	word        string
	tie, legato bool
}

// turner reads music forwards and builds it backwards, line by line.
type turner struct{ now map[int]before }

// reversed turns music around. Lengths and marks stay with their notes. A tie or legato that
// leads out of the music goes to the last note, so turning it twice changes nothing.
func reversed(n ir.Node) ir.Node {
	if n.Count() > maxNotes {
		return n // copying would take too long, and using it is an error in any case
	}
	t := &turner{now: map[int]before{}}
	t.turn(n, 0)
	t.open()
	out := t.turn(n, 0)
	for _, line := range slices.Sorted(maps.Keys(t.now)) {
		if word := t.now[line].word; word != "" {
			out, _ = start(out, 0, line, word)
		}
	}
	return out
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

// open keeps what the last notes say, for the first ones.
func (t *turner) open() {
	for line, x := range t.now {
		x.word = ""
		t.now[line] = x
	}
}

// branch numbers the lines of a pattern. The first goes on with the line around it.
func branch(line, i int) int {
	if i == 0 {
		return line
	}
	return line*64 + i
}

func (t *turner) turn(n ir.Node, line int) ir.Node {
	switch n := n.(type) {
	case *ir.Note:
		was, legato := t.now[line], slices.Contains(n.Marks, "legato")
		t.now[line] = before{was.word, n.Tie, legato}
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
		t.now[line] = before{n.Word, was.tie, was.legato}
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
			out[i] = t.turn(x, branch(line, i))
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

// start puts a loudness word where a line begins. now is the line that n stands in.
func start(n ir.Node, now, line int, word string) (ir.Node, bool) {
	if now == line {
		items := []ir.Node{turnedWord(word)}
		if s, ok := n.(*ir.Sequence); ok {
			return ir.NewSequence(append(items, s.Items...)), true
		}
		return ir.NewSequence(append(items, n)), true
	}
	try := func(list []ir.Node, at func(int) int) ([]ir.Node, bool) {
		for i, x := range list {
			if y, ok := start(x, at(i), line, word); ok {
				list = slices.Clone(list)
				list[i] = y
				return list, true
			}
		}
		return nil, false
	}
	switch n := n.(type) {
	case *ir.Sequence:
		if list, ok := try(n.Items, func(int) int { return now }); ok {
			return ir.NewSequence(list), true
		}
	case *ir.Parallel:
		if list, ok := try(n.Voices, func(i int) int { return branch(now, i) }); ok {
			return ir.NewParallel(list), true
		}
	case *ir.Tuplet:
		if y, ok := start(n.Child, now, line, word); ok {
			return ir.NewTuplet(n.Ratio, y), true
		}
	case *ir.Instance:
		if y, ok := start(n.Body, now, line, word); ok {
			x := *n
			x.Body = y
			return &x, true
		}
	case *ir.Repeat:
		if y, ok := start(n.Child, now, line, word); ok && n.Times > 0 {
			return ir.NewSequence([]ir.Node{y, ir.NewRepeat(n.Times-1, n.Child)}), true
		}
	}
	return n, false
}

// reversedUnits is the same for notes that have no length yet, one unit after the other.
func reversedUnits(units []unit) []unit {
	t := &turner{now: map[int]before{}}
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
		if !maps.Equal(was, map[int]before{}) {
			build := u.build
			u.build = func(r timing.Rat) ir.Node { return (&turner{now: maps.Clone(was)}).turn(build(r), 0) }
		}
		out = append(out, u)
	}
	if word := t.now[0].word; word != "" {
		for _, u := range units {
			if u.zero { // any of them, for its place in the text
				u.build = func(timing.Rat) ir.Node { return turnedWord(word) }
				out = append(out, u)
				break
			}
		}
	}
	slices.Reverse(out)
	return out
}
