package lsp

import (
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"musicalang/internal/analysis"
	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/lint"
	"musicalang/internal/lint/playability"
	"musicalang/internal/listening"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// A form for the settings of a piece and of its project. The text stays the only place where
// they are: each change is written there, and the rest of the text stays as it is.

// pieceSettings are those of one composition, as they are written.
type pieceSettings struct {
	Name       string `json:"name"`
	Tempo      string `json:"tempo"`
	Meter      string `json:"meter"`
	Key        string `json:"key"`
	Instrument string `json:"instrument"` // if one plays everything
}

// playerSettings are those of a use line, or of a member of an ensemble.
type playerSettings struct {
	Of         string   `json:"of"` // the ensemble, or empty
	Name       string   `json:"name"`
	Instrument string   `json:"instrument"`
	Label      string   `json:"label"`
	Volume     *float64 `json:"volume"` // percent
	VolumeOf   string   `json:"volumeOf"`
	Pan        *float64 `json:"pan"` // from -100, left, to 100, right
}

// projectSettings are those of a muse.toml.
type projectSettings struct {
	File     string        `json:"file"` // its address, also if it is not there yet
	Exists   bool          `json:"exists"`
	Problem  string        `json:"problem"` // a mistake in it
	Name     string        `json:"name"`
	Version  string        `json:"version"`
	Authors  []string      `json:"authors"`
	License  string        `json:"license"`
	Profile  string        `json:"profile"`
	Piano    int           `json:"piano"`
	Frets    int           `json:"frets"`
	Breath   float64       `json:"breath"`
	Rules    []string      `json:"rules"`
	Style    string        `json:"style"`
	Severity []ruleSetting `json:"severity"`
}

type ruleSetting struct {
	Code  string `json:"code"`
	Title string `json:"title"`
	Level string `json:"level"`
}

type profileChoice struct {
	Name   string  `json:"name"`
	Piano  int     `json:"piano"`
	Frets  int     `json:"frets"`
	Breath float64 `json:"breath"`
}

func (s *server) settings(f *file) (any, error) {
	c := s.check(f)
	pieces, players := []pieceSettings{}, []playerSettings{}
	mainTempo := false
	for _, d := range c.File.Decls {
		switch d := d.(type) {
		case *syntax.Composition:
			x := pieceSettings{Name: d.Name.Text}
			for word, field := range map[string]*string{"tempo": &x.Tempo, "meter": &x.Meter, "key": &x.Key, "instrument": &x.Instrument} {
				if at, ok := valueOf(beginning(d.Body, word)); ok {
					*field = c.File.Source.Text[at.Start:at.End]
				}
			}
			pieces = append(pieces, x)
		case *syntax.Main:
			mainTempo = slices.ContainsFunc(d.Settings, func(x syntax.Stmt) bool {
				set, ok := x.(*syntax.Setting)
				return ok && set != nil && set.Word == "tempo"
			})
		case *syntax.Use:
			if !d.File && len(d.Names) == 0 {
				players = append(players, playerOf(d, ""))
			}
		case *syntax.Ensemble:
			for _, u := range d.Members {
				players = append(players, playerOf(u, d.Name.Text))
			}
		}
	}
	levels := []profileChoice{}
	for name, l := range playability.Profiles {
		levels = append(levels, profileChoice{name, l.Span, l.Frets, l.Breath})
	}
	slices.SortFunc(levels, func(a, b profileChoice) int { return a.Piano - b.Piano })
	styles := []styleName{}
	for _, name := range analysis.Styles() {
		styles = append(styles, styleName{name, analysis.About(name)})
	}
	own := s.namesOf(f).instruments
	return object{
		"version": f.version, "pieces": pieces, "players": players, "mainTempo": mainTempo, "project": s.projectOf(f),
		"choices": object{
			"instruments": slices.Concat(sortedKeys(own), sortedKeys(instrument.Built)),
			"profiles":    levels, "usualProfile": playability.Usual,
			"rules": lint.Sets, "styles": styles,
		},
	}, nil
}

func (s *server) projectOf(f *file) *projectSettings {
	if !f.saved {
		return nil
	}
	x := &projectSettings{File: s.address(filepath.ToSlash(filepath.Join(filepath.Dir(f.name), project.Name))), Authors: []string{}, Rules: []string{}, Severity: []ruleSetting{}}
	set, err := project.Find(filepath.Dir(f.name))
	if err != nil {
		x.Exists, x.Problem = true, diag.Clean(err.Error())
		if bad, ok := errors.AsType[*project.Mistake](err); ok {
			x.File = s.address(filepath.ToSlash(bad.File.Name))
		}
		return x
	}
	if set.File != "" {
		x.Exists, x.File = true, s.address(filepath.ToSlash(set.File))
	}
	x.Name, x.Version, x.License = set.Project.Name, set.Project.Version, set.Project.License
	x.Authors, x.Rules = append(x.Authors, set.Project.Authors...), append(x.Rules, set.Lint.Rules...)
	x.Profile, x.Style = set.Lint.Profile, set.Deep.Style
	x.Piano, x.Frets, x.Breath = set.Lint.Limits.Piano, set.Lint.Limits.Frets, set.Lint.Limits.Breath
	for _, code := range sortedKeys(set.Lint.Severity) {
		x.Severity = append(x.Severity, ruleSetting{code, titleOf(code), set.Lint.Severity[code]})
	}
	return x
}

func titleOf(code string) string {
	for _, r := range slices.Concat(lint.Rules, analysis.Rules, listening.Rules) {
		if r.Code == code {
			return r.Title
		}
	}
	return ""
}

// beginning finds a setting that stands before the music, also in the first section.
func beginning(body []syntax.Stmt, word string) *syntax.Setting {
	for _, x := range body {
		switch x := x.(type) {
		case *syntax.Setting:
			if x != nil && x.Word == word {
				return x
			}
		case *syntax.Section:
			return beginning(x.Body, word)
		case *syntax.Measure, *syntax.Part, *syntax.Repeat:
			return nil
		}
	}
	return nil
}

func valueOf(x *syntax.Setting) (source.Span, bool) {
	if x == nil || len(x.Values) == 0 {
		return source.Span{}, false
	}
	return x.Values[0].Span.To(x.Values[len(x.Values)-1].Span), true
}

func nameOf(u *syntax.Use) string {
	if u.As.Text != "" {
		return u.As.Text
	}
	return u.What.Text
}

func playerOf(u *syntax.Use, of string) playerSettings {
	x := playerSettings{Of: of, Name: nameOf(u), Instrument: u.What.Text, Label: u.Setup.Label, VolumeOf: u.Setup.VolumeOf.Name.Text}
	if v, err := strconv.ParseFloat(u.Setup.Volume, 64); err == nil {
		x.Volume = &v
	}
	if pan := u.Setup.Pan; len(pan) > 0 {
		v := 50.0 // just "left"
		if len(pan) > 1 {
			v, _ = strconv.ParseFloat(pan[1], 64)
		}
		switch pan[0] {
		case "left":
			v = -v
		case "center":
			v = 0
		}
		x.Pan = &v
	}
	return x
}

// ---- Changes ----

// settingWish is one change of a form.
type settingWish struct {
	Of    string          `json:"of"`    // piece, player, newPlayer or project
	Group string          `json:"group"` // the ensemble of a player
	Name  string          `json:"name"`  // of the composition or of the player
	Field string          `json:"field"`
	Value json.RawMessage `json:"value"`
}

// setOne gives the edits for one change. file is the address that they are for, and create says
// that this file is not there yet.
func (s *server) setOne(f *file, params json.RawMessage) (any, error) {
	var w settingWish
	if err := json.Unmarshal(params, &w); err != nil {
		return nil, &problem{badParams, err.Error()}
	}
	if w.Of == "project" {
		return s.setProject(f, w)
	}
	c := s.check(f)
	src := c.File.Source
	var edit spanEdit
	var check source.Span // what the new text must be right in
	var err error
	text := ""
	if w.Field != "volume" && w.Field != "pan" {
		if err := json.Unmarshal(w.Value, &text); err != nil {
			return nil, &problem{badParams, err.Error()}
		}
		text = strings.TrimSpace(text)
		if strings.ContainsAny(text, "\r\n\"{}") || strings.Contains(text, "//") && w.Field != "label" {
			return nil, refuse("This cannot be written here.")
		}
	}
	switch w.Of {
	case "piece":
		edit, check, err = setPiece(c, w, text)
	case "player":
		edit, check, err = setPlayer(c, w, text)
	case "newPlayer":
		first := []rune(text)
		if len(first) == 0 || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			return nil, refuse("Write the name of an instrument, such as Violin.")
		}
		first[0] = unicode.ToLower(first[0])
		at, line := useLine(src, "use "+text+" as "+s.namesOf(f).unused(string(first)), false)
		edit = spanEdit{source.Span{Start: at, End: at}, line}
		check = source.Span{Start: at, End: at + len(line)}
	default:
		return nil, &problem{badParams, "unknown kind " + w.Of}
	}
	if err != nil {
		return nil, err
	}
	if src.Text[edit.at.Start:edit.at.End] == edit.text {
		return object{"file": f.uri, "create": false, "edits": []textEdit{}}, nil
	}
	now := source.New(f.name, src.Text[:edit.at.Start]+edit.text+src.Text[edit.at.End:])
	known := map[string]bool{}
	for _, d := range c.Diags.Sorted() {
		known[d.Code+d.Message] = true
	}
	// A new meter can make measures too long. That is for the user to correct. But what was
	// written here must be right.
	for _, d := range studio.Compile(f.name, now.Text, s.load(f, s.openText)).Diags.Sorted() {
		here := d.File != nil && d.File.Name == filepath.ToSlash(f.name) && d.Span.Start < check.End && d.Span.End > check.Start
		if d.Severity == diag.Error && here && !known[d.Code+d.Message] {
			return nil, refuse("%s", diag.Clean(strings.TrimSpace(d.Message+" "+d.Help)))
		}
	}
	return object{"file": f.uri, "create": false, "edits": []textEdit{{rangeOf(src, edit.at), edit.text}}}, nil
}

