package lsp

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/models"
	"musicalang/internal/sounds"
)

// shelf is a small server with recordings and a model, in place of the real ones.
func shelf(t *testing.T) (files map[string]string) {
	t.Helper()
	files = map[string]string{"/kazoo.wav": "buzz", "/kazoo-large.wav": "buzz buzz buzz", "/model.onnx": "a model that knows much"}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow.wav" {
			_, _ = w.Write([]byte("s"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		text, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(text))
	}))
	t.Cleanup(web.Close)
	file := func(name string) sounds.File {
		text := files["/"+name]
		if text == "" {
			text = "slow"
		}
		sum := sha256.Sum256([]byte(text))
		return sounds.File{Path: name, Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:])}
	}
	source := sounds.Source{Name: "Toys", Author: "Anna", Licence: "CC0", Page: "https://example.org", Files: web.URL + "/"}
	kazoo := sounds.Instrument{Source: "toys", SFZ: "kazoo.sfz", Gain: 1, Files: []sounds.File{file("kazoo.wav")}}
	comb := kazoo // borrows its recordings
	large := kazoo
	large.Files = []sounds.File{file("kazoo-large.wav")}
	kazoo.Large = &large
	before, all := theCatalog, models.All
	theCatalog = func() *sounds.Catalog {
		return &sounds.Catalog{Sources: map[string]sounds.Source{"toys": source}, Instruments: map[string]sounds.Instrument{
			"Kazoo": kazoo, "Comb": comb, "Sloth": {Source: "toys", SFZ: "slow.sfz", Gain: 1, Files: []sounds.File{file("slow.wav")}},
		}}
	}
	models.All = []*models.Model{{Name: "ear", Use: "Hears", Title: "Ear", Author: "Ben", Licence: "MIT", Files: web.URL + "/", File: file("model.onnx")}}
	t.Cleanup(func() { theCatalog, models.All = before, all })
	t.Setenv("MUSICA_SOUNDS", filepath.Join(t.TempDir(), "sounds"))
	t.Setenv("MUSICA_MODELS", filepath.Join(t.TempDir(), "models"))
	return files
}

type listed struct {
	Instruments     []recorded
	Present, Unused string
	Folder          string
}

func (l listed) find(name string, large bool) recorded {
	i := slices.IndexFunc(l.Instruments, func(r recorded) bool { return r.Name == name && r.Large == large })
	return l.Instruments[i]
}

func TestGetAndRemoveInstruments(t *testing.T) {
	shelf(t)
	e := start(t, t.TempDir())
	look := func() (l listed) {
		t.Helper()
		e.ask("musica/instruments", object{}, &l)
		return l
	}
	l := look()
	k := l.find("Kazoo", false)
	if len(l.Instruments) != 4 || k.Ready || k.Begun || k.Size == "" || k.Author != "Anna" || k.Licence != "CC0" || !slices.Equal(k.Together, []string{"Comb"}) {
		t.Errorf("%+v", l)
	}
	e.ask("musica/getInstruments", object{"names": []string{"Kazoo"}}, nil)
	l = look()
	if k = l.find("Kazoo", false); !k.Ready || k.Size != "" || !l.find("Comb", false).Ready || l.find("Kazoo", true).Ready || !l.find("Kazoo", true).Begun {
		t.Errorf("%+v", l)
	}
	told := slices.ContainsFunc(e.kept, func(m *message) bool {
		return m.Method == "musica/download" && strings.Contains(string(m.Params), `"Kazoo"`) && strings.Contains(string(m.Params), `100`)
	})
	if !told {
		t.Error("nobody said how far it is")
	}
	e.ask("musica/getInstruments", object{"names": []string{}, "large": []string{"Kazoo"}}, nil)
	if !look().find("Kazoo", true).Ready {
		t.Error("no large version")
	}
	old := filepath.Join(l.Folder, "toys", "old.wav")
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if look().Unused == "" {
		t.Error("the old file was not seen")
	}
	e.ask("musica/removeUnused", object{}, nil)
	if _, err := os.Stat(old); err == nil || look().Unused != "" || !look().find("Kazoo", false).Ready {
		t.Error("only the old file should go")
	}
	e.ask("musica/removeInstruments", object{"names": []string{"Kazoo"}}, nil)
	l = look()
	if l.find("Kazoo", false).Begun || l.find("Kazoo", true).Begun || l.find("Comb", false).Ready || l.Present != "0 MB" {
		t.Errorf("%+v", l)
	}
	for _, bad := range []string{"all", "../x", ""} {
		if p := e.try("musica/removeInstruments", object{"names": []string{bad}}, nil); p == nil {
			t.Errorf("%q was deleted", bad)
		}
	}
}

func TestStopDownload(t *testing.T) {
	shelf(t)
	e := start(t, t.TempDir())
	e.c.write(&message{ID: []byte("77"), Method: "musica/getInstruments", Params: encode(object{"names": []string{"Sloth"}})})
	e.ask("musica/instruments", object{}, nil) // the server still answers
	e.c.notify("$/cancelRequest", object{"id": 77})
	for m := e.next("the end"); ; m = e.next("the end") {
		if string(m.ID) == "77" {
			if m.Error == nil || m.Error.Code != cancelled {
				t.Errorf("%+v", m)
			}
			return
		}
	}
}

func TestModels(t *testing.T) {
	files := shelf(t)
	e := start(t, t.TempDir())
	state := func() string {
		t.Helper()
		var l struct {
			Models []struct{ Name, State, Whole, Licence string }
		}
		e.ask("musica/models", object{}, &l)
		if len(l.Models) != 1 || l.Models[0].Name != "ear" || l.Models[0].Whole == "" || l.Models[0].Licence != "MIT" {
			t.Fatalf("%+v", l)
		}
		return l.Models[0].State
	}
	if state() != "missing" {
		t.Error(state())
	}
	good := files["/model.onnx"]
	files["/model.onnx"] = strings.ToUpper(good)
	if p := e.try("musica/getModel", object{"name": "ear"}, nil); p == nil || state() != "missing" {
		t.Error("a wrong file was kept", p)
	}
	files["/model.onnx"] = good
	e.ask("musica/getModel", object{"name": "ear"}, nil)
	e.ask("musica/getModel", object{"name": "ear"}, nil) // it is there
	if state() != "ready" {
		t.Error(state())
	}
	e.ask("musica/removeModel", object{"name": "ear"}, nil)
	if state() != "missing" {
		t.Error(state())
	}
	if p := e.try("musica/getModel", object{"name": "nose"}, nil); p == nil {
		t.Error("there is no nose")
	}
}
