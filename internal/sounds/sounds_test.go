package sounds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCatalog(t *testing.T) {
	c := Load()
	for _, name := range c.Names() {
		i := c.Instruments[name]
		s, ok := c.Sources[i.Source]
		if !ok || s.Name == "" || s.Author == "" || s.Licence == "" || !strings.HasPrefix(s.Files, "https://") || !strings.HasSuffix(s.Files, "/") {
			t.Errorf("%s: the source is not complete", name)
		}
		described := false
		for _, f := range i.Files {
			described = described || f.Path == i.SFZ
			if !filepath.IsLocal(filepath.FromSlash(f.Path)) || f.Size <= 0 || len(f.SHA256) != 64 {
				t.Errorf("%s: wrong file %+v", name, f)
			}
			if f.Text != "" && (int64(len(f.Text)) != f.Size || sum(f.Text) != f.SHA256) {
				t.Errorf("%s: %s does not match its sum", name, f.Path)
			}
		}
		if !described || i.Gain <= 0 {
			t.Errorf("%s has no sound file or gain", name)
		}
	}
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestGet(t *testing.T) {
	var files sync.Map // the server reads it while the test changes it
	files.Store("/a/one #1.wav", "first")
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		text, ok := files.Load(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(text.(string)))
	}))
	defer server.Close()
	file := func(path, text string) File { return File{Path: path, Size: int64(len(text)), SHA256: sum(text)} }
	own := file("b.sfz", "own")
	own.Text = "own"
	c := &Catalog{
		Sources: map[string]Source{"s": {Files: server.URL + "/"}},
		Instruments: map[string]Instrument{"X": {Source: "s", SFZ: "b.sfz", Files: []File{
			file("a/one #1.wav", "first"), file("a/two.wav", "second"), own,
		}}},
	}
	folder := t.TempDir()
	get := func() error {
		return c.Get(context.Background(), folder, "X", c.Instruments["X"].Files, func(int64) {})
	}

	files.Store("/a/two.wav", "sec0nd") // same length, wrong content
	if err := get(); err == nil || !strings.Contains(err.Error(), "not the file that was expected") {
		t.Fatal(err)
	}
	if len(c.Missing(folder, "X")) == 0 {
		t.Error("ready with a wrong file")
	}
	files.Store("/a/two.wav", "second and much more")
	if err := get(); err == nil {
		t.Error("a file that is too long was accepted")
	}
	files.Store("/a/two.wav", "second")
	if err := get(); err != nil {
		t.Fatal(err)
	}
	if missing := c.Missing(folder, "X"); len(missing) > 0 {
		t.Error("still missing:", missing)
	}
	before := asked.Load()
	if err := get(); err != nil || asked.Load() != before {
		t.Error("downloaded again")
	}
	if left, _ := filepath.Glob(filepath.Join(folder, "s", "*", "part-*")); len(left) > 0 {
		t.Error("left behind:", left)
	}

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Get(stopped, t.TempDir(), "X", c.Instruments["X"].Files, func(int64) {}); err == nil {
		t.Error("went on after a stop")
	}
}
