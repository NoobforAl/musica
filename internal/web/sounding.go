package web

import (
	"math"
	"regexp"
	"slices"
	"strconv"

	"musicalang/internal/plan"
)

// Sounding is one note: when it sounds, its place in the text, and its notes on the paper.
type Sounding struct {
	At    float64  `json:"at"`
	Until float64  `json:"until"`
	From  int      `json:"from"`
	To    int      `json:"to"`
	Paper []string `json:"paper,omitempty"`
	Keys  []int    `json:"keys,omitempty"` // of a piano; only on the front page
}

// Round leaves thousandths of a second.
func Round(s float64) float64 { return math.Round(s*1000) / 1000 }

// Printed is the name of a note on the paper.
var Printed = regexp.MustCompile(`id="(m(\d+)-(\d+)-(\d+)-\d+)"`)

// Times tells when each note sounds, and which printed notes belong to it.
func Times(music *plan.Plan, file, paper string) (out []Sounding) {
	type place struct{ from, to, measure int }
	onPaper := map[place][]string{}
	for _, m := range Printed.FindAllStringSubmatch(paper, -1) {
		from, _ := strconv.Atoi(m[2])
		to, _ := strconv.Atoi(m[3])
		measure, _ := strconv.Atoi(m[4])
		at := place{from, to, measure}
		onPaper[at] = append(onPaper[at], m[1])
	}
	// The same place in the text can sound several times in a measure, as in a pattern. If it is
	// printed as often, the first sound belongs to the first printed note, and so on.
	type visit struct {
		place
		played int // which played measure, because a repeat comes back to the same paper
	}
	starts := map[visit][]float64{}
	visits := make([]visit, len(music.Notes))
	for i, n := range music.Notes {
		v := visit{place: place{n.Span.Start, n.Span.End, 0}, played: -1}
		for k, m := range music.Measures {
			if m.Start <= n.Start {
				v.measure, v.played = m.Number, k
			}
		}
		visits[i] = v
		if at := n.Start.Seconds(); n.File == file && !slices.Contains(starts[v], at) {
			starts[v] = append(starts[v], at)
		}
	}
	for i, n := range music.Notes {
		if n.File != file {
			continue
		}
		at, v := n.Start.Seconds(), visits[i]
		ids := onPaper[v.place]
		if all := starts[v]; len(all) > 1 && len(ids)%len(all) == 0 {
			each, k := len(ids)/len(all), slices.Index(all, at)
			ids = ids[k*each : (k+1)*each]
		}
		s := Sounding{At: Round(at), Until: Round((n.Start + n.Keyed).Seconds()), From: n.Span.Start, To: n.Span.End, Paper: ids}
		if !slices.ContainsFunc(out, func(o Sounding) bool { return o.At == s.At && o.From == s.From && o.Until == s.Until }) {
			out = append(out, s)
		}
	}
	return out
}
