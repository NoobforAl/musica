package sema

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/sound"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// The words for mixing: volume, pan, room, fade, bass, middle, treble and even.

// mostRoom is the most of the room that a player can have, in percent.
const mostRoom = 300

// shapeOf writes values as one letter each: w word, % percent, n number, s text.
func shapeOf(v []syntax.Token) string {
	var shape strings.Builder
	for _, t := range v {
		switch t.Kind {
		case syntax.Number:
			shape.WriteString("n")
		case syntax.Percent:
			shape.WriteString("%")
		case syntax.Word:
			shape.WriteString("w")
		case syntax.String:
			shape.WriteString("s")
		default:
			shape.WriteString("?")
		}
	}
	return shape.String()
}

// percent reads 40% as 0.4.
func percent(t syntax.Token, most float64) (float64, bool) {
	n, err := strconv.ParseFloat(t.Text, 64)
	return n / 100, err == nil && n >= 0 && n <= most
}

// side reads left 30%, right or center.
func side(v []syntax.Token) (float64, bool) {
	amount, ok := 0.5, true // just "left"
	switch shapeOf(v) {
	case "w":
	case "w%":
		amount, ok = percent(v[1], 100)
	default:
		return 0, false
	}
	switch v[0].Text {
	case "left":
		return -amount, ok
	case "right":
		return amount, ok
	}
	return 0, v[0].Is("center") && len(v) == 1
}

// soundOf reads room, bass, middle, treble or even. It reports false if the values do not fit.
func soundOf(word string, v []syntax.Token, to *ir.Sound) (ok bool) {
	shape := shapeOf(v)
	switch word {
	case "room":
		if strings.HasPrefix(shape, "w") {
			if !slices.Contains(ir.Rooms, v[0].Text) {
				return false
			}
			to.Room, v = v[0].Text, v[1:]
			if len(v) == 0 {
				return true
			}
		}
		if shapeOf(v) != "%" {
			return false
		}
		var echo float64
		echo, ok = percent(v[0], mostRoom)
		to.Echo = &echo
	case "even":
		if shape == "%" {
			to.Even, ok = percent(v[0], 100)
		}
	default:
		if shape != "w%" || !v[0].Is("up") && !v[0].Is("down") {
			return false
		}
		var amount float64
		amount, ok = percent(v[1], 100)
		if v[0].Is("down") {
			amount = -amount
		}
		*map[string]*float64{"bass": &to.Bass, "middle": &to.Middle, "treble": &to.Treble}[word] = amount
	}
	return ok
}

// setup reads how a player sounds.
func (b *builder) setup(u *syntax.Use) (out ir.Sound) {
	seen := map[string]source.Span{}
	b.volumeOf(u)
	for _, x := range u.Setup.Sound {
		x = b.withNumbers(b.s, x)
		word := x.Name.Text
		if old := seen[word]; old.End > 0 {
			b.fail(x.Name.Span, "E214", word+" is written twice.", "Keep one of them.").Mark("the second").See(b.s.file, old, "the first")
			continue
		}
		seen[word] = x.Name.Span
		if word == "effects" {
			out.Effects = sound.ReadEffects(x, sound.Fail(b.fail))
			continue
		}
		if !soundOf(word, x.Values, &out) {
			b.fail(x.Name.Span, "E109", word+" needs "+examples[word][0]+".", "Write "+examples[word][1])
		}
	}
	return out
}

// volumeOf is the volume of a player as a percentage, or empty.
func (b *builder) volumeOf(u *syntax.Use) string {
	of := u.Setup.VolumeOf
	if of.Name.Text == "" {
		return u.Setup.Volume
	}
	toks := []syntax.Token{{Kind: syntax.Word, Text: of.Name.Text, Span: of.Name.Span}}
	if of.From.Text != "" {
		toks = append([]syntax.Token{{Kind: syntax.Prefix, Text: of.From.Text, Span: of.From.Span}}, toks...)
	}
	v := b.numbers(b.s, toks)
	if shapeOf(v) != "%" {
		b.fail(of.Name.Span, "E109", "volume needs a percentage.", "Write volume 80%")
		return ""
	}
	return v[0].Text
}

// fadeOf reads in 3 seconds or out 5 seconds.
func fadeOf(v []syntax.Token, in, out *timing.Rat) bool {
	if shapeOf(v) != "wnw" {
		return false
	}
	t, ok := timeOf(v[1:])
	switch v[0].Text {
	case "in":
		*in = t
	case "out":
		*out = t
	default:
		return false
	}
	return ok
}

// roomAndFade reads what a composition and main have in common.
func (c *compiler) roomAndFade(s *scope, x *syntax.Setting, room *string, in, out *timing.Rat) {
	ok := false
	if x.Word == "fade" {
		ok = fadeOf(c.numbers(s, x.Values), in, out)
	} else if shapeOf(x.Values) == "w" && slices.Contains(ir.Rooms, x.Values[0].Text) {
		*room, ok = x.Values[0].Text, true
	}
	if !ok {
		what := examples[x.Word]
		if x.Word == "room" {
			what = [2]string{"none, small, hall or church", "room hall"}
		}
		s.fail(c, x.Span, "E109", x.Word+" needs "+what[0]+".", "Write "+what[1])
	}
}

// changeAt is a change of volume or pan before its measures have a final position.
type changeAt struct {
	ir.Change
	from, to int // measures
}