func setPiece(c *studio.Checked, w settingWish, text string) (spanEdit, source.Span, error) {
	none := source.Span{}
	if !slices.Contains([]string{"tempo", "meter", "key", "instrument"}, w.Field) {
		return spanEdit{}, none, &problem{badParams, "unknown field " + w.Field}
	}
	for _, d := range c.File.Decls {
		d, ok := d.(*syntax.Composition)
		if !ok || d.Name.Text != w.Name {
			continue
		}
		old := beginning(d.Body, w.Field)
		at, there := valueOf(old)
		switch {
		case text == "" && old == nil:
			return spanEdit{}, none, nil
		case text == "" && w.Field == "instrument":
			return spanEdit{}, none, refuse("Notes without a name before them need this instrument.")
		case text == "":
			return takeAway(c.File, old.Span), none, nil
		case there:
			return spanEdit{at, text}, source.Span{Start: old.Span.Start, End: at.Start + len(text)}, nil
		}
		// After the last of the settings that usually stand together, or first of all.
		line := w.Field + " " + text
		var after *syntax.Setting
		for _, word := range []string{"instrument", "tempo", "meter", "key"} {
			if x := beginning(d.Body, word); x != nil && (after == nil || x.Span.Start > after.Span.Start) {
				after = x
			}
		}
		if after != nil {
			return newLine(c.File, after.Span.End, indentOf(c.File.Source, after.Span.Start), line)
		}
		if i := tokenAt(c.File, d.Name.Span.End, "{"); i >= 0 {
			indent := indentOf(c.File.Source, d.Span.Start) + "    "
			return newLine(c.File, c.File.Tokens[i].Span.End, indent, line)
		}
	}
	return spanEdit{}, none, refuse("There is no composition %s any more.", w.Name)
}

