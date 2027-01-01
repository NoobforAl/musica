package lsp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackages(t *testing.T) {
	folder := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		name = filepath.Join(folder, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	const about = "name = \"anna/runs\"\nversion = \"1.0.0\"\nauthors = [\"Anna\"]\nlicense = \"CC0-1.0\"\n"
	put("runs/package.toml", about)
	put("runs/runs.muse", "pattern Up(a) {\n    a whole\n}\n")
	put("song/muse.toml", "[project]\nname = \"Song\" # mine\n")
	e := start(t, folder)
	const text = "use \"anna/runs\"\n\ncomposition Song {\n    instrument Flute\n    measure 1 { runs.Up(C5) }\n}\n"
	song := e.open(filepath.Join(folder, "song", "song.muse"), text)
	other := e.open(filepath.Join(folder, "song", "other.muse"), "composition Other {\n    instrument Flute\n    measure 1 { C5 whole }\n}\n")
	if found := e.mistakes(song, 1); len(found) == 0 {
		t.Fatal("the package is not here yet")
	}
	in := func(uri string, more object) object {
		more["textDocument"] = object{"uri": uri}
		return more
	}
	type item struct {
		Name, Version, State, Asks string
		Use                        []string
		Credits                    *struct {
			Authors []string
			Licence string
		}
	}
	list := func() []item {
		t.Helper()
		var l struct{ Packages []item }
		e.ask("musica/packages", in(song, object{}), &l)
		return l.Packages
	}
	if got := list(); len(got) != 0 {
		t.Error(got)
	}
	var added struct {
		Name, Version, Before string
		Same                  bool
		Use                   []string
	}
	e.ask("musica/addPackage", in(song, object{"what": "../runs"}), &added)
	if added.Name != "anna/runs" || added.Version != "1.0.0" || added.Before != "" || strings.Join(added.Use, " ") != "anna/runs" {
		t.Errorf("%+v", added)
	}
	for found := e.mistakes(song, 1); len(found) > 0; found = e.mistakes(song, 1) { // it is looked at again
	}
	got := list()
	if len(got) != 1 || got[0].State != "ready" || got[0].Credits == nil || got[0].Credits.Authors[0] != "Anna" || got[0].Credits.Licence != "CC0-1.0" {
		t.Fatalf("%+v", got)
	}
	var edits []textEdit
	e.ask("musica/usePackage", in(other, object{"use": "anna/runs"}), &edits)
	if got := apply(e.texts[other], edits); !strings.HasPrefix(got, "use \"anna/runs\"\n\ncomposition") {
		t.Errorf("%s", got)
	}
	if e.ask("musica/usePackage", in(song, object{"use": "anna/runs"}), &edits); len(edits) != 0 {
		t.Error("the piece uses it already", edits)
	}
	e.ask("musica/addPackage", in(song, object{"what": "../runs"}), &added)
	if !added.Same || added.Before != "1.0.0" {
		t.Errorf("%+v", added)
	}
	if err := os.RemoveAll(filepath.Join(folder, "song", "packages")); err != nil {
		t.Fatal(err)
	}
	if got := list(); got[0].State != "missing" || got[0].Credits != nil {
		t.Errorf("%+v", got)
	}
	e.ask("musica/fetchPackages", in(song, object{}), nil)
	if got := list(); got[0].State != "ready" {
		t.Errorf("%+v", got)
	}
	put("song/packages/anna/runs/runs.muse", "pattern Up(a) {\n    a half a half\n}\n")
	if p := e.try("musica/removePackage", in(song, object{"name": "anna/runs"}), nil); p == nil || list()[0].State != "changed" {
		t.Error("what someone changed must stay", p)
	}
	put("song/packages/anna/runs/runs.muse", "pattern Up(a) {\n    a whole\n}\n")
	e.ask("musica/removePackage", in(song, object{"name": "anna/runs"}), nil)
	settings, _ := os.ReadFile(filepath.Join(folder, "song", "muse.toml"))
	if got := list(); len(got) != 0 || !strings.HasPrefix(string(settings), "[project]\nname = \"Song\" # mine\n") || strings.Contains(string(settings), "anna") {
		t.Errorf("%+v\n%s", got, settings)
	}
	for _, bad := range []string{"../none", "http://example.org/a.zip", "github.com/anna"} {
		if p := e.try("musica/addPackage", in(song, object{"what": bad}), nil); p == nil || p.Code != requestFails {
			t.Errorf("%s: %v", bad, p)
		}
	}
	e.c.notify("textDocument/didOpen", object{"textDocument": object{"uri": "untitled:Song", "version": 1, "text": text}})
	if p := e.try("musica/packages", in("untitled:Song", object{}), nil); p == nil || !strings.Contains(p.Message, "Save") {
		t.Error(p)
	}
}
