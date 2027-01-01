package importer

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/instrument"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// limits for files from strangers
const (
	maxMeasures = 100_000
	maxParts    = 200
)

// MusicXML reads a score, plain or compressed.
func MusicXML(data []byte) (out *Result, err error) {
	defer calm(&err)
	root, err := xml.Read(data)
	if err != nil {
		return nil, err
	}
	switch root.Name {
	case "score-partwise":
	case "score-timewise":
		root = partwise(root)
	default:
		return nil, errors.New("this file is XML, but not a MusicXML score")
	}
	r := reader{s: &song{}, root: root}
	r.credits()
	if err := r.parts(); err != nil {
		return nil, err
	}
	r.tempos()
	return finish(r.s)
}

// calm turns lengths that are too complicated for exact fractions into an error.
func calm(err *error) {
	if x := recover(); x != nil {
		o, ok := x.(timing.Overflow)
		if !ok {
			panic(x)
		}
		*err = o
	}
}

// partwise turns the old layout, with parts inside measures, around.
func partwise(root *xml.Node) *xml.Node {
	out := xml.El("score-partwise")
	parts := map[string]*xml.Node{}
	for _, k := range root.Kids {
		if k.Name != "measure" {
			out.Add(k)
			continue
		}
		for _, p := range k.All("part") {
			id := p.Is("id")
			if parts[id] == nil {
				parts[id] = xml.El("part", xml.Attr{Name: "id", Value: id})
				out.Add(parts[id])
			}
			m := &xml.Node{Name: "measure", Attr: k.Attr, Kids: p.Kids}
			parts[id].Add(m)
		}
	}
	return out
}

type reader struct {
	s      *song
	root   *xml.Node
	keyed  bool // the keys come from a part that is not transposed
	jumped bool
	// The dashed line after "rit." that is open: its measure and its number.
	slow     bool
	slowFrom int
	slowLine string
	most     int // measures in the longest part
}

func (r *reader) credits() {
	s, id := r.s, r.root.Get("identification")
	work, movement := r.root.Say("work/work-title"), r.root.Say("movement-title")
	s.title = work
	if s.title == "" {
		s.title = movement
	} else if movement != "" && movement != work {
		s.title += " - " + movement
	}
	for _, c := range r.root.All("credit") {
		if s.title == "" && c.Say("credit-type") == "title" {
			s.title = c.Say("credit-words")
		}
	}
	add := func(role, text string) {
		if text != "" {
			s.credits = append(s.credits, [2]string{role, text})
		}
	}
	roles := syntax.Words("credit")
	for _, c := range id.All("creator") {
		role, text := c.Is("type"), strings.TrimSpace(c.Text)
		switch {
		case role == "lyricist" || role == "poet":
			add("words", text)
		case role == "":
			add("composer", text)
		case slices.Contains(roles, role):
			add(role, text)
		case text != "":
			add("remark", role+": "+text)
		}
	}
	for _, c := range id.All("rights") {
		add("license", strings.TrimSpace(c.Text))
	}
	add("source", id.Say("source"))
	for _, c := range id.Get("miscellaneous").All("miscellaneous-field") {
		name, text := c.Is("name"), strings.TrimSpace(c.Text)
		inside, based := strings.CutPrefix(name, "based on: ")
		switch {
		case text == "":
		case name == "based on" && s.basedOn == "":
			s.basedOn = text
		case based && s.basedOn != "" && slices.Contains(roles, inside):
			s.based = append(s.based, [2]string{inside, text})
		case name == "language":
			if regexp.MustCompile(`^[A-Z][a-z]+$`).MatchString(text) {
				s.language = text
			}
		case slices.Contains(roles, name):
			add(name, text)
		default:
			add("remark", name+": "+text)
		}
	}
}

func (r *reader) parts() error {
	parts := r.root.All("part")
	if len(parts) > maxParts {
		return errors.New("this file has too many parts")
	}
	info := map[string]*xml.Node{}
	for _, p := range r.root.Get("part-list").All("score-part") {
		info[p.Is("id")] = p
	}
	var readers []*partReader
	for i, x := range parts {
		if len(x.All("measure")) > maxMeasures {
			return errors.New("this file has too many measures")
		}
		p := &partReader{reader: r, info: info[x.Is("id")], p: &part{}, order: map[string]int{}, home: map[string]string{}, homes: map[string]bool{}, divisions: 1, first: i == 0, tabs: tabs(x)}
		p.identify(x)
		readers = append(readers, p)
		r.s.parts = append(r.s.parts, p.p)
	}
	// Meters and lengths come first, because every part must fill its measures.
	for k, x := range parts {
		for i, m := range x.All("measure") {
			readers[k].read(i, m)
		}
	}
	meter := timing.Meter{Beats: 4, Unit: 4}
	for i, m := range r.s.measures {
		if m.meter.Unit == 0 {
			m.meter = meter
		}
		meter = m.meter
		if m.length.IsZero() {
			m.length = meter.Length()
		}
		if m.length.Den() > 32 || m.length.Den()&(m.length.Den()-1) != 0 {
			m.length = timing.R(m.length.Times(32).Floor()+1, 32)
			r.s.tell("the notes do not add up to an ordinary length, so rests were added.", i+1)
		}
	}
	for _, p := range readers {
		p.loudness()
	}
	names := map[string]int{}
	for _, m := range r.s.measures {
		if m.section != "" {
			if names[m.section]++; names[m.section] > 1 {
				m.section += fmt.Sprintf(" (%d)", names[m.section])
			}
		}
	}
	return nil
}

