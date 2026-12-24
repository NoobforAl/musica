package view

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// maker writes random pieces that use everything a composition can hold.
type maker struct {
	*rand.Rand
	out     strings.Builder
	measure int
	depth   int
	comment int
}

func (m *maker) one(of ...string) string { return of[m.IntN(len(of))] }
func (m *maker) chance(percent int) bool { return m.IntN(100) < percent }

func (m *maker) line(format string, args ...any) {
	m.out.WriteString(strings.Repeat("    ", m.depth))
	fmt.Fprintf(&m.out, format, args...)
	if m.chance(8) {
		m.comment++
		fmt.Fprintf(&m.out, " // side %d", m.comment)
	}
	m.out.WriteString("\n")
	if m.chance(6) {
		m.comment++
		fmt.Fprintf(&m.out, "// own %d\n", m.comment)
	}
}

func (m *maker) note() string { return m.one("C", "D", "E", "F", "G", "A") + m.one("3", "4", "5") }

// notes fills a measure of 3/4 or, with short, two quarters of it.
func (m *maker) notes(name string, short bool) string {
	a := m.note()
	full := []string{
		a + " " + m.note() + " " + m.note(), a + " half " + m.note() + " quarter", a + " half. " + m.one("accent", "with pp", "trill"),
		"{ " + a + " " + m.note() + " } half " + m.note() + " quarter", "chord " + a + " G5 half rest quarter", "Turn(" + a + ")", "Turn(" + a + ") up P5", a + " x3 each quarter staccato",
		m.one("mp ", "ff ", "cresc ") + a + " half " + m.one("p ", "dim ") + m.note() + " quarter", "repeat 3 { " + a + " eighth rest eighth }", a + " eighth x6", "{ " + a + "\n" + m.note() + " } half. ",
	}
	if short {
		full = []string{a + " half", a + " quarter " + m.note() + " quarter", "rest half", "{ " + a + " " + m.note() + " " + m.note() + " } half"}
	}
	s := full[m.IntN(len(full))]
	if name != "" {
		s = name + "." + m.one("", " ", "  ") + s
	}
	return s
}

// lines writes what one player does in a measure.
func (m *maker) lines(name string) {
	dot := ""
	if name != "" {
		dot = name + "."
	}
	switch m.IntN(8) {
	case 0:
		m.line("%s", m.notes(name, false))
		m.line("also %s", m.notes(name, false))
	case 1:
		m.line("%s", m.notes(name, true))
		m.line("then %s %s quarter", dot, m.note())
	case 2:
		m.line("%s C4 D4 E4", dot)
		m.line("sings \"%s\"", m.one("one two three", "a- le- ve", "o _ _", "one _ two"))
		if m.chance(30) {
			m.line("sings verse 2 \"four five six\"")
		}
	default:
		m.line("%s", m.notes(name, false))
	}
}

var names = []string{"vi", "vc", "ob"}

func (m *maker) shared() {
	switch m.IntN(13) {
	case 8:
		m.line("at measure %d %s", m.measure+1, m.one("volume 50%", "vi. volume 40% to 80%", "vc. pan left 20%"))
	case 9:
		m.line("at measure %d to %d %s", m.measure+1, m.measure+2, m.one("volume 50%", "vi. volume 40% to 80%", "vc. pan left 20%"))
	case 10:
		m.line("%s", m.one("volume 70%", "vi. volume 60%", "vc. pan right 30%"))
	case 6:
		m.line("at measure %d %s", m.measure+1, m.one("p", "vi. ff", "mf"))
	case 7:
		m.line("at measure %d to %d %s", m.measure+1, m.measure+2, m.one("p", "vi. ff", "mf", "vc. pp"))
	case 0:
		m.line("%s", m.one("p", "ff", "mf"))
	case 1:
		m.line("%s. %s", names[m.IntN(3)], m.one("p", "ff", "mf"))
	case 2:
		m.line("tempo %d", 60+m.IntN(80))
	case 3:
		m.line("tempo 60 to 90")
	case 4:
		m.line("key %s", m.one("D major", "F minor"))
	case 5:
		m.line("allow P101 \"because %d\"", m.IntN(5))
	}
}

