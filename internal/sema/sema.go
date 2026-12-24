package sema

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"muselang/internal/diag"
	"muselang/internal/instrument"
	"muselang/internal/ir"
	"muselang/internal/source"
	"muselang/internal/syntax"
)

// Load reads another source file, for use "patterns/basic". The name is a path with
// slashes that begins like the name of the main file. The compiler refuses names that leave
// its folder; Load must refuse links that do. For a sound file, Load does not return the
// content but its length in seconds, such as 12.5.
type Load func(name string) (string, error)

// Compile turns a syntax tree into music. Mistakes go to diags; the result is only
// complete if there are none.
func Compile(f *syntax.File, load Load, diags *diag.List) *ir.Music {
	return newCompiler(load, diags).compile(f)
}

func newCompiler(load Load, diags *diag.List) *compiler {
	return &compiler{sources: map[string]*source.File{}, diags: diags, load: load, loading: map[string]bool{}, loaded: map[string]*scope{}}
}

func (c *compiler) compile(f *syntax.File) *ir.Music {
	m := c.music(f, c.scope(f))
	m.Sources = c.sources
	return m
}

// maxFiles is how many files one piece may use. Names are not enough to notice a circle,
// because some systems treat f1 and F1 as the same file.
const maxFiles = 200

type compiler struct {
	shapes  map[string][]int                // chords that were looked up, by strings and name
	looked  int                             // steps of that search
	places  map[*syntax.Composition]*Places // nil if nobody asked for them
	sources map[string]*source.File
	calls   []diag.Place // the uses of patterns that are being worked out
	diags   *diag.List
	load    Load
	loading map[string]bool   // files being read, to stop files that use each other
	loaded  map[string]*scope // files read before: each is read once
	full    bool              // the limit on files was reported
}

// scope holds the names of one file.
type scope struct {
	file      *source.File
	uses      map[string]*syntax.Use
	files     map[string]map[string]*pattern
	patterns  map[string]*pattern
	made      map[string]*instrument.Instrument // instruments made in this file
	blocks    map[string]*syntax.Instrument
	ensembles map[string]*syntax.Ensemble
}

type pattern struct {
	*syntax.Pattern
	scope *scope
	open  bool               // being worked out, to notice patterns that use themselves
	done  map[string]ir.Node // finished bodies, so equal uses share one
}

func (c *compiler) report(sev diag.Severity, f *source.File, at source.Span, code, message, help string) *diag.Diagnostic {
	d := diag.Diagnostic{Severity: sev, Code: code, File: f, Span: at, Message: message, Help: help}
	if len(c.calls) > 0 {
		d.From = &c.calls[0]
	}
	return c.diags.Add(d)
}

func (s *scope) fail(c *compiler, at source.Span, code, message, help string) *diag.Diagnostic {
	return c.report(diag.Error, s.file, at, code, message, help)
}

// shortNames are usual short names, for suggestions.
var shortNames = map[string]string{
	"vi": "Violin", "vn": "Violin", "vl": "Violin", "violin": "Violin", "va": "Viola", "viola": "Viola",
	"vc": "Cello", "cello": "Cello", "cb": "Contrabass", "pf": "Piano", "pno": "Piano", "piano": "Piano",
	"fl": "Flute", "flute": "Flute", "ob": "Oboe", "cl": "Clarinet", "gt": "Guitar", "guitar": "Guitar",
	"dr": "DrumKit", "drums": "DrumKit", "so": "Soprano", "soprano": "Soprano", "alto": "Alto",
	"tenor": "Tenor", "bass": "Bass", "organ": "Organ", "timpani": "Timpani", "tpt": "Trumpet", "hn": "Horn",
}