// tempos joins "rit." and "accel." with the tempo that follows.
func (r *reader) tempos() {
	now, unit := timing.R(120, 1), rat{}
	list := r.s.measures
	for i, m := range list {
		if m.tempo.Sign() > 0 {
			now, unit = m.tempo, m.unit
		}
		if !m.gradual {
			continue
		}
		end := min(i+max(m.lasts, 1), len(list))
		if m.to.IsZero() && end < len(list) {
			m.to = list[end].tempo
		}
		if m.lasts > 1 && m.to.Sign() > 0 && m.to.Cmp(now) != 0 {
			m.tempo, m.unit = now, unit
			for _, x := range list[i+1 : end] { // steps on the way
				x.tempo, x.unit, x.gradual = rat{}, rat{}, false
			}
			if end < len(list) && list[end].tempo.Cmp(m.to) == 0 {
				list[end].tempo, list[end].unit = rat{}, rat{} // it stays there anyway
			}
			now = m.to
		} else if m.lasts = 0; i+1 < len(list) && list[i+1].tempo.Sign() > 0 && list[i+1].tempo.Cmp(now) != 0 {
			m.tempo, m.unit = now, unit
			if list[i+1].unit.Cmp(unit) != 0 {
				list[i+1].unit = unit
			}
		} else {
			m.gradual = false
			r.s.tell("the tempo changes slowly here, but the file does not say how far, so this is left out.", i+1)
		}
	}
}

// measure returns a measure, and makes it if this is the first part that has it.
func (r *reader) measure(i int) *measure {
	for len(r.s.measures) <= i {
		r.s.measures = append(r.s.measures, &measure{})
	}
	return r.s.measures[i]
}

// partReader reads one part. These values go on from measure to measure.
type partReader struct {
	*reader
	first     bool
	info      *xml.Node
	p         *part
	order     map[string]int    // the voices, in the order they appeared
	home      map[string]string // the staff where each voice began
	homes     map[string]bool   // all of these staves
	divisions int64
	moves     struct {
		steps, half int
		plain       bool // without steps
	}
	key   theory.Key
	sound map[string]int // MIDI key by instrument id
	names map[int]string // drum by MIDI key

	plucked, muted bool
	slurs          map[string]map[string]bool // open ones, by voice
	events         []event
	tabs           map[string]bool // staves with tablature, beside another staff with the same notes
}

// event is a loudness word with its place.
type event struct {
	measure int
	at      rat
	word    string // f, cresc, accent, or stop
	sign    sign
}

// sign says whose a loudness word is. Without a voice it is for a staff, and the first staff
// stands for the whole player.
type sign struct{ voice, staff, number string }

// tabs finds the staves that show the notes of another staff again, as tablature. A part with
// tablature only keeps it.
func tabs(part *xml.Node) map[string]bool {
	signs := map[string]string{} // the first clef of each staff
	for _, m := range part.All("measure") {
		for _, a := range m.All("attributes") {
			for _, c := range a.All("clef") {
				staff := c.Is("number")
				if staff == "" {
					staff = "1"
				}
				if signs[staff] == "" {
					signs[staff] = c.Say("sign")
				}
			}
		}
	}
	out := map[string]bool{}
	for staff, sign := range signs {
		if sign == "TAB" {
			out[staff] = true
		}
	}
	if len(out) == len(signs) {
		return nil
	}
	return out
}

// identify chooses the instrument and the drums.
func (p *partReader) identify(x *xml.Node) {
	label := p.info.Say("part-name")
	if strings.EqualFold(label, "MusicXML Part") {
		label = ""
	}
	p.p.label = label
	p.sound, p.slurs = map[string]int{}, map[string]map[string]bool{}
	pitched, struck := 0, 0
	want := map[int]bool{}
	for _, m := range p.info.All("midi-instrument") {
		if k := m.Int("midi-unpitched", 0); k > 0 && k <= 128 {
			p.sound[m.Is("id")] = k - 1
		}
	}
	for _, m := range x.All("measure") {
		for _, n := range m.All("note") {
			if n.Has("pitch") {
				pitched++
			}
			if n.Has("unpitched") {
				struck++
				want[p.drum(n)] = true
			}
		}
	}
	if struck > pitched {
		p.p.drums = true
		p.p.instrument, p.names = drums(want)
		for _, k := range kits { // an exact name is better
			if i := instrument.Built[k]; i != nil && known(label) == k {
				p.p.instrument = k
			}
		}
		return
	}
	for _, i := range p.info.All("score-instrument") {
		if name := i.Say("instrument-name"); instrument.Built[name] != nil {
			p.p.instrument = name
			return
		}
	}
	tries := []string{label, p.info.Say("score-instrument/instrument-name")}
	sounds := strings.Split(p.info.Say("score-instrument/instrument-sound"), ".")
	slices.Reverse(sounds)
	for _, name := range append(tries, sounds...) {
		if name != "" {
			if p.p.instrument = known(name); p.p.instrument != "" {
				break
			}
		}
	}
	if p.p.instrument == "" {
		p.p.instrument = program(p.info.Int("midi-instrument/midi-program", 0))
	}
	if i := instrument.Built[p.p.instrument]; i == nil || i.Unpitched() {
		p.p.instrument = "Piano"
		if label == "" {
			p.s.tell("The file does not say which instrument plays, so a piano does.", 0)
		} else {
			p.s.tell(fmt.Sprintf("Musica does not know the instrument %s, so a piano plays it.", quote(label)), 0)
		}
	}
}

