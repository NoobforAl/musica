package view

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/perform"
	"musicalang/internal/timing"
)

// same reports how two versions of the music differ, or nil.
func same(a, b *ir.Music) error {
	if len(a.Pieces) != len(b.Pieces) {
		return fmt.Errorf("a composition would be lost")
	}
	for i := range a.Pieces {
		x, y := describe(a.Pieces[i]), describe(b.Pieces[i])
		for k := range x {
			if k >= len(y) || x[k] != y[k] {
				return fmt.Errorf("the music of %s would change, so nothing was done. Please report this", strings.Trim(a.Pieces[i].Name, `"`))
			}
		}
		if len(x) != len(y) {
			return fmt.Errorf("the music of %s would change, so nothing was done. Please report this", strings.Trim(a.Pieces[i].Name, `"`))
		}
	}
	return nil
}

// describe lists everything about a piece that musicians would notice.
func describe(p *ir.Piece) []string {
	show := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			return err.Error()
		}
		return string(b)
	}
	out := []string{p.Name, p.Language, show(p.Credits), show(p.Timeline)}
	var players, allows []string
	for _, a := range p.Allows {
		allows = append(allows, show(a))
	}
	slices.Sort(allows)
	for _, x := range p.Players {
		if len(p.CellsOf(x.ID)) > 0 {
			players = append(players, x.ID)
		}
	}
	slices.Sort(players)
	out = append(append(out, allows...), players...)
	for _, id := range players {
		out = append(out, show(p.Player(id)))
		var notes, words []string
		p.Events(id, timing.Rat{}, p.End(), func(e ir.Event) bool {
			if e.Note == nil {
				return true
			}
			n := *e.Note
			n.Origin = ir.Origin{}
			s := fmt.Sprintf("%06d %s", p.At(e.At), show([]any{e.At, e.Length, e.Voice, n, e.Loud}))
			if e.Syllable != nil {
				s += show(e.Syllable)
			}
			notes = append(notes, s)
			return true
		})
		slices.Sort(notes)
		for _, c := range p.CellsOf(id) {
			for _, w := range c.Words {
				words = append(words, fmt.Sprintf("%06d verse %d %s", c.Measure, w.Verse, show(w.Syllables)))
			}
		}
		for _, w := range p.PedalWords(id) {
			words = append(words, fmt.Sprintf("%06d pedal %v %v", w.Measure, w.Into, w.Up))
		}
		slices.Sort(words)
		out = append(append(out, notes...), words...)
	}
	// How it sounds, which also covers cresc and dim.
	plan, err := perform.Piece(p)
	if err != nil {
		return append(out, err.Error())
	}
	var sound []string
	for _, n := range plan.Notes {
		sound = append(sound, fmt.Sprint(n.Start, n.Length, plan.Tracks[n.Track].Name, n.Key, n.Velocity, n.Text))
	}
	for _, t := range plan.Tracks {
		if slices.Contains(players, t.Name) {
			t.Bus = 0 // only a place in a list
			sound = append(sound, show(t), t.RoomName)
		}
	}
	for _, t := range plan.Buses {
		if slices.Contains(players, t.Name) {
			sound = append(sound, "bus "+show(t), t.RoomName)
		}
	}
	slices.Sort(sound)
	return append(out, sound...)
}
