package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"musicalang/internal/packages"
	"musicalang/internal/source"
	"musicalang/internal/studio"
)

// Packages from other people, as musica package gets them. Each request here is a button that
// someone pressed.

// inPiece does something long with the packages of a piece. Afterwards the mistakes are looked
// for again, because files may have come or gone.
func (s *server) inPiece(f *file, m *message, what string, work func(context.Context, *packages.Piece) (object, error)) error {
	if !f.saved {
		return refuse("Save the piece first. Packages are kept in its folder.")
	}
	folder := filepath.Dir(f.name)
	tell := s.tell(what)
	s.beside(m, func(ctx context.Context) (object, error) {
		p, err := packages.Open(folder)
		if err != nil {
			return nil, err
		}
		defer p.Close()
		p.Arrived = tell
		done, err := work(ctx, p)
		s.do(func() { s.changed(nil) })
		if err != nil {
			return nil, errors.New(packages.Plain(err.Error()))
		}
		return done, nil
	})
	return nil
}

var stateNames = map[packages.State]string{packages.Ready: "ready", packages.Missing: "missing", packages.Changed: "changed"}

// credits are who made a package, and under which licence.
func credits(a packages.About) object {
	recordings := []object{}
	for _, r := range a.Recordings {
		recordings = append(recordings, object{"in": r.In, "author": r.Author, "licence": r.License, "page": r.Page})
	}
	return object{"about": a.About, "authors": a.Authors, "licence": a.License, "page": a.Page, "recordings": recordings}
}

// packages lists what the piece uses. Nothing is downloaded.
func (s *server) packages(f *file, m *message) error {
	return s.inPiece(f, m, "", func(_ context.Context, p *packages.Piece) (object, error) {
		all, err := p.List()
		if err != nil {
			return nil, err
		}
		list := []object{}
		for _, x := range all {
			one := object{"name": x.Name, "version": x.Version, "state": stateNames[x.State], "asks": x.Asks, "from": x.From, "project": x.Project(), "use": append([]string{}, x.Use...)}
			if x.About != nil {
				one["credits"] = credits(*x.About)
			}
			list = append(list, one)
		}
		return object{"packages": list}, nil
	})
}

func (s *server) addPackage(f *file, m *message) error {
	var p struct {
		What string `json:"what"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil || p.What == "" {
		return &problem{badParams, "say which package"}
	}
	return s.inPiece(f, m, p.What, func(ctx context.Context, piece *packages.Piece) (object, error) {
		x, err := piece.Add(ctx, p.What, func(int64) {})
		if err != nil {
			return nil, err
		}
		out := object{"name": x.Now.Name, "version": x.Now.Version, "credits": credits(x.About), "left": x.Left, "size": studio.Megabytes(x.Size), "use": append([]string{}, x.Use...)}
		if x.Before != nil {
			out["before"] = x.Before.Version
			out["same"] = x.Before.Sum == x.Now.Sum
			out["moved"] = x.Before.Place() != x.Now.Place()
		}
		return out, nil
	})
}

func (s *server) fetchPackages(f *file, m *message) error {
	return s.inPiece(f, m, "packages", func(ctx context.Context, p *packages.Piece) (object, error) {
		return object{}, p.Fetch(ctx, func(string, int64) {}, func(packages.About) {}, func(string, string) {})
	})
}

func (s *server) removePackage(f *file, m *message) error {
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	return s.inPiece(f, m, "", func(_ context.Context, piece *packages.Piece) (object, error) {
		// One that only muse.toml asks for has no files yet.
		if piece.Find(p.Name) != nil {
			if err := piece.Remove(p.Name); err != nil {
				return nil, err
			}
		}
		return object{}, piece.Record(p.Name, nil)
	})
}

// usePackage gives the change that adds the use line of a package to the piece.
func (s *server) usePackage(f *file, m *message) ([]textEdit, error) {
	var p struct {
		Use string `json:"use"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return nil, &problem{badParams, err.Error()}
	}
	src, n := source.New(f.name, f.text), s.namesOf(f)
	for _, o := range n.free(s.others(f)) {
		if o.use == p.Use {
			_, line := n.nick(o)
			at, text := useLine(src, line, true)
			return []textEdit{{rangeOf(src, source.Span{Start: at, End: at}), text}}, nil
		}
	}
	return []textEdit{}, nil // the piece uses it already
}
