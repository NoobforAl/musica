package analysis

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/theory"
)

// Options are what the user can choose.
type Options struct {
	Style   string             // from Styles; "" is general
	Weights map[string]float64 // by measurement, in place of those of the style
}

// Report is everything that Musica found out about a piece.
type Report struct {
	Piece    string     `json:"piece"`
	Style    string     `json:"style"`
	Key      Key        `json:"key"`
	Ratings  []Rating   `json:"ratings"`
	Findings []*Finding `json:"findings"`
	Tension  []Tension  `json:"tension"`
	Chords   []Chord    `json:"chords"`
	Cadences []Cadence  `json:"cadences"`
	Sections []Section  `json:"sections"`
	Phrases  int        `json:"phrases"`
	Players  []Player   `json:"players"`
	Limits   []string   `json:"limits,omitempty"` // what was not looked at
}

// Key is the key of the piece.
type Key struct {
	Name       string  `json:"name"`
	Written    bool    `json:"written"`
	Confidence float64 `json:"confidence"` // how clearly the notes show it, from 0 to 1
}

// Chord is a chord and where it begins.
type Chord struct {
	Name    string  `json:"name"`
	Measure int     `json:"measure"`
	Beat    string  `json:"beat"`
	Fits    float64 `json:"fits"` // the share of the sound that belongs to it
}

// Cadence is the end of a phrase.
type Cadence struct {
	Name    string `json:"name"`
	Measure int    `json:"measure"`
}

// Section is a part of the form.
type Section struct {
	Name    string `json:"name"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	Written bool   `json:"written"` // or suggested by Musica
}

// Player says what a line does in the piece.
type Player struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Notes int    `json:"notes"`
}

type analyzer struct {
	*score
	style  *style
	allows map[string]map[int]bool // measures by code
	found  []*Finding
	limits []string

	chords  []*chord
	chordAt []int // by slice
	outside map[foreign]int

	fits    []fitted
	home    theory.Key
	other   theory.Key // the written key, if the home key is another one
	regions []region
	keyOf   []theory.Key // by measure

	phrases []phrase
	ends    []cadence
	motifs  []*motif
	pulses  []pulse
	lengths float64

	looked   []look
	table    []float32
	tabled   int
	nearest  []float64
	passages []passage
	form     []stretch
	tension  []Tension
	count    counted
}

// ErrLarge is for music with more notes at the same time than Musica can compare.
var ErrLarge = errors.New("the piece has too many notes that sound together for the deep check")

// ErrStyle is for a style that does not exist.
var ErrStyle = errors.New("there is no such style")

// Piece judges a piece. It does not change it.
func Piece(ctx context.Context, p *ir.Piece, o Options) (*Report, error) {
	if o.Style == "" {
		o.Style = "general"
	}
	st := styles[o.Style]
	if st == nil {
		return nil, fmt.Errorf("%w: %q", ErrStyle, o.Style)
	}
	r := &Report{Piece: strings.Trim(p.Name, `"`), Style: o.Style, Findings: []*Finding{}, Tension: []Tension{}, Chords: []Chord{}, Cadences: []Cadence{}, Sections: []Section{}, Players: []Player{}}
	s, err := read(ctx, p)
	if err != nil {
		return nil, err
	}
	return judge(ctx, s, r, st, o)
}

func judge(ctx context.Context, s *score, r *Report, st *style, o Options) (*Report, error) {
	p := s.p
	a := &analyzer{score: s, style: st, allows: map[string]map[int]bool{}, outside: map[foreign]int{}}
	for _, x := range p.Allows {
		if a.allows[x.Code] == nil {
			a.allows[x.Code] = map[int]bool{}
		}
		a.allows[x.Code][x.Measure] = true
	}
	if len(a.bars) == 0 || len(a.slices) == 0 {
		for _, x := range Subjects {
			r.Ratings = append(r.Ratings, Rating{Subject: x, Why: "there is no music"})
		}
		return r, nil
	}
	if a.cut {
		a.limits = append(a.limits, fmt.Sprintf("Only the first %d notes were read.", maxNotes))
	}
	if err := a.findChords(ctx); err != nil {
		return nil, err
	}
	a.findKeys()
	a.rhythm()
	a.findPhrases()
	a.harmony()
	a.melodies()
	if err := a.findMotifs(ctx); err != nil {
		return nil, err
	}
	if err := a.structure(ctx); err != nil {
		return nil, err
	}
	a.findTension()
	a.tensions()
	a.strangers()
	r.Ratings = a.rate(o.Weights)
	a.fill(r)
	return r, ctx.Err()
}

func (a *analyzer) fill(r *Report) {
	r.Findings, r.Tension, r.Limits, r.Phrases = a.findings(), a.tension, a.limits, len(a.phrases)
	if a.bars[0].written || a.fits[0].fit > 0 {
		r.Key = Key{Name: a.home.String(), Written: a.bars[0].written}
	}
	for _, f := range a.fits {
		if r.Key.Name != "" && f.fit > 0 && f.Lowest() == a.home.Lowest() && f.Minor == a.home.Minor {
			r.Key.Confidence = round(f.sure)
		}
	}
	for _, c := range a.chords {
		b := &a.bars[a.slices[c.from].bar]
		r.Chords = append(r.Chords, Chord{c.name, b.Number, beatAt(b, a.times[c.from]), round(c.fits)})
	}
	for _, c := range a.ends {
		r.Cadences = append(r.Cadences, Cadence{c.name, a.bars[c.bar].Number})
	}
	for _, x := range a.form {
		r.Sections = append(r.Sections, Section{x.name, a.bars[x.from].Number, a.bars[x.to-1].Number, x.written})
	}
	for _, l := range a.lines {
		r.Players = append(r.Players, Player{l.name(), l.role.String(), len(l.events)})
	}
}
