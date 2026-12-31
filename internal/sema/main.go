package sema

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/sound"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// mainReader reads the main block.
type mainReader struct {
	*compiler
	s     *scope
	comps map[string]*syntax.Composition
	music *ir.Music
	on    map[string]string // the instrument each piece was compiled with, if main chose it
	m     *ir.Main
	made  map[[2]string]*ir.Piece // by name and instrument
	spans map[*ir.Play]source.Span
}

func (r *mainReader) fail(at source.Span, code, message, help string) *diag.Diagnostic {
	return r.s.fail(r.compiler, at, code, message, help)
}

// chosen finds the instruments that main gives to pieces that do not name their own.
func chosen(x *syntax.Main, comps map[string]*syntax.Composition) map[string]string {
	on := map[string]string{}
	for _, p := range x.Plays {
		if c := comps[p.Target.Text]; c != nil && p.On.Text != "" && on[p.Target.Text] == "" && !namesInstrument(c) {
			on[p.Target.Text] = p.On.Text
		}
	}
	return on
}

func namesInstrument(c *syntax.Composition) bool {
	for _, s := range c.Body {
		if x, ok := s.(*syntax.Setting); ok && x.Word == "instrument" {
			return true
		}
	}
	return false
}

func (r *mainReader) read(x *syntax.Main) {
	before := r.diags.Errors()
	r.m = &ir.Main{Plays: []*ir.Play{}}
	r.settings(x)
	if len(x.Plays) > ir.MaxPlays {
		r.fail(x.Plays[ir.MaxPlays].Span, "E802", "main plays too many pieces.", fmt.Sprintf("Musica allows %d. Use repeat to play one several times.", ir.MaxPlays))
		return
	}
	for _, p := range x.Plays {
		r.play(p)
	}
	if t := r.m.Tempo; t != nil && t.From.Cmp(t.To) != 0 {
		// A change of tempo takes the first measure, as in a composition.
		t.Length = timing.R(1, 1)
		if r.m.Meter != nil {
			t.Length = r.m.Meter.Length()
		} else if len(r.m.Plays) > 0 && r.m.Plays[0].Piece != nil && len(r.m.Plays[0].Piece.Timeline.Measures) > 0 {
			t.Length = r.m.Plays[0].Piece.Timeline.Measures[0].Length
		}
	}
	if len(x.Plays) == 0 {
		r.fail(x.Span, "E109", "main plays nothing.", "Write play and the name of a composition, such as play Melody.")
	}
	for i, p := range x.Plays {
		if i < len(r.m.Plays) {
			r.after(i, p)
		}
	}
	if r.diags.Errors() > before {
		return
	}
	defer func() {
		if e := recover(); e != nil {
			if _, ok := e.(timing.Overflow); !ok {
				panic(e)
			}
			r.fail(x.Span, "E801", "The lengths here are too complicated to calculate exactly.", "Use simpler numbers in main.")
		}
	}()
	if r.broken() {
		return // main cannot be judged before its pieces are right
	}
	layout, problem := r.m.Layout()
	if problem != nil {
		r.fail(r.spans[problem.Play], problem.Code, problem.Message, problem.Help)
		return
	}
	for _, p := range layout.Plays {
		t := p.Piece.Timeline.Tempos
		if r.m.Tempo != nil && p.Own == nil && !p.OwnTempo && (len(t) > 1 || len(t) == 1 && t[0].From.Cmp(t[0].To) != 0) {
			r.report(diag.Info, r.s.file, r.spans[p.Play], "I102", p.Name+" follows the tempo of main, so its own tempo changes are not heard.", "To keep them, write own tempo in play "+p.Name+" { }.")
		}
	}
	r.music.Main = r.m
}

// broken reports whether there is any mistake in the file.
func (r *mainReader) broken() bool { return r.diags.Errors() > 0 }

// failHere reports a mistake in the file of main.
func (r *mainReader) failHere(at source.Span, code, message, help string) *diag.Diagnostic {
	return r.fail(at, code, message, help)
}

func (r *mainReader) settings(x *syntax.Main) {
	for i, e := range x.Effects {
		if i > 0 {
			r.fail(e.Name.Span, "E214", "effects is written twice.", "Keep one of them.").Mark("the second").See(r.s.file, x.Effects[0].Name.Span, "the first")
			break
		}
		r.m.Effects = sound.ReadEffects(r.withNumbers(r.s, e), sound.Fail(r.failHere))
	}
	b := &builder{compiler: r.compiler, s: r.s}
	for _, st := range x.Settings {
		s, ok := st.(*syntax.Setting)
		if !ok || s == nil {
			continue
		}
		switch s.Word {
		case "tempo":
			b.tempos = nil
			b.tempo(s, reach{0, 1, false})
			if len(b.tempos) > 0 {
				r.m.Tempo = &ir.Tempo{From: b.tempos[0].from, To: b.tempos[0].to}
			}
		case "meter":
			if m, ok := b.readMeter(s); ok {
				r.m.Meter = &m
			}
		case "room", "fade":
			r.roomAndFade(r.s, s, &r.m.Room, &r.m.FadeIn, &r.m.FadeOut)
		default:
			r.fail(s.Span, "E110", fmt.Sprintf("%q does not belong in main.", s.Word), "Move it into the composition.")
		}
	}
}

