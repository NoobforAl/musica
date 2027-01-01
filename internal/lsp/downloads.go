package lsp

import (
	"context"
	"encoding/json"
	"errors"

	"musicalang/internal/diag"
	"musicalang/internal/models"
	"musicalang/internal/sounds"
	"musicalang/internal/studio"
)

// Recorded instruments and models that a person can download. Nothing comes by itself: each
// request here is a button that someone pressed.

// theCatalog is another one in tests, so that they download nothing.
var theCatalog = sounds.Load

// beside does something long while the editor goes on, and answers at the end. The editor can
// cancel it.
func (s *server) beside(m *message, work func(context.Context) (object, error)) {
	ctx, stop := context.WithCancel(context.Background())
	id := string(m.ID)
	s.stops[id] = stop
	go func() {
		done, err := work(ctx)
		s.do(func() {
			gone := ctx.Err() != nil
			stop()
			delete(s.stops, id)
			var said *problem
			switch {
			case err == nil:
				s.answer(m.ID, done, nil)
			case gone:
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			case errors.As(err, &said):
				s.answer(m.ID, nil, said)
			default:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			}
		})
	}()
}

// tell reports how far a download is, but not every byte.
func (s *server) tell(name string) func(got, total int64) {
	shown := int64(-1)
	return func(got, total int64) {
		if now := min(100*got/max(total, 1), 100); total > 0 && now != shown {
			shown = now
			s.notify("musica/download", object{"instrument": name, "percent": now})
		}
	}
}

// ---- Instruments ----

// getSounds downloads the recordings that a piece needs.
func (s *server) getSounds(f *file, m *message) error {
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	wanted, err := studio.Needed(c.Music, folder)
	if err != nil {
		return refuse("%s", err)
	}
	var steps []sounds.Step
	for _, name := range sortedKeys(wanted) {
		steps = append(steps, sounds.Step{Name: name, Files: wanted[name]})
	}
	return s.download(m, func(context.Context, *sounds.Catalog, string) ([]sounds.Step, error) { return steps, nil }, func() object { return object{} })
}

// download gets recordings. find says what to download, and may take long.
func (s *server) download(m *message, find func(context.Context, *sounds.Catalog, string) ([]sounds.Step, error), answer func() object) error {
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	s.beside(m, func(ctx context.Context) (object, error) {
		catalog := theCatalog()
		steps, err := find(ctx, catalog, folder)
		if err != nil {
			return nil, err
		}
		var total, got int64
		for _, x := range steps {
			total += sounds.Size(x.Files)
		}
		for _, x := range steps {
			tell := s.tell(x.Name)
			err := catalog.Get(ctx, folder, x.Name, x.Files, func(size int64) {
				got += size
				tell(got, total)
			})
			if err != nil {
				return nil, err
			}
		}
		return answer(), nil
	})
	return nil
}

// recorded is one instrument in the list. With Large it is the version with many more
// recordings.
type recorded struct {
	Name     string   `json:"name"`
	Large    bool     `json:"large"`
	Ready    bool     `json:"ready"`
	Begun    bool     `json:"begun"`          // some of it is here
	Size     string   `json:"size,omitempty"` // what must still be downloaded
	Whole    string   `json:"whole"`          // the size of all of it
	Together []string `json:"together"`       // who else loses the sound if this one is deleted
	From     string   `json:"from"`           // the library
	Author   string   `json:"author"`
	Licence  string   `json:"licence"`
	Page     string   `json:"page"`
	Changes  string   `json:"changes,omitempty"`
}

// instruments lists the recorded instruments, for a person who wants to choose some.
func (s *server) instruments() (any, error) {
	folder, err := sounds.Folder()
	if err != nil {
		return nil, refuse("%s", err)
	}
	catalog := theCatalog()
	list := []recorded{}
	for _, name := range catalog.Names() {
		i := catalog.Instruments[name]
		from := catalog.Sources[i.Source]
		one := func(large bool) {
			all, missing := i.All(large), catalog.Lacks(folder, name, large)
			needed := 0
			for _, f := range all {
				if f.Text == "" {
					needed++
				}
			}
			x := recorded{
				Name: name, Large: large, Ready: len(missing) == 0, Begun: len(missing) < needed, Whole: studio.Megabytes(sounds.Size(all)),
				Together: append([]string{}, catalog.Together([]string{name})...),
				From:     from.Name, Author: from.Author, Licence: from.Licence, Page: from.Page, Changes: from.Changes,
			}
			if !x.Ready {
				x.Size = studio.Megabytes(sounds.Size(missing))
			}
			list = append(list, x)
		}
		one(false)
		if i.Large != nil {
			one(true)
		}
	}
	answer := object{"instruments": list, "present": studio.Megabytes(catalog.Present(folder)), "folder": folder}
	if old, err := catalog.Unused(folder); err == nil && len(old) > 0 {
		answer["unused"] = studio.Megabytes(sizeOf(old))
	}
	return answer, nil
}