func (c *compiler) scope(f *syntax.File) *scope {
	c.sources[f.Source.Name] = f.Source
	s := &scope{
		file: f.Source, uses: map[string]*syntax.Use{}, files: map[string]map[string]*pattern{},
		patterns: map[string]*pattern{}, made: map[string]*instrument.Instrument{}, blocks: map[string]*syntax.Instrument{}, ensembles: map[string]*syntax.Ensemble{},
	}
	// Names can be used above the place where they are made, so collect them first.
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.Instrument:
			if s.blocks[d.Name.Text] == nil {
				s.blocks[d.Name.Text] = d
			}
		case *syntax.Ensemble:
			s.ensembles[d.Name.Text] = d
		case *syntax.Pattern:
			if old := s.patterns[d.Name.Text]; old != nil {
				s.fail(c, d.Name.Span, "E202", fmt.Sprintf("%q is already a pattern, from line %d.", d.Name.Text, s.file.Line(old.Span.Start)), "Choose another name.").Mark("the second").See(s.file, old.Name.Span, "the first")
				continue
			}
			s.patterns[d.Name.Text] = &pattern{Pattern: d, scope: s, done: map[string]ir.Node{}}
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.Use:
			c.use(s, d)
		case *syntax.Ensemble:
			for _, m := range d.Members {
				(&builder{compiler: c, s: s}).setup(m)
				if s.instrument(m.What.Text) == nil {
					c.noInstrument(s, m.What)
				}
			}
		case *syntax.Instrument:
			if s.blocks[d.Name.Text] != d {
				s.fail(c, d.Name.Span, "E202", fmt.Sprintf("There are two instruments called %s.", d.Name.Text), "Give one of them another name.").Mark("the second").See(s.file, s.blocks[d.Name.Text].Name.Span, "the first")
				continue
			}
			c.make(s, d)
		}
	}
	return s
}

// make makes an instrument from its block, and first what it is like.
func (c *compiler) make(s *scope, d *syntax.Instrument) *instrument.Instrument {
	name := d.Name.Text
	if x, ok := s.made[name]; ok {
		return x // nil while it is being made
	}
	s.made[name] = nil
	find := func(n syntax.Name) *instrument.Instrument {
		if block := s.blocks[n.Text]; block != nil {
			x := c.make(s, block)
			if x == nil {
				s.fail(c, n.Span, "E216", fmt.Sprintf("%s would be made from itself.", n.Text), "Start from an instrument of Muse, such as Violin.")
			}
			return x
		}
		return instrument.Built[n.Text]
	}
	var base *instrument.Instrument
	if d.Like.Text != "" {
		if base = find(d.Like); base == nil && s.blocks[d.Like.Text] == nil {
			c.noInstrument(s, d.Like)
		}
	}
	folder := path.Dir(strings.ReplaceAll(s.file.Name, "\\", "/"))
	s.made[name] = instrument.Define(d, base, folder, find, func(at source.Span, code, message, help string) *diag.Diagnostic {
		return s.fail(c, at, code, message, help)
	})
	return s.made[name]
}

func (s *scope) instrument(name string) *instrument.Instrument {
	if x := s.made[name]; x != nil {
		return x
	}
	return instrument.Built[name]
}

func (c *compiler) noInstrument(s *scope, name syntax.Name) {
	known := map[string]bool{}
	for n := range instrument.Built {
		known[n] = true
	}
	for n := range s.made {
		known[n] = true
	}
	help := "Check the spelling. Names start with a capital letter, such as Violin."
	if n := syntax.Closest(name.Text, known); n != "" {
		help = "Did you mean " + n + "?"
	}
	s.fail(c, name.Span, "E204", "Muse does not know the instrument "+name.Text+".", help)
}

func (c *compiler) use(s *scope, u *syntax.Use) {
	name := u.As
	if name.Text != "" {
		if why := syntax.Taken(name.Text); why != "" {
			s.fail(c, name.Span, "E203", fmt.Sprintf("%q cannot be a short name, because %s.", name.Text, why), "Choose another, such as vi.")
			// Keep the name all the same, so that its notes are not reported too.
		}
	}
	if u.File {
		c.useFile(s, u)
		return
	}
	(&builder{compiler: c, s: s}).setup(u) // also of a player who does not play yet
	if s.instrument(u.What.Text) == nil {
		c.noInstrument(s, u.What)
		// Keep the name, so that notes for it are not reported too.
	}
	if name.Text == "" {
		name = u.What
	}
	if old := s.uses[name.Text]; old != nil {
		help := "Choose another short name for " + u.What.Text + "."
		for _, short := range []string{"va", "vc", "cb", "vi", "pf", "fl", "ob", "cl", "gt", "tpt", "hn"} {
			if shortNames[short] == u.What.Text && s.uses[short] == nil {
				help = "Choose another short name for " + u.What.Text + ", such as " + short + "."
				break
			}
		}
		s.fail(c, name.Span, "E202", fmt.Sprintf("%q already means %s, from line %d.", name.Text, old.What.Text, s.file.Line(old.Span.Start)), help).Mark("used again").See(s.file, old.Span, "the first")
		return
	}
	s.uses[name.Text] = u
}