// play reads one play. The list keeps a place for it even after a mistake.
func (r *mainReader) play(x *syntax.Play) {
	p := &ir.Play{Name: x.Target.Text, Repeat: 1, Volume: 1, Origin: ir.Origin{File: r.s.file.Name, Line: r.s.file.Line(x.Span.Start), Span: x.Span}}
	r.m.Plays = append(r.m.Plays, p)
	if r.spans == nil {
		r.spans = map[*ir.Play]source.Span{}
	}
	r.spans[p] = x.Span.To(x.Target.Span)
	r.piece(x, p)
	r.options(x, p)
}

func (r *mainReader) piece(x *syntax.Play, p *ir.Play) {
	// A name before the dot is a file with patterns, or who plays.
	inFile := false
	for _, n := range x.Prefix {
		if _, ok := r.s.files[n.Text]; ok {
			inFile = true
		} else if x.On.Text == "" {
			x.On = n
		}
	}
	if x.On.Text != "" && r.s.instrument(x.On.Text) == nil && r.s.uses[x.On.Text] == nil {
		r.noInstrument(r.s, x.On)
		return
	}
	c := r.comps[x.Target.Text]
	if c == nil && x.File && path.Ext(x.Target.Text) != "" {
		r.clip(x, p)
		return
	}
	if c == nil && !inFile && r.s.patterns[x.Target.Text] == nil {
		known := map[string]bool{}
		for n := range r.comps {
			known[n] = true
		}
		help := "Write composition " + x.Target.Text + " { }, or check the spelling."
		if n := syntax.Closest(x.Target.Text, known); n != "" {
			help = "Did you mean " + n + "?"
		}
		r.fail(x.Target.Span, "E207", "There is no composition called "+x.Target.Text+".", help)
		return
	}
	if c == nil || inFile {
		p.Piece = r.pattern(x)
		p.Made = p.Piece
		return
	}
	if len(x.Call.Args)+len(x.Call.Changes) > 0 {
		r.fail(x.Target.Span, "E110", x.Target.Text+" is a composition, so it takes no inputs or changes.", "Write play "+x.Target.Text+".")
		return
	}
	for _, m := range r.music.Pieces {
		if m.Name == c.Name.Text {
			p.Piece = m
		}
	}
	if x.On.Text == "" || p.Piece == nil {
		return
	}
	id := [2]string{c.Name.Text, x.On.Text}
	if made := r.made[id]; made != nil {
		p.Piece, p.Made = made, made
	} else if r.on[c.Name.Text] != x.On.Text {
		// The same piece for another instrument. Its mistakes were reported already, unless
		// they are about this instrument.
		mine := r.diags
		own := &diag.List{}
		r.diags = own
		made := r.compiler.piece(r.s, c, x.On.Text)
		r.diags = mine
		if mine.Errors() == 0 {
			for _, d := range own.Sorted() {
				mine.Add(d)
			}
		}
		p.Piece, p.Made = made, made
		if r.made == nil {
			r.made = map[[2]string]*ir.Piece{}
		}
		r.made[id] = made
	}
	if len(p.Piece.CellsOf(x.On.Text)) == 0 && r.diags.Errors() == 0 {
		r.fail(x.On.Span, "E210", fmt.Sprintf("%s says in each line who plays, so \"on %s\" changes nothing.", x.Target.Text, x.On.Text), "Remove it, or write those lines without a short name.")
	}
}

// SoundFiles are the kinds of sound files that play can use, by the end of the name.
var SoundFiles = []string{".wav", ".flac", ".mp3", ".ogg", ".opus", ".m4a"}