// drumPlaces are the usual places on the staff, for files that do not name the drum.
var drumPlaces = map[string]int{"F4": 36, "E4": 36, "C5": 38, "A4": 41, "D5": 45, "E5": 48, "F5": 51, "G5": 42, "A5": 49, "B5": 49, "D4": 42}

// drum is the MIDI key of a drum note.
func (p *partReader) drum(n *xml.Node) int {
	if k, ok := p.sound[n.Get("instrument").Is("id")]; ok {
		return k
	}
	if k, ok := drumPlaces[n.Say("unpitched/display-step")+n.Say("unpitched/display-octave")]; ok {
		return k
	}
	if len(p.sound) == 1 {
		for _, k := range p.sound {
			return k
		}
	}
	return 38
}

// clock follows the time in a measure. Files count in whole numbers, which cannot hold every
// tuplet exactly, so it remembers the exact place that belongs to each number.
type clock struct {
	pos   rat // as counted in the file
	exact map[rat]rat
}

func (c *clock) at() rat {
	if x, ok := c.exact[c.pos]; ok {
		return x
	}
	return c.pos
}

func (p *partReader) read(i int, x *xml.Node) {
	m := p.measure(i)
	c := &clock{exact: map[rat]rat{}}
	voices := map[string]*voice{}
	var last *note // for the other notes of a chord
	var group []*note
	var end rat
	length := func(n *xml.Node) rat {
		d, ok := timing.ParseDecimal(n.Say("duration"))
		if !ok || d.Sign() < 0 {
			return rat{}
		}
		return d.Div(timing.R(4*p.divisions, 1))
	}
	for _, k := range x.Kids {
		switch k.Name {
		case "attributes":
			p.attributes(i, k, c.at())
		case "backup":
			c.pos = c.pos.Sub(length(k))
			if c.pos.Sign() < 0 {
				c.pos = rat{}
			}
			last = nil
		case "forward":
			c.pos = c.pos.Add(length(k))
			last = nil
		case "barline":
			p.barline(i, k)
		case "direction", "sound":
			p.direction(i, k, c.at())
		case "note":
			if k.Has("grace") {
				p.s.tell("Musica has no grace notes yet, so they are left out.", i+1)
				continue
			}
			long := length(k)
			if k.Has("chord") {
				if last != nil && !k.Has("cue") {
					group = p.chord(i, k, last, group, voices)
				}
				continue
			}
			at := c.at()
			exact := written(k, long)
			c.pos = c.pos.Add(long)
			if exact.Cmp(long) != 0 || at.Add(long).Cmp(c.pos) != 0 {
				if _, ok := c.exact[c.pos]; !ok {
					c.exact[c.pos] = at.Add(exact)
				}
			}
			last = nil
			if long.IsZero() {
				continue
			}
			if e := c.at(); end.Less(e) {
				end = e
			}
			if p.tabs[k.Say("staff")] {
				continue
			}
			if k.Has("cue") {
				p.s.tell("small cue notes are left out.", i+1)
				continue
			}
			n := &note{at: at, length: c.at().Sub(at)}
			if n.length.Sign() <= 0 {
				continue
			}
			p.note(i, k, n)
			if n.rest() && !k.Has("rest") {
				last = nil
			} else {
				last = n
			}
			group = nil
			v := p.voice(voices, k, n)
			p.marks(k, n, v.name)
			v.items = append(v.items, n)
		}
	}
	if m.length.Less(end) {
		m.length = end
	}
	for len(p.p.music) < i {
		p.p.music = append(p.p.music, nil)
	}
	var list []*voice
	for _, v := range voices {
		list = append(list, v)
	}
	slices.SortFunc(list, func(a, b *voice) int { return p.order[a.name] - p.order[b.name] })
	p.p.music = append(p.p.music, list)
}