func (m *maker) byMeasure() {
	for range 1 + m.IntN(3) {
		if m.chance(30) {
			m.shared()
		}
		m.measure++
		if m.chance(8) {
			m.measure++ // silence
		}
		m.line("measure %d {", m.measure)
		m.depth++
		if m.chance(20) {
			m.line("%s", m.one("pp", "f"))
		}
		if m.chance(15) {
			m.line("%s. %s", names[m.IntN(3)], m.one("pp", "f"))
		}
		for _, n := range names {
			if m.chance(70) {
				m.lines(n)
			}
		}
		m.depth--
		m.line("}")
	}
}

func (m *maker) byPart() {
	first, most := m.measure, m.measure
	if m.chance(30) {
		m.shared()
	}
	for _, n := range names {
		if m.chance(20) {
			continue
		}
		m.line("part %s {", n)
		m.depth++
		at := first
		for range 1 + m.IntN(3) {
			switch m.IntN(8) {
			case 0:
				m.line("%s", m.one("p", "ff"))
			case 1:
				m.line("allow P202 \"yes %d\"", m.IntN(5))
			}
			switch m.IntN(6) {
			case 0: // without a measure
				m.line("%s quarter %s half", m.note(), m.note())
				at++
			case 1: // two lines over a measure
				m.line("%s quarter %s quarter %s quarter %s quarter %s half", m.note(), m.note(), m.note(), m.note(), m.note())
				at += 2
			case 2:
				m.line("%s %s %s %s %s %s each quarter", m.note(), m.note(), m.note(), m.note(), m.note(), m.note())
				at += 2
			case 3:
				m.line("repeat 2 {")
				m.depth++
				m.line("measure {")
				m.depth++
				m.lines("")
				m.depth--
				m.line("}")
				m.depth--
				m.line("}")
				at += 2
			default:
				at++
				m.line("measure %d {", at)
				m.depth++
				m.lines("")
				m.depth--
				m.line("}")
			}
		}
		m.depth--
		m.line("}")
		most = max(most, at)
	}
	m.measure = most
}

func (m *maker) music() {
	switch m.IntN(5) {
	case 0, 1:
		m.byMeasure()
	case 2, 3:
		m.byPart()
	default: // both
		m.byPart()
		m.measure++ // parts and measures would overlap otherwise
		m.byMeasure()
	}
}

func (m *maker) blocks() {
	for i := range 1 + m.IntN(3) {
		switch m.IntN(3) {
		case 0:
			m.line("section S%d%d {", m.measure, i)
			m.depth++
			m.music()
			m.depth--
			m.line("}")
		case 1:
			m.line("repeat 3 {")
			m.depth++
			m.music()
			if m.chance(50) {
				for n := range 2 {
					m.line("ending %d {", n+1)
					m.depth++
					m.music()
					m.depth--
					m.line("}")
				}
			}
			m.depth--
			m.line("}")
		default:
			m.byMeasure()
		}
	}
}

func random(seed uint64) string {
	m := &maker{Rand: rand.New(rand.NewPCG(seed, 1)), depth: 1}
	m.out.WriteString("use Violin as vi\nuse Cello as vc\nuse Oboe as ob\npattern Turn(root) { root quarter  root + 2 quarter  root quarter }\ncomposition Test {\n    meter 3/4\n")
	m.blocks()
	m.out.WriteString("}\n")
	return m.out.String()
}

func TestRandomPieces(t *testing.T) {
	turned, count := 0, 600
	if testing.Short() {
		count = 100
	}
	for seed := range uint64(count) {
		text := random(seed)
		_, err := Turn("x.muse", text, nil, Options{ByPart: true})
		if err != nil && err.Error() == "the file has mistakes" {
			continue
		}
		turned++
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			round(t, "x.muse", text)
		})
	}
	t.Log("turned", turned, "of", count)
	if turned < count/2 {
		t.Error("too few pieces were tried")
	}
}