// clip plays a sound file. The compiler only needs to know how long it is.
func (r *mainReader) clip(x *syntax.Play, p *ir.Play) {
	name := x.Target.Text
	fail := func(message, help string) { r.fail(x.Target.Span, "E213", message, help) }
	switch {
	case !slices.Contains(SoundFiles, strings.ToLower(path.Ext(name))):
		fail(fmt.Sprintf("Musica cannot play %q.", name), "Use a sound file that ends with .wav, .flac, .mp3, .ogg, .opus or .m4a.")
		return
	case !InFolder(name):
		r.fail(x.Target.Span, "E209", "Musica only uses files in the folder of this piece, or in folders inside it.", "Copy the file there, then write its name: play \"sounds/rain.wav\"")
		return
	case x.On.Text != "":
		r.fail(x.On.Span, "E110", "A sound file needs no instrument.", "Remove on "+x.On.Text+".")
		return
	}
	text, err := "", os.ErrNotExist
	if r.load != nil {
		text, err = r.load(path.Join(path.Dir(strings.ReplaceAll(r.s.file.Name, "\\", "/")), name))
	}
	seconds, ok := timing.ParseDecimal(text)
	switch {
	case errors.Is(err, os.ErrNotExist):
		fail(fmt.Sprintf("There is no sound file %q.", name), "The place is counted from the file you are writing.")
		return
	case err != nil || !ok || seconds.Sign() <= 0:
		fail(fmt.Sprintf("Musica cannot read %q.", name), "The file may be damaged, or its end does not fit what is in it.")
		return
	case timing.R(ir.LongestClip, 1).Less(seconds):
		fail(fmt.Sprintf("%q is too long.", name), fmt.Sprintf("Musica plays sound files of up to %d minutes.", ir.LongestClip/60))
		return
	}
	p.Clip = name
	p.Piece = ir.NewClip(name, seconds)
}

// pattern makes a piece of one pattern. Its last measure is as long as the notes in it, so
// that it can repeat without a gap.
func (r *mainReader) pattern(x *syntax.Play) *ir.Piece {
	if x.On.Text == "" {
		r.fail(x.Target.Span, "E404", "Who plays this?", "Write play "+x.Target.Text+" on Piano.")
		return nil
	}
	b := newBuilder(r.compiler, r.s, x.Target.Text)
	if r.m.Meter != nil {
		b.meter, b.newMeter = *r.m.Meter, *r.m.Meter
	}
	b.playOn(x.On.Text)
	b.safely(x.Target.Span, func() {
		who := b.p.Player(b.deflt)
		inst := b.instrumentOf(who)
		pl := &place{b: b, s: b.s, inst: inst, who: who.ID, octave: startOctave(inst)}
		u, ok := pl.unit(&x.Call)
		if !ok {
			return
		}
		var room timing.Rat
		n := 0
		for ; room.Less(*u.length); n++ {
			if !b.ensure(n, x.Target.Span) {
				return
			}
			if left := u.length.Sub(room); left.Less(b.p.Timeline.Measures[n].Length) {
				b.p.Timeline.Measures[n].Length = left
			}
			room = room.Add(b.p.Timeline.Measures[n].Length)
		}
		b.p.Timeline.Flow = []ir.Flow{{From: 0, To: n}}
		b.cell(who, 0, n, []voice{{units: []unit{u}}}, x.Target.Span)
		b.finish(&syntax.Composition{Span: x.Target.Span})
	})
	return b.p
}

// after finds the piece that another one waits for: the nearest above it, or else below.
func (r *mainReader) after(i int, x *syntax.Play) {
	for _, o := range x.Options {
		if o.Name.Text != "after" || len(o.Values) != 1 {
			continue
		}
		name := o.Values[0]
		found := -1
		for k, p := range r.m.Plays {
			if p.Name == name.Text && k != i && (k < i || found < 0) {
				found = k
			}
		}
		if found < 0 {
			known := map[string]bool{}
			for k, p := range r.m.Plays {
				if k != i {
					known[p.Name] = true
				}
			}
			help := "Add play " + name.Text + "."
			if n := syntax.Closest(name.Text, known); n != "" {
				help = "Did you mean " + n + "?"
			}
			if name.Text == x.Target.Text {
				help = "Write the name of another piece in main."
			}
			r.fail(name.Span, "E211", "main plays no other piece called "+name.Text+".", help)
			continue
		}
		r.m.Plays[i].After = &found
	}
}

// examples shows how each option is written.
var examples = map[string][2]string{
	"start":  {"a measure or a time", "start measure 3, or start 2.5 seconds"},
	"after":  {"the name of a piece", "after Melody"},
	"pan":    {"left, right or center", "pan left 30%"},
	"volume": {"a percentage from 0% to 100%", "volume 80%"},
	"repeat": {"a number of times", "repeat 2"},
	"for":    {"a time or a number of measures", "for 30 seconds, or for 8 measures"},
	"own":    {"the word tempo", "own tempo"},
	"fade":   {"in or out, and a time", "fade in 3 seconds"},
	"room":   {"a room or a percentage up to 300%", "room 50%, room church, or room church 50%"},
	"bass":   {"up or down, and a percentage", "bass down 30%"},
	"middle": {"up or down, and a percentage", "middle up 20%"},
	"treble": {"up or down, and a percentage", "treble up 20%"},
	"even":   {"a percentage from 0% to 100%", "even 40%"},
}