// newLine puts a line after the line with a place. If more stands there, such as the rest of a
// short composition, it goes to the next line.
func newLine(f *syntax.File, at int, indent, line string) (spanEdit, source.Span, error) {
	end := ending(f.Source.Text)
	i := slices.IndexFunc(f.Tokens, func(t syntax.Token) bool { return t.Span.Start >= at })
	rest, to := "", at
	if i >= 0 {
		if f.Tokens[i].Kind == syntax.Comment {
			at = f.Tokens[i].Span.Start + len(strings.TrimRight(f.Source.Text[f.Tokens[i].Span.Start:f.Tokens[i].Span.End], "\r"))
			to = at
		} else if f.Tokens[i].Kind != syntax.NewLine {
			rest = end + indent
			to = f.Tokens[i].Span.Start
		}
	}
	text := end + indent + line
	return spanEdit{source.Span{Start: at, End: to}, text + rest}, source.Span{Start: at, End: at + len(text)}, nil
}

func ending(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func indentOf(src *source.File, at int) string {
	line := src.LineText(src.Line(at))
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// tokenAt finds the first token with this text from a place on.
func tokenAt(f *syntax.File, at int, text string) int {
	return slices.IndexFunc(f.Tokens, func(t syntax.Token) bool { return t.Span.Start >= at && t.Is(text) })
}

// takeAway removes a few words, and their line if nothing else is on it.
func takeAway(f *syntax.File, at source.Span) spanEdit {
	text := f.Source.Text
	start, _ := f.Source.LineStart(f.Source.Line(at.Start))
	next := at.End
	for next < len(text) && strings.IndexByte(" \t\r", text[next]) >= 0 {
		next++
	}
	alone := strings.TrimSpace(text[start:at.Start]) == ""
	switch {
	case alone && next == len(text):
		return spanEdit{source.Span{Start: start, End: next}, ""}
	case alone && text[next] == '\n':
		return spanEdit{source.Span{Start: start, End: next + 1}, ""}
	case alone || next < len(text) && text[next] != '\n' && text[next] != '}':
		return spanEdit{source.Span{Start: at.Start, End: next}, ""}
	}
	return spanEdit{source.Span{Start: start + len(strings.TrimRight(text[start:at.Start], " \t")), End: at.End}, ""}
}

func setPlayer(c *studio.Checked, w settingWish, text string) (spanEdit, source.Span, error) {
	none := source.Span{}
	var u *syntax.Use
	for _, d := range c.File.Decls {
		switch d := d.(type) {
		case *syntax.Use:
			if w.Group == "" && !d.File && len(d.Names) == 0 && nameOf(d) == w.Name {
				u = d
			}
		case *syntax.Ensemble:
			for _, m := range d.Members {
				if w.Group == d.Name.Text && nameOf(m) == w.Name {
					u = m
				}
			}
		}
	}
	if u == nil {
		return spanEdit{}, none, refuse("There is no player %s any more.", w.Name)
	}
	value := ""
	switch w.Field {
	case "instrument":
		switch {
		case text == "":
			return spanEdit{}, none, refuse("Write the name of an instrument, such as Violin.")
		case u.As.Text == "" && text != u.What.Text:
			return spanEdit{}, none, refuse("The notes of this player begin with %s. First give the player a short name of its own: use %s as x, and write x. before the notes.", u.What.Text, u.What.Text)
		}
		at := u.What.Span
		return spanEdit{at, text}, source.Span{Start: at.Start, End: at.Start + len(text)}, nil
	case "label":
		if text != "" {
			value = `label "` + text + `"`
		}
	case "volume", "pan":
		var v *float64
		if err := json.Unmarshal(w.Value, &v); err != nil {
			return spanEdit{}, none, &problem{badParams, err.Error()}
		}
		if v == nil {
			break
		}
		if least := map[string]float64{"volume": 0, "pan": -100}[w.Field]; *v < least || *v > 100 {
			return spanEdit{}, none, refuse("This can be %g to 100.", least)
		}
		size := strconv.FormatFloat(math.Abs(*v), 'f', -1, 64) + "%"
		switch {
		case w.Field == "volume":
			value = "volume " + size
		case *v < 0:
			value = "pan left " + size
		case *v > 0:
			value = "pan right " + size
		default:
			value = "pan center"
		}
	default:
		return spanEdit{}, none, &problem{badParams, "unknown field " + w.Field}
	}
	edit := setup(c.File, u, w.Field, value)
	return edit, source.Span{Start: edit.at.Start, End: edit.at.Start + len(edit.text)}, nil
}

// setup changes one word in the block of a use line, such as volume 80%. An empty value takes
// it away.
func setup(f *syntax.File, u *syntax.Use, word, value string) spanEdit {
	named := u.What.Span
	if u.As.Text != "" {
		named = u.As.Span
	}
	i := slices.IndexFunc(f.Tokens, func(t syntax.Token) bool { return t.Span.Start >= named.End && !t.Is(")") })
	if i < 0 || !f.Tokens[i].Is("{") {
		if value == "" {
			return spanEdit{}
		}
		return spanEdit{source.Span{Start: named.End, End: named.End}, " { " + value + " }"}
	}
	open, depth := i, 0
	first := -1           // what stands first in the block
	old := [2]int{-1, -1} // the tokens of this word
	for i++; i < len(f.Tokens) && f.Tokens[i].Kind != syntax.EOF; i++ {
		t := f.Tokens[i]
		if t.Is("}") && depth == 0 {
			break
		}
		if first < 0 && t.Kind != syntax.NewLine {
			first = i
		}
		switch {
		case t.Is("{"):
			depth++
		case t.Is("}"):
			depth--
		case depth == 0 && old[0] < 0 && t.Kind == syntax.Word && t.Text == word:
			old = [2]int{i, i}
			for n := f.Tokens[i+1]; n.Kind != syntax.NewLine && n.Kind != syntax.Comment && n.Kind != syntax.EOF && !n.Is("}") && (n.Kind != syntax.Word || !syntax.IsSetup(n.Text)); n = f.Tokens[i+1] {
				i++
				old[1] = i
			}
		}
	}
	last := i // the }, if there is one
	if old[0] >= 0 {
		at := f.Tokens[old[0]].Span.To(f.Tokens[old[1]].Span)
		if value != "" {
			return spanEdit{at, value}
		}
		if first == old[0] && !slices.ContainsFunc(f.Tokens[old[1]+1:last], func(t syntax.Token) bool { return t.Kind != syntax.NewLine }) {
			return spanEdit{source.Span{Start: named.End, End: f.Tokens[last].Span.End}, ""} // nothing is left
		}
		return takeAway(f, at)
	}
	if value == "" {
		return spanEdit{}
	}
	brace := f.Tokens[open].Span.End
	if first < 0 {
		return spanEdit{source.Span{Start: brace, End: f.Tokens[last].Span.Start}, " " + value + " "}
	}
	at := f.Tokens[first].Span.Start
	between := "  "
	if src := f.Source; src.Line(at) != src.Line(brace) {
		between = ending(src.Text) + indentOf(src, at)
	}
	return spanEdit{source.Span{Start: at, End: at}, value + between}
}

func (s *server) setProject(f *file, w settingWish) (any, error) {
	if !f.saved {
		return nil, refuse("Save the piece first. Its settings are in a file beside it.")
	}
	set, err := settingsOf(f)
	if err != nil {
		return nil, err
	}
	name := set.File
	if name == "" {
		name = filepath.Join(filepath.Dir(f.name), project.Name)
	}
	key, ok := project.KeyOf(w.Field)
	if !ok {
		return nil, &problem{badParams, "unknown field " + w.Field}
	}
	value, err := settingValue(w)
	if err != nil {
		return nil, err
	}
	old := set.Text()
	text, err := project.Set(old, key, value)
	if err != nil {
		return nil, refuse("%s", diag.Clean(err.Error()))
	}
	return object{"file": s.address(filepath.ToSlash(name)), "create": set.File == "", "edits": lineEdit(source.New(name, old), text)}, nil
}

func settingValue(w settingWish) (any, error) {
	var value any
	if err := json.Unmarshal(w.Value, &value); err != nil {
		return nil, &problem{badParams, err.Error()}
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v), nil
	case float64:
		if v != math.Trunc(v) && w.Field != "lint.limits.breath" {
			return nil, refuse("Write a whole number.")
		}
	case []any:
		list := []string{}
		for _, x := range v {
			if x, ok := x.(string); ok && strings.TrimSpace(x) != "" {
				list = append(list, strings.TrimSpace(x))
			}
		}
		return list, nil
	}
	return value, nil
}

// lineEdit gives the lines that are different between two texts, as one edit.
func lineEdit(src *source.File, text string) []textEdit {
	old := src.Text
	if old == text {
		return []textEdit{}
	}
	start := 0
	for start < min(len(old), len(text)) && old[start] == text[start] {
		start++
	}
	start = strings.LastIndexByte(old[:start], '\n') + 1
	same := 0
	for same < min(len(old), len(text))-start && old[len(old)-1-same] == text[len(text)-1-same] {
		same++
	}
	if end := len(old) - same; end > start && old[end-1] != '\n' {
		if i := strings.IndexByte(old[end:], '\n'); i >= 0 {
			same -= i + 1
		} else {
			same = 0
		}
	}
	return []textEdit{{rangeOf(src, source.Span{Start: start, End: len(old) - same}), text[start : len(text)-same]}}
}