// written is the length that the note's shape says, if it is close to the length in numbers.
func written(k *xml.Node, long rat) rat {
	shapes := map[string]rat{"breve": timing.R(2, 1), "64th": timing.R(1, 64), "128th": timing.R(1, 128), "32nd": timing.R(1, 32), "16th": timing.R(1, 16)}
	kind := k.Say("type")
	shape, ok := shapes[kind]
	for _, w := range lengths {
		if w.name == kind {
			shape, ok = w.is, true
		}
	}
	if !ok {
		return long
	}
	part := shape
	for range min(4, len(k.All("dot"))) {
		part = part.Mul(timing.R(1, 2))
		shape = shape.Add(part)
	}
	if r := ratio(k); r.Sign() > 0 {
		shape = shape.Mul(r)
	}
	if d := shape.Sub(long); d.Times(20).Cmp(long) > 0 || d.Times(-20).Cmp(long) > 0 {
		return long
	}
	return shape
}

func ratio(k *xml.Node) rat {
	a, n := k.Int("time-modification/actual-notes", 1), k.Int("time-modification/normal-notes", 1)
	if a < 1 || n < 1 || a == n || a > 999 || n > 999 {
		return rat{}
	}
	return timing.R(int64(n), int64(a))
}

// voice finds the voice for a note. Some files use one number for two voices, so a note that
// begins too early gets another one.
func (p *partReader) voice(voices map[string]*voice, k *xml.Node, n *note) *voice {
	name := k.Say("voice")
	for try := 0; ; try++ {
		full := name
		if try > 0 {
			full = fmt.Sprintf("%s/%s/%d", name, k.Say("staff"), try)
		}
		v := voices[full]
		if v == nil {
			v = &voice{name: full}
			voices[full] = v
			if _, ok := p.order[full]; !ok {
				p.order[full] = len(p.order)
				p.home[full] = k.Say("staff")
				p.homes[p.home[full]] = true
			}
		}
		if len(v.items) == 0 {
			return v
		}
		if z := v.items[len(v.items)-1]; !n.at.Less(z.at.Add(z.length)) {
			return v
		}
	}
}

func (p *partReader) note(i int, k *xml.Node, n *note) {
	n.ratio = ratio(k)
	for _, t := range k.Get("notations").All("tuplet") {
		n.stops = n.stops || t.Is("type") == "stop"
	}
	switch {
	case k.Has("unpitched") && p.p.drums:
		n.drum = p.names[p.drum(k)]
	case k.Has("pitch") && !p.p.drums:
		if q, ok := p.pitch(i, k); ok {
			n.pitches = append(n.pitches, q)
		}
	case !k.Has("rest"):
		p.s.tell("this part mixes notes and drums. Only the kind it has most of is kept.", i+1)
	}
	for _, t := range append(k.All("tie"), k.Get("notations").All("tied")...) {
		n.tie = n.tie || t.Is("type") == "start" && !n.rest()
		n.tied = n.tied || t.Is("type") == "stop"
	}
	if n.tie {
		n.open = slices.Clone(n.pitches)
	}
	if !n.rest() {
		p.words(k, n)
	}
}

// chord adds a note to the one before it. Drums cannot be a chord, so each gets a voice.
func (p *partReader) chord(i int, k *xml.Node, last *note, group []*note, voices map[string]*voice) []*note {
	if p.p.drums {
		if !k.Has("unpitched") {
			return group
		}
		n := *last
		n.drum, n.words = p.names[p.drum(k)], nil
		if n.drum == last.drum || slices.ContainsFunc(group, func(g *note) bool { return g.drum == n.drum }) {
			return group
		}
		v := p.voice(voices, k, &n)
		v.items = append(v.items, &n)
		return append(group, &n)
	}
	if q, ok := p.pitch(i, k); ok && !slices.Contains(last.pitches, q) {
		last.pitches = append(last.pitches, q)
	}
	tie := false
	for _, t := range append(k.All("tie"), k.Get("notations").All("tied")...) {
		tie = tie || t.Is("type") == "start"
		last.tied = last.tied || t.Is("type") == "stop"
	}
	if last.open == nil {
		last.open = []theory.Pitch{}
	}
	if q, ok := p.pitch(i, k); ok && tie {
		last.open = append(last.open, q)
	}
	last.tie = last.tie || tie
	if k.Has("notations/arpeggiate") && !slices.Contains(last.marks, "strum") {
		last.marks = append(last.marks, "strum")
	}
	return group
}

var semitones = [7]int{0, 2, 4, 5, 7, 9, 11}

