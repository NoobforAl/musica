package perform

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

var update = flag.Bool("update", false, "store the results of the hard pieces")

func hard(t *testing.T, name string) *plan.Plan {
	t.Helper()
	text, err := os.ReadFile("../../examples/" + name + ".muse")
	if err != nil {
		t.Fatal(err)
	}
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, string(text)), diags), nil, diags)
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted())
	}
	p, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The time, key and strength of every note. The other stored results do not tell how each line
// sounds.
func TestHardPieces(t *testing.T) {
	for _, name := range []string{"19-hard-nocturne", "20-hard-meters", "21-hard-voices"} {
		var b strings.Builder
		for _, n := range hard(t, name).Notes {
			fmt.Fprintf(&b, "%.4f-%.4f key %d strength %d, line %d\n", n.Start.Seconds(), (n.Start + n.Length).Seconds(), n.Key, n.Velocity, n.Line)
		}
		file := "../../testdata/golden/" + name + ".plan.txt"
		if *update {
			if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if b.String() != string(want) {
			t.Errorf("%s changed. If that is right, run: go test ./internal/perform -update", name)
		}
	}
}

// The melody of the nocturne is louder than the left hand, and it slows down in each of its last
// three measures.
func TestHardNocturne(t *testing.T) {
	p := hard(t, "19-hard-nocturne")
	for _, m := range p.Measures[1:6] {
		right, left := 127, 0
		for _, n := range p.Notes {
			if n.Start < m.Start || n.At.Cmp(m.At) < 0 || n.At.Cmp(m.At.Add(m.Meter.Length())) >= 0 {
				continue
			}
			if n.Key >= 68 {
				right = min(right, n.Velocity)
			} else if n.Key <= 57 {
				left = max(left, n.Velocity)
			}
		}
		if right != 92 || left != 48 {
			t.Errorf("measure %d: the right hand %d, the left %d", m.Number, right, left)
		}
	}
	long := func(i int) float64 { return (p.Measures[i+1].Start - p.Measures[i].Start).Seconds() }
	if !(long(8) == long(9) && long(9) < long(10) && long(10) < long(11)) {
		t.Errorf("measures 8 to 11 last %.3f, %.3f, %.3f and %.3f s", long(8), long(9), long(10), long(11))
	}
}
