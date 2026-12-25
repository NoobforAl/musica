package lsp

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"

	"musicalang/internal/analysis"
	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
)

// The deep check: how the music is built. It runs only when the user asks for it.

type styleName struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

type judged struct {
	Piece    string             `json:"piece"`
	Key      analysis.Key       `json:"key"`
	Ratings  []ratingView       `json:"ratings"`
	Tension  []tensionView      `json:"tension"`
	Sections []analysis.Section `json:"sections"`
	Limits   []string           `json:"limits"`
}

type ratingView struct {
	Subject string `json:"subject"`
	Value   *int   `json:"value"` // nil if there is not enough music to say
	About   string `json:"about"` // what it is based on, or what is missing
}

type tensionView struct {
	analysis.Tension
	Place *location `json:"place,omitempty"` // of the first note, or where its pattern is used
	Note  *int      `json:"note,omitempty"`  // the first byte of that note, if it is in this file
}

// settingsOf reads muse.toml for a file.
func settingsOf(f *file) (*project.Project, error) {
	if !f.saved {
		return &project.Project{}, nil
	}
	set, err := project.Find(filepath.Dir(f.name))
	if err != nil {
		return nil, refuse("%s", diag.Clean(err.Error()))
	}
	return set, nil
}

// styles are those to choose from, and the one that the project wants.
func (s *server) styles(f *file) (any, error) {
	set, err := settingsOf(f)
	if err != nil {
		return nil, err
	}
	all := []styleName{}
	for _, name := range analysis.Styles() {
		all = append(all, styleName{name, analysis.About(name)})
	}
	usual := set.Judging().Style
	if usual == "" {
		usual = "general"
	}
	return object{"styles": all, "usual": usual}, nil
}

func (s *server) deep(f *file, m *message) error {
	var p struct {
		Style string `json:"style"` // empty for the one in muse.toml
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	if p.Style != "" && !slices.Contains(analysis.Styles(), p.Style) {
		return &problem{badParams, "there is no such style"}
	}
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	if len(c.Music.Pieces) == 0 {
		return refuse("There is no composition in this file, so there is nothing to check.")
	}
	set, err := settingsOf(f)
	if err != nil {
		return err
	}
	version := f.version
	ctx, end := s.newest(m, "deep "+f.uri)
	go func() {
		found := &diag.List{}
		var reports []*analysis.Report
		var err error
		if broken := s.safely(func() { reports, err = studio.Deep(ctx, c.Music, set, p.Style, found) }); broken != nil {
			err = broken
		}
		s.do(func() {
			switch {
			case end():
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			case err != nil:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			default:
				s.answer(m.ID, s.judgement(c, version, reports, found), nil)
			}
		})
	}()
	return nil
}

func (s *server) judgement(c *studio.Checked, version int, reports []*analysis.Report, found *diag.List) object {
	out, style := []judged{}, ""
	for _, r := range reports {
		style = r.Style
		j := judged{Piece: diag.Clean(r.Piece), Key: r.Key, Ratings: []ratingView{}, Tension: []tensionView{}, Sections: r.Sections, Limits: append([]string{}, r.Limits...)}
		for i := range j.Sections {
			j.Sections[i].Name = diag.Clean(j.Sections[i].Name)
		}
		for _, x := range r.Ratings {
			about := x.Why
			if x.Value != nil {
				about = r.About(x)
			}
			j.Ratings = append(j.Ratings, ratingView{x.Subject, x.Value, diag.Clean(about)})
		}
		for _, t := range r.Tension {
			j.Tension = append(j.Tension, s.tensionAt(c, t))
		}
		out = append(out, j)
	}
	findings := []diagnostic{}
	for _, d := range found.Sorted() {
		findings = append(findings, s.diagnostic(c, d))
	}
	// A change in any of these makes the result an old one.
	files := []string{}
	for _, name := range slices.Sorted(maps.Keys(c.Music.Sources)) {
		files = append(files, s.address(name))
	}
	return object{"version": version, "style": style, "pieces": out, "findings": findings, "files": files}
}

func (s *server) tensionAt(c *studio.Checked, t analysis.Tension) tensionView {
	v := tensionView{Tension: t}
	place := func(o ir.Origin) (*source.File, *location) {
		file := c.Music.Sources[o.File]
		if file == nil {
			return nil, nil
		}
		l := s.location(file, o.Span)
		return file, &l
	}
	file, l := place(t.Place.Origin)
	v.Place = l
	if file != nil && file == c.File.Source {
		v.Note = &t.Place.Origin.Start
	}
	if call := t.Place.Call; call != nil {
		if _, l := place(call.Origin); l != nil {
			v.Place = l
		}
	}
	return v
}
