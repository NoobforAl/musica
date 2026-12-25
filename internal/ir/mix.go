package ir

import (
	"fmt"
	"math"
	"strings"

	"musicalang/internal/sound"
)

// Rooms are the names that room can have.
var Rooms = []string{"none", "small", "hall", "church"}

// LongestClip is how many seconds a sound file may last. The engine keeps it in memory.
const LongestClip = 20 * 60

// Sound is how a player or a piece sounds, apart from its loudness and side.
type Sound struct {
	Room   string   `json:"room,omitempty"`
	Echo   *float64 `json:"echo,omitempty"` // how much of the room; 1 is as usual, nil if not written
	Bass   float64  `json:"bass,omitempty"` // these three from -1 to 1; 0 changes nothing
	Middle float64  `json:"middle,omitempty"`
	Treble float64  `json:"treble,omitempty"`
	Even   float64  `json:"even,omitempty"` // 1 brings loud and soft notes closest together

	Effects []sound.Effect `json:"effects,omitempty"` // in the order in which they are used
}

// Designed reports whether a player sounds in a way that cannot be written on paper.
func (p *Piece) Designed() bool {
	for _, x := range p.Players {
		if len(x.Effects) > 0 {
			return true
		}
		if i := x.Plays(); i != nil {
			for _, part := range i.Parts() {
				if part.Synth != nil || part.Plugin != nil {
					return true
				}
			}
		}
	}
	return false
}

// Change is a volume or a pan from a place on.
type Change struct {
	Player string  `json:"player,omitempty"` // empty for everyone
	Word   string  `json:"word"`             // volume, pan, bass, middle, treble, even, room, or as EffectWord says
	From   float64 `json:"from"`             // volume from 0 to 1, pan from -1 to 1
	To     float64 `json:"to"`               // it changes evenly over Length, and stays there
	At     Rat     `json:"at"`
	Length Rat     `json:"length,omitzero"`
	Only   bool    `json:"only,omitempty"` // afterwards everything is as before
}

// EffectWord names a value of an effect of a player, such as effect 1 hertz.
func EffectWord(effect int, value string) string {
	return fmt.Sprintf("effect %d %s", effect+1, value)
}

// covers reports whether a change is what is heard at a place.
func (c *Change) covers(at Rat) bool {
	return !at.Less(c.At) && (!c.Only || at.Less(c.At.Add(c.Length)))
}

// value is what a change says at a place in it.
func (c *Change) value(at Rat) float64 {
	past := at.Sub(c.At)
	if c.From == c.To || !past.Less(c.Length) {
		return c.To
	}
	part := past.Div(c.Length)
	along := float64(part.Num()) / float64(part.Den())
	if strings.HasSuffix(c.Word, " hertz") {
		return c.From * math.Pow(c.To/c.From, along) // the same number of octaves in the same time
	}
	return c.From + (c.To-c.From)*along
}

// Mixed is the volume or pan of a player, or of everyone, at the start and at the end of a
// written measure. usual is what counts without any change. Changes begin and end with
// measures, so in between it moves evenly.
func (p *Piece) Mixed(word, player string, m Measure, usual float64) (from, to float64) {
	var now *Change
	for i := range p.Changes {
		c := &p.Changes[i]
		if c.Word != word || c.Player != player || !c.covers(m.Start) {
			continue
		}
		// The latest start wins, and a few measures win over what goes on.
		if now == nil || c.Only && !now.Only || c.Only == now.Only && !c.At.Less(now.At) {
			now = c
		}
	}
	if now == nil {
		return usual, usual
	}
	return now.value(m.Start), now.value(m.End())
}

// Changing reports whether a player, or everyone, has a change of volume or pan.
func (p *Piece) Changing(word, player string) bool {
	for _, c := range p.Changes {
		if c.Word == word && c.Player == player {
			return true
		}
	}
	return false
}