func nickname(u *syntax.Use) string {
	if u.As.Text != "" {
		return u.As.Text
	}
	return path.Base(u.What.Text)
}

// InFolder reports whether a file name stays inside the folder it starts from. People share
// pieces, so a name must not reach other folders, drives or computers: on Windows, only
// opening \\server\file already sends that server a login. The rule is the same everywhere.
func InFolder(name string) bool {
	return !strings.ContainsAny(name, `\:`) && filepath.IsLocal(filepath.FromSlash(name))
}

func (c *compiler) useFile(s *scope, u *syntax.Use) {
	if !InFolder(u.What.Text) {
		s.files[nickname(u)] = nil
		s.fail(c, u.What.Span, "E209", "Muse only uses files in the folder of this piece, or in folders inside it.", "Copy the file there, then write its name: use \"patterns/basic\"")
		return
	}
	name := path.Join(path.Dir(strings.ReplaceAll(s.file.Name, "\\", "/")), u.What.Text+".muse")
	nick := nickname(u)
	s.files[nick] = nil // until it is read
	if c.loading[name] {
		s.fail(c, u.What.Span, "E205", "These files use each other in a circle.", "Move what both need into a third file.")
		return
	}
	other := c.loaded[name]
	if other == nil {
		if len(c.loaded)+len(c.loading) >= maxFiles {
			if !c.full {
				s.fail(c, u.What.Span, "E802", "This piece uses too many files.", fmt.Sprintf("Muse allows %d. Check whether files use each other.", maxFiles))
			}
			c.full = true
			return
		}
		text, err := "", fmt.Errorf("no loader")
		if c.load != nil {
			text, err = c.load(name)
		}
		if err != nil {
			help := "The place is counted from the file you are writing."
			if strings.HasPrefix(u.What.Text, "packages/") {
				help = "If it belongs to a package, get it with: muse package fetch"
			}
			s.fail(c, u.What.Span, "E205", fmt.Sprintf("There is no file \"%s.muse\".", u.What.Text), help)
			return
		}
		c.loading[name] = true
		other = c.scope(syntax.Parse(source.New(name, text), c.diags))
		delete(c.loading, name)
		c.loaded[name] = other
	}
	s.files[nick] = other.patterns
	for n, e := range other.ensembles {
		if s.ensembles[n] == nil {
			s.ensembles[n] = e
		}
	}
	for n, i := range other.made {
		if s.made[n] == nil {
			s.made[n] = i
		}
	}
}

func (c *compiler) music(f *syntax.File, s *scope) *ir.Music {
	m := &ir.Music{Pieces: []*ir.Piece{}}
	comps := map[string]*syntax.Composition{}
	var main *syntax.Main
	for _, d := range f.Decls {
		if x, ok := d.(*syntax.Composition); ok {
			if old := comps[x.Name.Text]; old != nil {
				s.fail(c, x.Name.Span, "E202", fmt.Sprintf("%q is already a composition, from line %d.", x.Name.Text, s.file.Line(old.Span.Start)), "Choose another name.").Mark("the second").See(s.file, old.Name.Span, "the first")
			}
			comps[x.Name.Text] = x
		}
	}
	on := map[string]string{} // compositions that main gives an instrument
	for _, d := range f.Decls {
		x, ok := d.(*syntax.Main)
		if !ok {
			continue
		}
		if main != nil {
			s.fail(c, x.Span, "E202", fmt.Sprintf("There is already a main, on line %d.", s.file.Line(main.Span.Start)), "Put everything in one main { }.").Mark("the second").See(s.file, main.Span, "the first")
			continue
		}
		main, on = x, chosen(x, comps)
	}
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *syntax.Composition:
			m.Pieces = append(m.Pieces, c.piece(s, x, on[x.Name.Text]))
		case *syntax.Pattern:
			c.checkPattern(s.patterns[x.Name.Text])
		}
	}
	if main != nil {
		(&mainReader{compiler: c, s: s, comps: comps, music: m, on: on}).read(main)
	}
	return m
}