func (r *mainReader) options(x *syntax.Play, p *ir.Play) {
	seen := map[string]source.Span{}
	for _, o := range x.Options {
		word := o.Name.Text
		if word != "after" { // which has the name of a piece
			o = r.withNumbers(r.s, o)
		}
		id := word
		if word == "fade" {
			id += " " + o.Values[0].Text
		}
		other := map[string]string{"start": "after", "after": "start", "repeat": "for", "for": "repeat"}[word]
		switch {
		case seen[id].End > 0:
			r.fail(o.Name.Span, "E214", id+" is written twice.", "Keep one of them.").Mark("the second").See(r.s.file, seen[id], "the first")
			continue
		case seen[other].End > 0:
			r.fail(o.Name.Span, "E214", fmt.Sprintf("%s and %s cannot be used together.", other, word), "Keep one of them.").See(r.s.file, seen[other], "the other one")
			continue
		}
		seen[id] = o.Name.Span
		if word == "effects" {
			p.Effects = sound.ReadEffects(o, sound.Fail(r.failHere))
			continue
		}
		if p.Clip != "" && (p.Measures > 0 || word == "own") {
			r.fail(o.Name.Span, "E109", "A sound file has no measures and no tempo.", "Write a time, such as for 30 seconds")
			p.Measures = 0
			continue
		}
		if !option(word, o.Values, p) {
			r.fail(o.Name.Span, "E109", word+" needs "+examples[word][0]+".", "Write "+examples[word][1])
		}
	}
}

// option reads one option. It reports false if the values do not fit.
func option(word string, v []syntax.Token, p *ir.Play) bool {
	shape := shapeOf(v)
	whole := func(i int) (int, bool) {
		n, err := strconv.Atoi(v[i].Text)
		return n, err == nil && n > 0 && n <= ir.MaxPlayed
	}
	var ok bool
	switch {
	case word == "start" && shape == "wn" && v[0].Is("measure"):
		p.Measure, ok = whole(1)
	case word == "start" && shape == "nw":
		p.Start, ok = timeOf(v)
		if !ok && v[0].Text == "0" && v[1].Is("seconds") {
			ok = true
		}
	case word == "after":
		ok = shape == "w" || shape == "s"
	case word == "pan":
		p.Pan, ok = side(v)
	case word == "volume" && shape == "%":
		p.Volume, ok = percent(v[0], 100)
	case word == "repeat" && shape == "n":
		p.Repeat, ok = whole(0)
	case word == "for" && (shape == "nw" || shape == "nww" && v[2].Is("cut")):
		p.Cut = len(v) == 3
		if v[1].Is("measures") || v[1].Is("measure") {
			p.Measures, ok = whole(0)
		} else {
			p.Seconds, ok = timeOf(v)
		}
	case word == "own":
		p.OwnTempo = shape == "w" && v[0].Is("tempo")
		ok = p.OwnTempo
	case word == "fade":
		ok = fadeOf(v, &p.FadeIn, &p.FadeOut)
	case examples[word][0] != "":
		ok = slices.Contains([]string{"room", "bass", "middle", "treble", "even"}, word) && soundOf(word, v, &p.Sound)
	}
	return ok
}

// timeOf reads 2.5 seconds or 500 ms, more than 0 and at most 12 hours.
func timeOf(v []syntax.Token) (timing.Rat, bool) {
	n, ok := timing.ParseDecimal(v[0].Text)
	if !ok || n.Sign() <= 0 || timing.R(12*60*60*1000, 1).Less(n) || n.Den() > 1000 {
		return timing.Rat{}, false
	}
	switch {
	case v[1].Is("ms"):
		n = n.Div(timing.R(1000, 1))
	case !v[1].Is("seconds") && !v[1].Is("second"):
		return timing.Rat{}, false
	}
	return n, !timing.R(12*60*60, 1).Less(n)
}

// playOn makes the player of lines without a name. An instrument named in the piece does
// not replace it.
func (b *builder) playOn(on string) {
	b.chosen = true
	b.deflt = on
	if u := b.s.uses[on]; u != nil {
		b.player(on, u.What.Text, u)
	} else {
		b.player(on, on, nil)
	}
}

func newBuilder(c *compiler, s *scope, name string) *builder {
	four := timing.Meter{Beats: 4, Unit: 4}
	return &builder{
		compiler: c, s: s, p: &ir.Piece{Name: name, Players: []*ir.Player{}, Cells: []*ir.Cell{}}, meter: four, newMeter: four,
		laterMeter: map[int]timing.Meter{}, laterKey: map[int]theory.Key{}, laterMeterAt: map[int]source.Span{}, where: map[*ir.Cell]source.Span{}, members: map[string]*syntax.Use{}, taken: map[string]map[int]*ir.Cell{}, last: map[string]theory.Pitch{},
	}
}