// change reads volume or pan in a composition. With only, it counts for these measures alone,
// unless it is gradual.
func (b *builder) change(s *syntax.Setting, from, to int, only bool) {
	x := changeAt{ir.Change{Word: s.Word}, from, to}
	if s.Player.Text != "" {
		p := b.resolve(s.Player)
		if p == nil {
			return
		}
		x.Player = p.ID
	} else if s.Word == "pan" {
		b.fail(s.Span, "E404", "Who moves to another side?", "Start the line with a player, such as vi. pan left 30%")
		return
	}
	read := func(v []syntax.Token) (float64, bool) {
		if s.Word == "pan" {
			return side(v)
		}
		if shapeOf(v) != "%" {
			return 0, false
		}
		return percent(v[0], 100)
	}
	v, ok := b.numbers(b.s, s.Values), false
	if i := slices.IndexFunc(v, func(t syntax.Token) bool { return t.Is("to") }); i >= 0 {
		if x.From, ok = read(v[:i]); ok {
			x.To, ok = read(v[i+1:])
		}
		only = only && x.From == x.To
	} else {
		x.From, ok = read(v)
		x.To = x.From
	}
	if !ok {
		gradual := "volume 100% to 40%"
		if s.Word == "pan" {
			gradual = "pan left 50% to right 50%"
		}
		b.fail(s.Span, "E109", s.Word+" needs "+examples[s.Word][0]+".", fmt.Sprintf("Write %s, or for a gradual change %s", examples[s.Word][1], gradual))
		return
	}
	x.Only = only
	b.changes = append(b.changes, x)
}

// changeSound reads what becomes of an effect, or of bass, middle, treble, even or room, such
// as pad. lowpass 300 Hz to 4000 Hz.
func (b *builder) changeSound(s *syntax.Setting, from, to int, only bool) {
	p := b.resolve(s.Player)
	if p == nil {
		return
	}
	x := changeAt{ir.Change{Player: p.ID, Word: s.Word}, from, to}
	ok := false
	s = &syntax.Setting{Span: s.Span, Player: s.Player, Word: s.Word, At: s.At, Values: b.numbers(b.s, s.Values)}
	switch s.Word {
	case "bass", "middle", "treble", "even", "room":
		parts := [][]syntax.Token{s.Values}
		if i := slices.IndexFunc(s.Values, func(t syntax.Token) bool { return t.Is("to") }); i >= 0 {
			parts = [][]syntax.Token{s.Values[:i], s.Values[i+1:]}
		}
		values := []*float64{&x.From, &x.To}
		for i, part := range parts {
			var is ir.Sound
			if ok = soundOf(s.Word, part, &is) && is.Room == ""; !ok {
				break
			}
			*values[i] = map[string]float64{"bass": is.Bass, "middle": is.Middle, "treble": is.Treble, "even": is.Even}[s.Word]
			if is.Echo != nil {
				*values[i] = *is.Echo
			}
		}
		if len(parts) == 1 {
			x.To = x.From
		}
		if !ok {
			example := map[string]string{"even": "even 0% to 40%", "room": "room 50% to 200%"}[s.Word]
			if example == "" {
				example = s.Word + " down 30% to up 20%"
			}
			b.fail(s.At, "E109", s.Word+" needs a percentage.", "Write "+example)
			return
		}
	default:
		i := sound.Find(p.Effects, s.Word)
		if i == -2 {
			b.fail(s.At, "E222", fmt.Sprintf("%s has more than one %s.", p.ID, s.Word), fmt.Sprintf("Give one a name: %s … as sweep. Then write %s. sweep", s.Word, p.ID))
			return
		}
		if i < 0 {
			known := map[string]bool{"bass": true, "middle": true, "treble": true, "even": true, "room": true, "volume": true, "pan": true}
			for _, e := range p.Effects {
				known[e.Kind], known[e.Name] = true, true
			}
			delete(known, "")
			help := "Write it where the player is made: use " + p.Instrument + " as " + p.ID + " { effects { lowpass 300 Hz } }"
			if c := syntax.Closest(s.Word, known); c != "" {
				help = "Did you mean " + c + "?"
			}
			b.fail(s.At, "E222", fmt.Sprintf("%s has no effect called %s.", p.ID, s.Word), help)
			return
		}
		var value string
		own := syntax.Property{Name: syntax.Name{Text: s.Word, Span: s.At}, Values: s.Values}
		if plugin := p.Effects[i].Plugin; plugin != nil {
			value, x.From, x.To, ok = sound.ReadSetting(own, plugin, sound.Fail(b.fail))
		} else {
			value, x.From, x.To, ok = sound.ReadChange(own, p.Effects[i].Kind, sound.Fail(b.fail))
		}
		if !ok {
			return
		}
		x.Word = ir.EffectWord(i, value)
	}
	x.Only = only && x.From == x.To
	b.changes = append(b.changes, x)
}

// placeChanges gives the changes their positions, when all measures are known.
func (b *builder) placeChanges(start func(int) timing.Rat) {
	for _, x := range b.changes {
		x.At = start(x.from)
		if x.Only || x.From != x.To {
			x.Length = start(x.to).Sub(x.At)
			if x.Length.Sign() <= 0 {
				continue // after the last measure
			}
		}
		b.p.Changes = append(b.p.Changes, x.Change)
	}
}
