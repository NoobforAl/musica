package web

import (
	"bytes"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/export/midi"
	"musicalang/internal/export/musicxml"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// most is how many pieces of one file are drawn.
const most = 12

// Wish is what someone wants to see and hear in the browser.
type Wish struct {
	Files map[string]string `json:"files"` // all texts, by name
	Name  string            `json:"name"`  // of the one that is open
	Piece string            `json:"piece"` // only this one; "" is main, or the first
}

// Piece is music that is ready for the browser. Times are in seconds.
type Piece struct {
	Mistakes bool     `json:"mistakes"` // the editor already shows them
	Problem  string   `json:"problem,omitempty"`
	Title    string   `json:"title"`
	Seconds  float64  `json:"seconds"`
	Pieces   []string `json:"pieces"` // to choose from
	Main     bool     `json:"main"`   // the file says how its pieces go together
	Chosen   string   `json:"chosen"`
	Sheets   []string `json:"sheets"` // MusicXML
	Tracks   []Track  `json:"tracks"`
	Notes    []Note   `json:"notes"`

	text  string
	file  string
	music *plan.Plan
}

// Track is a player, for the simple sounds of the browser.
type Track struct {
	Instrument string  `json:"instrument"`
	Program    int     `json:"program"` // of General MIDI, from 0
	Drums      bool    `json:"drums,omitempty"`
	Gain       float64 `json:"gain"`
	Pan        float64 `json:"pan"`
}

// Note is one key of a track.
type Note struct {
	At     float64 `json:"at"`
	Length float64 `json:"length"`
	Track  int     `json:"track"`
	Key    int     `json:"key"`
	Loud   float64 `json:"loud"` // from 0 to 1, with cresc and dim
}

// load gives the other texts to a piece. Nothing is read from a disk, because there is none.
func (w Wish) load(name string) (string, error) {
	if folder, ok := strings.CutSuffix(name, "/"); ok { // all files in it
		var names []string
		for other := range w.Files {
			if path.Dir(other) == path.Clean(folder) {
				names = append(names, path.Base(other))
			}
		}
		if slices.Sort(names); len(names) > 0 {
			return strings.Join(names, "\n"), nil
		}
		return "", fs.ErrNotExist
	}
	if text, ok := w.Files[path.Clean(name)]; ok {
		return text, nil
	}
	return "", fs.ErrNotExist
}

// New checks the text and prepares what is seen and heard.
func New(w Wish) *Piece {
	p := &Piece{Pieces: []string{}, Sheets: []string{}, Tracks: []Track{}, Notes: []Note{}, text: w.Files[w.Name], file: w.Name}
	c := studio.Compile(w.Name, p.text, w.load)
	if !c.Fine() {
		p.Mistakes = true
		return p
	}
	if err := p.fill(c, w.Piece); err != nil {
		p.Problem = diag.Clean(err.Error())
	}
	return p
}

func (p *Piece) fill(c *studio.Checked, wish string) (err error) {
	for _, x := range c.Music.Pieces {
		p.Pieces = append(p.Pieces, strings.Trim(x.Name, `"`))
	}
	p.Main = c.Music.Main != nil
	if slices.Contains(p.Pieces, wish) {
		p.Chosen = wish
	} else if !p.Main && len(p.Pieces) > 0 {
		p.Chosen = p.Pieces[0]
	}
	for i, name := range p.Pieces {
		if i >= most || p.Chosen != "" && name != p.Chosen {
			continue
		}
		xml, err := sheet(c.Music, name, musicxml.Options{Places: c.File.Source.Name})
		if err != nil {
			return err
		}
		p.Sheets = append(p.Sheets, xml)
	}
	if p.music, err = studio.Plan(c.Music, p.file, p.Chosen); err != nil {
		return err
	}
	p.Title, p.Seconds = p.music.Title, Round(p.music.Length.Seconds())
	fades := make([][][]plan.Point, len(p.music.Tracks))
	for i, t := range p.music.Tracks {
		t = p.music.Whole(t)
		fades[i] = t.Fades
		p.Tracks = append(p.Tracks, Track{Instrument: t.Instrument, Program: t.Program, Drums: t.Drums, Gain: t.Gain, Pan: t.Pan})
	}
	for _, n := range p.music.Notes {
		loud := float64(n.Velocity) / 127
		for _, f := range fades[n.Track] {
			loud *= plan.Value(f, n.Start, 1)
		}
		p.Notes = append(p.Notes, Note{At: Round(n.Start.Seconds()), Length: Round(n.Length.Seconds()), Track: n.Track, Key: n.Key, Loud: Round(loud)})
	}
	return nil
}

func sheet(music *ir.Music, name string, o musicxml.Options) (string, error) {
	piece, err := studio.Score(music, nil, name, nil)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	_, err = musicxml.Write(&b, piece, o)
	return b.String(), err
}

// Sounding tells which words and which notes of the drawn paper sound when.
func (p *Piece) Sounding(paper string) []Sounding {
	if p.music == nil {
		return []Sounding{}
	}
	out := Times(p.music, p.file, paper)
	at := units(p.text)
	for i := range out {
		out[i].From, out[i].To = at(out[i].From), at(out[i].To)
	}
	return out
}

// Export gives the music as a file for other programs: midi or musicxml.
func Export(w Wish, kind string) ([]byte, error) {
	c := studio.Compile(w.Name, w.Files[w.Name], w.load)
	if !c.Fine() {
		return nil, errors.New("there are mistakes in the music")
	}
	p := &Piece{file: w.Name}
	if err := p.fill(c, w.Piece); err != nil {
		return nil, err
	}
	if kind == "midi" {
		var b bytes.Buffer
		_, err := midi.Write(&b, p.music)
		return b.Bytes(), err
	}
	name := p.Chosen
	if name == "" && len(p.Pieces) > 0 {
		name = p.Pieces[0]
	}
	xml, err := sheet(c.Music, name, musicxml.Options{})
	return []byte(xml), err
}

// Word is a word with a colour.
type Word struct {
	From  int    `json:"from"`
	To    int    `json:"to"`
	Class string `json:"class"`
}

// Words are the words of a text that have a colour.
func Words(text string) []Word {
	out := []Word{}
	at := units(text)
	for _, t := range syntax.Lex(source.New("song.muse", text), &diag.List{}) {
		if class := Class(t); class != "" && t.Span.End <= len(text) && t.Span.Start < t.Span.End {
			out = append(out, Word{at(t.Span.Start), at(t.Span.End), class})
		}
	}
	return out
}

// units turns a place in a text from bytes, as in Go, into the units of a browser. Places that
// come in order are quick.
func units(text string) func(int) int {
	last, n := 0, 0
	return func(to int) int {
		to = min(to, len(text))
		if to < last {
			last, n = 0, 0
		}
		for last < to {
			r, size := utf8.DecodeRuneInString(text[last:])
			last += size
			if n++; r > 0xffff {
				n++
			}
		}
		return n
	}
}