// pitch reads a note and gives it as it sounds.
func (p *partReader) pitch(i int, k *xml.Node) (theory.Pitch, bool) {
	step := strings.Index("CDEFGAB", k.Say("pitch/step"))
	octave, err := strconv.Atoi(k.Say("pitch/octave"))
	if len(k.Say("pitch/step")) != 1 || step < 0 || err != nil || octave < -1 || octave > 10 {
		if k.Has("pitch") {
			p.s.tell("a note is damaged, so it is left out.", i+1)
		}
		return theory.Pitch{}, false
	}
	alter := 0
	if text := k.Say("pitch/alter"); text != "" {
		v, err := strconv.ParseFloat(text, 64)
		if err != nil || v < -3 || v > 3 {
			v = 0
		}
		alter = int(v)
		if float64(alter) != v {
			p.s.tell("Musica has no quarter tones, so this note is a little lower or higher.", i+1)
		}
	}
	line := step + 7*octave + p.moves.steps
	midi := 12*(octave+1) + semitones[step] + alter + p.moves.half
	if midi < 0 || midi > 140 || line < 0 {
		p.s.tell("a note is too low or too high to exist, so it is left out.", i+1)
		return theory.Pitch{}, false
	}
	q := theory.Pitch{Step: line % 7, Octave: line / 7}
	q.Alter = midi - q.MIDI()
	if q.Alter < -2 || q.Alter > 2 || p.moves.plain {
		q = p.key.Spell(midi)
	}
	if q.Octave < 0 || q.Octave > 9 {
		p.s.tell("a note is too low or too high to exist, so it is left out.", i+1)
		return theory.Pitch{}, false
	}
	return q, true
}

var (
	majors = strings.Fields("Cb Gb Db Ab Eb Bb F C G D A E B F# C#")
	minors = strings.Fields("Ab Eb Bb F C G D A E B F# C# G# D# A#")
)

func (p *partReader) attributes(i int, k *xml.Node, at rat) {
	if d, ok := timing.ParseDecimal(k.Say("divisions")); ok && d.Sign() > 0 && d.Den() == 1 && d.Num() < 1<<24 {
		p.divisions = d.Num()
	}
	if t := k.Get("transpose"); t != nil {
		small := func(n int) int { return max(-60, min(60, n)) }
		octave := small(t.Int("octave-change", 0))
		p.moves.half = small(t.Int("chromatic", 0)) + 12*octave
		p.moves.steps = small(t.Int("diatonic", 0)) + 7*octave
		p.moves.plain = !t.Has("diatonic") && p.moves.half%12 != 0
	}
	if x := k.Get("key"); x != nil {
		p.keys(i, x, at)
	}
	if t := k.Get("time"); t != nil {
		p.meter(i, t, at)
	}
}

func (p *partReader) keys(i int, x *xml.Node, at rat) {
	if !x.Has("fifths") {
		if !x.Has("cancel") {
			p.s.tell("Musica does not have this kind of key.", i+1)
		}
		return
	}
	// The key is printed for the player, so it moves like the notes.
	f := x.Int("fifths", 0)
	if f < -60 || f > 60 {
		p.s.tell("Musica does not have this kind of key.", i+1)
		return
	}
	f += 7*p.moves.half - 12*p.moves.steps
	for f > 7 {
		f -= 12
	}
	for f < -7 {
		f += 12
	}
	names, kind := majors, "major"
	if x.Say("mode") == "minor" {
		names, kind = minors, "minor"
	}
	tonic, _, _ := theory.ParsePitch(names[f+7])
	p.key = theory.NewKey(tonic, kind == "minor")
	if at.Sign() > 0 {
		p.s.tell("the key changes inside a measure. Musica prints it at the next one.", i+1)
		i++
		if i >= maxMeasures {
			return
		}
	}
	if p.p.drums || p.keyed && p.moves.half != 0 {
		return
	}
	if i == 0 && f == 0 && !x.Has("mode") {
		p.keyed = p.keyed || p.moves.half == 0
		return // no sharps, no flats and no name: there is no key
	}
	m := p.measure(i)
	if m.key == "" || !p.keyed && p.moves.half == 0 {
		m.key = names[f+7] + " " + kind
	}
	p.keyed = p.keyed || p.moves.half == 0
}

func (p *partReader) meter(i int, t *xml.Node, at rat) {
	units := t.All("beat-type")
	var sum rat
	unit := int64(0)
	for k, b := range t.All("beats") {
		if k >= len(units) {
			break
		}
		u, err := strconv.ParseInt(strings.TrimSpace(units[k].Text), 10, 64)
		if err != nil || u < 1 || u > 32 || u&(u-1) != 0 {
			p.s.tell("Musica does not have this meter.", i+1)
			return
		}
		for n := range strings.SplitSeq(b.Text, "+") {
			v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			if err != nil || v < 1 || v > 200 {
				p.s.tell("Musica does not have this meter.", i+1)
				return
			}
			sum = sum.Add(timing.R(v, u))
		}
		unit = max(unit, u)
	}
	if unit == 0 {
		return
	}
	if at.Sign() > 0 {
		p.s.tell("the meter changes inside a measure, which Musica does not have.", i+1)
		return
	}
	if m := p.measure(i); m.meter.Unit == 0 {
		m.meter = timing.Meter{Beats: sum.Times(unit).Num(), Unit: unit}
	}
}

func (p *partReader) barline(i int, k *xml.Node) {
	if !p.first {
		return
	}
	m := p.measure(i)
	if r := k.Get("repeat"); r != nil {
		if r.Is("direction") == "forward" {
			m.forward = true
		} else {
			m.back = 2
			if n, err := strconv.Atoi(r.Is("times")); err == nil && n > 0 {
				m.back = n
			}
		}
	}
	if e := k.Get("ending"); e != nil {
		if e.Is("type") == "start" {
			for n := range strings.FieldsFuncSeq(e.Is("number"), func(r rune) bool { return r < '0' || r > '9' }) {
				if v, err := strconv.Atoi(n); err == nil && v > 0 && v <= 100 {
					m.ending = append(m.ending, v)
				}
			}
		} else {
			m.closes = true
		}
	}
}

