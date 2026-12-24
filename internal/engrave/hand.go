package engrave

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The shapes in a picture from Verovio. A space between two staff lines is 180 units.
var (
	straight = regexp.MustCompile(`<path d="M(-?\d+) (-?\d+) L(-?\d+) (-?\d+)" stroke-width="(\d+)"`)
	corners  = regexp.MustCompile(`<polygon points="([-\d, ]+)"`)
	sign     = regexp.MustCompile(`href="#(E[0-9A-F]{3}-[^"]*)" transform="translate\((-?\d+), (-?\d+)\) scale\((-?[\d.]+), (-?[\d.]+)\)"`)
)

// hand is a source of small mistakes, as a hand makes them. The same shape always gets the
// same ones, so the page does not tremble while someone types.
type hand uint64

func newHand(shape string) *hand {
	f := fnv.New64a()
	_, _ = f.Write([]byte(shape))
	h := hand(f.Sum64() | 1)
	return &h
}

// off gives a number from -most to most.
func (h *hand) off(most float64) float64 {
	*h ^= *h << 13
	*h ^= *h >> 7
	*h ^= *h << 17
	return most * (float64(*h>>11)/(1<<52) - 1)
}

func value(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64) // the pattern only matches numbers
	return v
}

// byHand redraws a picture as if someone wrote it with a pen: lines are not quite straight,
// and no two notes are the same.
func byHand(svg string) string {
	svg = closeDots(svg)
	svg = replace(straight, svg, func(m []string) string {
		h := newHand(m[0])
		x1, y1, x2, y2, wide := value(m[1]), value(m[2]), value(m[3]), value(m[4]), value(m[5])
		long := math.Hypot(x2-x1, y2-y1)
		if long == 0 || wide > 60 { // a dot, or the thick line at the end
			return m[0]
		}
		// Across the line, in parts about as long as a hand draws in one move.
		dx, dy := -(y2-y1)/long, (x2-x1)/long
		parts := int(max(1, math.Round(long/900)))
		shake := min(17, 7+long/250)
		var d strings.Builder
		last := h.off(shake / 2)
		fmt.Fprintf(&d, "M%.0f %.0f", x1+dx*last, y1+dy*last)
		for i := 1; i <= parts; i++ {
			at := func(t, away float64) (float64, float64) {
				t = (float64(i-1) + t) / float64(parts)
				return x1 + (x2-x1)*t + dx*away, y1 + (y2-y1)*t + dy*away
			}
			next := h.off(shake / 2)
			ax, ay := at(0.5, (last+next)/2+h.off(shake))
			bx, by := at(1, next)
			fmt.Fprintf(&d, " Q%.0f %.0f %.0f %.0f", ax, ay, bx, by)
			last = next
		}
		return fmt.Sprintf(`<path fill="none" stroke-linecap="round" d="%s" stroke-width="%.0f"`, d.String(), wide*(1.1+h.off(0.25)))
	})
	svg = replace(corners, svg, func(m []string) string {
		h := newHand(m[0])
		var out []string
		for p := range strings.FieldsSeq(m[1]) {
			x, y, _ := strings.Cut(p, ",")
			out = append(out, fmt.Sprintf("%.0f,%.0f", value(x)+h.off(9), value(y)+h.off(20)))
		}
		return `<polygon stroke-linejoin="round" points="` + strings.Join(out, " ") + `"`
	})
	return replace(sign, svg, func(m []string) string {
		h := newHand(m[0])
		size := 1 + h.off(0.06)
		return fmt.Sprintf(`href="#%s" transform="translate(%.0f, %.0f) rotate(%.1f) scale(%.3f, %.3f)"`,
			m[1], value(m[2])+h.off(8), value(m[3])+h.off(11), h.off(6), value(m[4])*size, value(m[5])*size)
	})
}

func replace(form *regexp.Regexp, text string, with func([]string) string) string {
	var b strings.Builder
	last := 0
	for _, at := range form.FindAllStringSubmatchIndex(text, -1) {
		m := make([]string, len(at)/2)
		for i := range m {
			m[i] = text[at[2*i]:at[2*i+1]]
		}
		b.WriteString(text[last:at[0]])
		b.WriteString(with(m))
		last = at[1]
	}
	b.WriteString(text[last:])
	return b.String()
}