func sizeOf(old []sounds.Old) (total int64) {
	for _, o := range old {
		total += o.Size
	}
	return total
}

// getInstruments downloads whole instruments.
func (s *server) getInstruments(m *message) error {
	var p struct {
		Names []string `json:"names"`
		Large []string `json:"large"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	catalog := theCatalog()
	names, err := catalog.Find(p.Names)
	if err != nil {
		return refuse("%s", err)
	}
	large, err := catalog.Find(p.Large)
	if err != nil {
		return refuse("%s", err)
	}
	return s.download(m, func(_ context.Context, catalog *sounds.Catalog, folder string) (steps []sounds.Step, err error) {
		for _, list := range [][]string{names, large} {
			for _, name := range list {
				steps = append(steps, sounds.Step{Name: name, Files: catalog.Lacks(folder, name, len(steps) >= len(names))})
			}
		}
		return steps, errors.Join(catalog.Want(folder, names, false), catalog.Want(folder, large, true))
	}, func() object { return object{} })
}

// updateInstruments checks all recordings that are there, and brings what is new or damaged.
func (s *server) updateInstruments(m *message) error {
	changed := 0
	return s.download(m, func(ctx context.Context, catalog *sounds.Catalog, folder string) ([]sounds.Step, error) {
		damaged, err := catalog.Check(ctx, folder, func(int64) {})
		if err != nil {
			return nil, err
		}
		steps, err := catalog.Update(folder, damaged)
		changed = len(steps)
		return steps, err
	}, func() object { return object{"changed": changed} })
}

// removeInstruments deletes the recordings of some instruments. Unlike in a terminal, all of
// them at once is not possible here.
func (s *server) removeInstruments(m *message) error {
	var p struct {
		Names []string `json:"names"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	catalog := theCatalog()
	for _, name := range p.Names {
		if _, known := catalog.Instruments[name]; !known {
			return refuse("There is no recorded sound for %s.", name)
		}
	}
	s.beside(m, func(context.Context) (object, error) {
		freed, _, err := catalog.Remove(folder, p.Names)
		return object{"freed": studio.Megabytes(freed)}, err
	})
	return nil
}

// removeUnused deletes what older versions of Musica and stopped downloads left.
func (s *server) removeUnused(m *message) error {
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	s.beside(m, func(context.Context) (object, error) {
		catalog := theCatalog()
		old, err := catalog.Unused(folder)
		if err == nil {
			err = catalog.Clean(folder, old)
		}
		return object{"freed": studio.Megabytes(sizeOf(old))}, err
	})
	return nil
}

// ---- Models ----

func listModels() (any, error) {
	folder, err := models.Folder()
	if err != nil {
		return nil, refuse("%s", err)
	}
	list := []object{}
	for _, x := range models.All {
		state := map[models.State]string{models.Missing: "missing", models.Begun: "begun", models.Damaged: "damaged", models.Ready: "ready"}[x.State(folder)]
		list = append(list, object{
			"name": x.Name, "use": x.Use, "title": x.Title, "author": x.Author, "licence": x.Licence, "page": x.Page, "changes": x.Changes,
			"state": state, "whole": studio.Megabytes(x.File.Size), "size": studio.Megabytes(x.Left(folder)),
		})
	}
	return object{"models": list}, nil
}

// model reads which model a request is about.
func model(m *message) (*models.Model, string, error) {
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return nil, "", &problem{badParams, err.Error()}
	}
	x := models.Find(p.Name)
	if x == nil {
		return nil, "", refuse("There is no model %s.", p.Name)
	}
	folder, err := models.Folder()
	if err != nil {
		return nil, "", refuse("%s", err)
	}
	return x, folder, nil
}

// getModel downloads a model. One that is here is checked first.
func (s *server) getModel(m *message) error {
	x, folder, err := model(m)
	if err != nil {
		return err
	}
	s.beside(m, func(ctx context.Context) (object, error) {
		if x.Whole(folder) {
			return object{}, nil
		}
		tell := s.tell(x.Name)
		return object{}, x.Get(ctx, folder, func(have int64) { tell(have, x.File.Size) })
	})
	return nil
}

func (s *server) removeModel(m *message) error {
	x, folder, err := model(m)
	if err != nil {
		return err
	}
	s.beside(m, func(context.Context) (object, error) {
		freed, err := x.Remove(folder)
		return object{"freed": studio.Megabytes(freed)}, err
	})
	return nil
}