var (
	number   = regexp.MustCompile(`[0-9]+(\.[0-9]+)?`)
	loudness = map[string]string{
		"pppp": "ppp", "ppppp": "ppp", "pppppp": "ppp", "ffff": "fff", "fffff": "fff", "ffffff": "fff",
		"n": "ppp", "fp": "f", "pf": "f", "sf": "accent", "sfz": "accent", "sffz": "accent", "sfp": "accent", "sfpp": "accent",
		"fz": "accent", "rf": "accent", "rfz": "accent", "sfzp": "accent",
	}
)

func (p *partReader) loud(i int, at rat, d *xml.Node, s sign) {
	for _, x := range d.Kids {
		word := x.Name
		if instrument.Louder(word) < 0 {
			word = loudness[word]
		}
		if word != "" {
			p.events = append(p.events, event{i, at, word, s})
		}
	}
}

func (p *partReader) direction(i int, k *xml.Node, at rat) {
	if d, err := strconv.ParseFloat(k.Say("offset"), 64); err == nil && d > -1e9 && d < 1e9 {
		at = at.Add(timing.R(int64(d), 4*p.divisions))
		if at.Sign() < 0 {
			at = rat{}
		}
	}
	sound := k.Get("sound")
	if k.Name == "sound" {
		sound = k
	}
	s := sign{voice: k.Say("voice"), staff: k.Say("staff")}
	var tempo, unit rat
	slow := false // it says rit. or accel.
	for _, t := range k.All("direction-type") {
		for _, d := range t.Kids {
			switch d.Name {
			case "dynamics":
				p.loud(i, at, d, s)
			case "wedge":
				word := map[string]string{"crescendo": "cresc", "diminuendo": "dim", "stop": "stop"}[d.Is("type")]
				if word != "" {
					s := s
					if s.number = d.Is("number"); s.number == "" {
						s.number = "1"
					}
					p.events = append(p.events, event{i, at, word, s})
				}
			case "rehearsal":
				if m := p.measure(i); m.section == "" && strings.TrimSpace(d.Text) != "" {
					m.section = strings.Trim(quote(d.Text), `"`)
				}
			case "segno", "coda":
				p.jump(i)
			case "metronome":
				tempo, unit = metronome(d)
			case "words":
				slow = p.said(i, at, strings.ToLower(strings.TrimSpace(d.Text)), s) || slow
			case "dashes":
				switch line := d.Is("number"); {
				case d.Is("type") == "start" && slow:
					p.slow, p.slowFrom, p.slowLine = true, i, line
				case d.Is("type") == "stop" && p.slow && p.slowLine == line:
					p.slow = false
					m := p.measure(p.slowFrom)
					if m.lasts = i - p.slowFrom; at.Sign() > 0 {
						m.lasts++
					}
					if t, ok := timing.ParseDecimal(sound.Is("tempo")); ok && t.Sign() > 0 && t.Less(timing.R(1000, 1)) {
						m.to = t
					}
					return
				}
			}
		}
	}
	switch sound.Is("pizzicato") {
	case "yes":
		p.plucked = true
	case "no":
		p.plucked = false
	}
	for _, a := range []string{"dacapo", "dalsegno", "tocoda", "fine"} {
		if sound.Is(a) != "" {
			p.jump(i)
		}
	}
	if t, ok := timing.ParseDecimal(sound.Is("tempo")); ok && t.Sign() > 0 {
		tempo = t
	}
	if tempo.Sign() > 0 && tempo.Less(timing.R(1000, 1)) {
		if at.Sign() > 0 {
			i++
			p.s.tell("the tempo changes inside a measure. In Musica it changes at the next one.", i)
		}
		if i < maxMeasures {
			if m := p.later(i); m != nil && m.tempo.IsZero() {
				m.tempo, m.unit = tempo, unit
			}
		}
	}
}

// later returns a measure if some part has it. Otherwise a mark at the end of the piece would
// make it longer.
func (p *partReader) later(i int) *measure {
	if i < len(p.s.measures) || i < p.longest() {
		return p.measure(i)
	}
	return nil
}

func (p *partReader) longest() int {
	if p.most == 0 {
		for _, x := range p.root.All("part") {
			p.most = max(p.most, len(x.All("measure")))
		}
	}
	return p.most
}

func (p *partReader) jump(i int) {
	if !p.jumped {
		p.jumped = true
		p.s.tell("Musica does not follow D.C., D.S. and coda. To play the parts in another order, make sections and write order.", i+1)
	}
}

