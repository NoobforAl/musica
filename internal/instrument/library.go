package instrument

import (
	"io/fs"
	"sort"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/library"
)

// Built are the instruments that come with Musica, by name.
var Built = map[string]*Instrument{}

// Group is one file of the library.
type Group struct {
	Name  string // such as "orchestra/strings"
	About string // its first comment
	Names []string
}

// Groups are the files that have instruments, in alphabetical order.
var Groups []Group

// Ensembles are the ensembles that come with Musica, by name.
var Ensembles = map[string]*syntax.Ensemble{}

func init() {
	// The library is part of the program and a test reads all of it, so mistakes cannot
	// happen in a release.
	files, _ := fs.Glob(library.Files, "*/*.muse")
	for _, name := range files {
		text, err := library.Files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		if err := load(name, string(text)); err != "" {
			panic("library/" + name + ": " + err)
		}
	}
}

func load(name, text string) (problem string) {
	list := &diag.List{}
	tree := syntax.Parse(source.New(name, text), list)
	fail := func(_ source.Span, code, message, _ string) *diag.Diagnostic {
		problem = code + " " + message
		return &diag.Diagnostic{}
	}
	if all := list.Sorted(); len(all) > 0 {
		return all[0].Message
	}
	about, _, _ := strings.Cut(strings.TrimPrefix(text, "// "), ".")
	g := Group{Name: strings.TrimSuffix(name, ".muse"), About: about}
	for _, d := range tree.Decls {
		switch d := d.(type) {
		case *syntax.Instrument:
			i := Define(d, nil, "", func(syntax.Name) *Instrument { return nil }, fail)
			i.Recorded = i.Name
			Built[i.Name] = i
			g.Names = append(g.Names, i.Name)
		case *syntax.Ensemble:
			Ensembles[d.Name.Text] = d
		}
	}
	if len(g.Names) > 0 {
		Groups = append(Groups, g)
		sort.Slice(Groups, func(i, j int) bool { return Groups[i].Name < Groups[j].Name })
	}
	return problem
}