// said reads words above the staff that change how to play.
// It reports whether they are about a tempo that changes slowly.
func (p *partReader) said(i int, at rat, text string, s sign) (slow bool) {
	starts := func(list ...string) bool {
		return slices.ContainsFunc(list, func(w string) bool { return strings.HasPrefix(text, w) })
	}
	switch {
	case starts("pizz"):
		p.plucked = true
	case starts("arco"):
		p.plucked = false
	case starts("con sord", "with mute", "mit dämpfer"):
		p.muted = true
	case starts("senza sord", "without mute", "ohne dämpfer", "open"):
		p.muted = false
	case starts("rit", "rall", "accel", "string"):
		p.measure(i).gradual = true
		return true
	case starts("cresc"):
		p.events = append(p.events, event{i, at, "cresc", s})
	case starts("dim", "decresc"):
		p.events = append(p.events, event{i, at, "dim", s})
	case starts("d.c.", "d.s.", "da capo", "dal segno", "to coda", "al fine"):
		p.jump(i)
	}
	return false
}

func metronome(d *xml.Node) (tempo, unit rat) {
	if len(d.All("beat-unit")) != 1 {
		return rat{}, rat{}
	}
	for _, w := range lengths {
		if w.name == d.Say("beat-unit") || w.name == "sixteenth" && d.Say("beat-unit") == "16th" {
			unit = w.is
		}
	}
	if d.Has("beat-unit-dot") {
		unit = unit.Mul(timing.R(3, 2))
	}
	v, ok := timing.ParseDecimal(number.FindString(d.Say("per-minute")))
	if !ok || unit.IsZero() || !v.Less(timing.R(10000, 1)) {
		return rat{}, rat{}
	}
	return v.Mul(unit).Times(4), unit
}

// marks reads how to play a note.
func (p *partReader) marks(k *xml.Node, n *note, voice string) {
	x := k.Get("notations")
	open := p.slurs[voice]
	if open == nil {
		open = map[string]bool{}
		p.slurs[voice] = open
	}
	for _, s := range x.All("slur") {
		id := s.Is("number")
		if s.Is("type") == "start" {
			open[id] = true
		} else if s.Is("type") == "stop" {
			delete(open, id)
		}
	}
	if n.rest() {
		return
	}
	add := func(m string) {
		if !slices.Contains(n.marks, m) {
			n.marks = append(n.marks, m)
		}
	}
	inside := func(name string) (out []*xml.Node) {
		for _, g := range x.All(name) {
			out = append(out, g.Kids...)
		}
		return out
	}
	for _, a := range inside("articulations") {
		switch a.Name {
		case "staccato", "staccatissimo", "spiccato":
			add("staccato")
		case "accent", "strong-accent", "stress":
			add("accent")
		case "tenuto", "detached-legato":
			add("tenuto")
		}
	}
	for _, o := range inside("ornaments") {
		switch o.Name {
		case "trill-mark":
			add("trill")
		case "tremolo":
			add("tremolo")
		case "accidental-mark", "wavy-line":
		default:
			p.s.tell("Musica does not have the ornament "+strings.ReplaceAll(o.Name, "-", " ")+" yet, so it is left out.", len(p.p.music)+1)
		}
	}
	if len(open) > 0 {
		add("legato")
	}
	if p.plucked {
		add("pizzicato")
	}
	if p.muted {
		add("muted")
	}
	if x.Has("fermata") {
		add("hold")
	}
	if x.Has("arpeggiate") {
		add("strum")
	}
	for _, d := range x.All("dynamics") {
		p.loud(len(p.p.music), n.at, d, sign{voice: k.Say("voice"), staff: k.Say("staff")})
	}
}

// words reads the syllables under a note.
func (p *partReader) words(k *xml.Node, n *note) {
	for i, l := range k.All("lyric") {
		verse, err := strconv.Atoi(l.Is("number"))
		if err != nil || verse < 1 || verse > 50 {
			verse = i + 1
		}
		var texts []string
		for _, t := range l.All("text") {
			if x := strings.Join(strings.Fields(t.Text), "‿"); x != "" {
				texts = append(texts, x)
			}
		}
		text := strings.Join(texts, "‿")
		more := strings.HasSuffix(text, "-")
		text = strings.ReplaceAll(strings.Trim(text, "-_"), "-", "‑")
		text = strings.Trim(quote(strings.ReplaceAll(text, "_", "‿")), `"`)
		if text == "" {
			continue
		}
		if s := l.Say("syllabic"); s == "begin" || s == "middle" || more {
			text += "-"
		}
		if n.words == nil {
			n.words = map[int]string{}
		}
		if n.words[verse] == "" {
			n.words[verse] = text
		}
	}
}

// maxLoud is how often a loudness word may be read for a voice, over a whole part.
const maxLoud = 20_000_000

// forAll reports whether a loudness word is for the whole player. Most programs give the words
// for two hands the first voice, or only the first staff.
func (p *partReader) forAll(s sign) bool {
	if _, known := p.order[s.voice]; known {
		return s.voice == "1"
	}
	if s.staff == "" || s.staff == "1" {
		return true
	}
	return !p.homes[s.staff]
}

// loudness gives every note the loudness words that reach its voice.
func (p *partReader) loudness() {
	if len(p.events) == 0 {
		return
	}
	if len(p.events)*len(p.order) > maxLoud {
		p.s.tell("there is too much loudness in too many voices, so it is left out.", 0)
		return
	}
	rank := func(e event) int {
		r := 2
		switch e.word {
		case "stop":
			r = 0
		case "cresc", "dim":
			r = 4
		}
		if r > 0 && !p.forAll(e.sign) {
			r++ // the word of one voice replaces the one for all
		}
		return r
	}
	slices.SortStableFunc(p.events, func(a, b event) int {
		if a.measure != b.measure {
			return a.measure - b.measure
		}
		if c := a.at.Cmp(b.at); c != 0 {
			return c
		}
		return rank(a) - rank(b)
	})
	music := map[string][]bar{} // by voice
	for i, voices := range p.p.music {
		for _, v := range voices {
			music[v.name] = append(music[v.name], bar{i, v.items})
		}
	}
	for name, home := range p.home {
		if music[name] == nil {
			continue
		}
		base, _, _ := strings.Cut(name, "/")
		var mine []int
		for i, e := range p.events {
			if e.word == "accent" {
				continue
			}
			_, known := p.order[e.sign.voice]
			if e.word == "stop" || p.forAll(e.sign) || known && e.sign.voice == base || !known && e.sign.staff == home {
				mine = append(mine, i)
			}
		}
		p.loudnessOf(music[name], mine)
	}
	p.accents()
}

// accents puts an accent on the first note after a sign such as sfz.
func (p *partReader) accents() {
	var due []event
	for _, e := range p.events {
		if e.word == "accent" {
			due = append(due, e)
		}
	}
	for i, voices := range p.p.music {
		if len(due) == 0 {
			return
		}
		var notes []*note
		for _, v := range voices {
			for _, n := range v.items {
				if !n.rest() {
					notes = append(notes, n)
				}
			}
		}
		slices.SortStableFunc(notes, func(a, b *note) int { return a.at.Cmp(b.at) })
		for _, n := range notes {
			for ; len(due) > 0 && (due[0].measure < i || due[0].measure == i && !n.at.Less(due[0].at)); due = due[1:] {
				if !slices.Contains(n.marks, "accent") {
					n.marks = append(n.marks, "accent")
				}
			}
		}
	}
}

// bar is what a voice has in a measure.
type bar struct {
	measure int
	notes   []*note
}

// loudnessOf reads the events of one voice.
func (p *partReader) loudnessOf(music []bar, mine []int) {
	now, wedge, number := "mf", "", ""
	written := "" // the last word that the notes got
	for _, m := range music {
		for _, n := range m.notes {
			if n.rest() {
				continue
			}
			var owed *loud
			ended, was := "", wedge
			put := func(l loud) {
				n.loud = append(n.loud, l)
				if instrument.Louder(l.word) >= 0 {
					written = l.word
				}
			}
			for ; len(mine) > 0; mine = mine[1:] {
				e := p.events[mine[0]]
				if e.measure > m.measure || e.measure == m.measure && n.at.Less(e.at) {
					break
				}
				l := loud{e.word, mine[0], e.measure, e.at}
				switch e.word {
				case "stop":
					if wedge != "" && (number == "" || number == e.sign.number) { // it needs a loudness to arrive at
						k := instrument.Louder(now) + map[string]int{"cresc": 1, "dim": -1}[wedge]
						l.word = loudWords[max(0, min(len(loudWords)-1, k))]
						owed, ended, wedge = &l, wedge, ""
					}
				case "cresc", "dim":
					number = e.sign.number
					if wedge == e.word {
						continue
					}
					if owed != nil {
						if ended == e.word { // two of the same would be one long change
							put(*owed)
						}
						now, owed = owed.word, nil
					}
					wedge = e.word
					put(l)
				default:
					owed, wedge = nil, ""
					if now == e.word && len(n.loud) > 0 && n.loud[len(n.loud)-1].word == e.word {
						continue
					}
					now = e.word
					put(l)
				}
			}
			if owed != nil {
				put(*owed)
				now = owed.word
			}
			n.loud = heard(n.loud, was != "")
			n.level, n.wedge = written, wedge
		}
	}
}

// heard leaves out the words at one note that the next ones replace at once. arrives says that
// a cresc or dim ends here, at the first of them.
func heard(list []loud, arrives bool) []loud {
	level := func(l loud) bool { return instrument.Louder(l.word) >= 0 }
	first := slices.IndexFunc(list, level)
	if first < 0 {
		return list[max(0, len(list)-1):]
	}
	last := len(list) - 1
	for !level(list[last]) {
		last--
	}
	var out []loud
	if a, b := list[first], list[last]; arrives && first < last && a.measure == b.measure && a.at.Cmp(b.at) == 0 {
		out = append(out, a)
	}
	out = append(out, list[last])
	if last < len(list)-1 {
		out = append(out, list[len(list)-1])
	}
	return out
}

var loudWords = []string{"ppp", "pp", "p", "mp", "mf", "f", "ff", "fff"}
