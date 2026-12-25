package sounds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

// shop is a small catalog on a server of its own.
func shop(t *testing.T, answer http.HandlerFunc) (*Catalog, string) {
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	file := func(path, text string) File { return File{Path: path, Size: int64(len(text)), SHA256: sum(text)} }
	c := &Catalog{
		Sources: map[string]Source{"s": {Files: server.URL + "/"}},
		Instruments: map[string]Instrument{
			"Flute": {Source: "s", SFZ: "f.sfz", Files: []File{file("f1.wav", "f1.wav"), file("LICENSE", "LICENSE")}},
			"Oboe":  {Source: "s", SFZ: "o.sfz", Files: []File{file("o1.wav", "o1.wav"), file("LICENSE", "LICENSE")}},
			"Piano": {
				Source: "s", SFZ: "p.sfz", Files: []File{file("p1.wav", "p1.wav")},
				Large: &Instrument{Source: "s", SFZ: "large.sfz", Files: []File{file("p1.wav", "p1.wav"), file("p2.wav", "p2.wav")}},
			},
		},
	}
	return c, folderFor(t)
}

// folderFor is like t.TempDir, but it is patient: on Windows a virus scanner can hold a file
// for a moment after it was deleted.
func folderFor(t *testing.T) string {
	folder, err := os.MkdirTemp("", "musica-sounds-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 50 {
			if err = os.RemoveAll(folder); err == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Error(err)
	})
	return folder
}

func named(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(strings.TrimPrefix(r.URL.Path, "/")))
}

func (c *Catalog) all(t *testing.T, folder string, steps []Step) {
	t.Helper()
	for _, s := range steps {
		if err := c.Get(context.Background(), folder, s.Name, s.Files, func(int64) {}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLostConnections(t *testing.T) {
	pause, quiet = time.Millisecond, 100*time.Millisecond
	defer func() { pause, quiet = time.Second, 30*time.Second }()
	var asked atomic.Int32
	c, folder := shop(t, func(w http.ResponseWriter, r *http.Request) {
		switch asked.Add(1) {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2: // it begins, and then nothing more comes
			w.Header().Set("Content-Length", "6")
			_, _ = w.Write([]byte("p"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			named(w, r)
		}
	})
	c.all(t, folder, []Step{{"Piano", c.Instruments["Piano"].Files}})
	if asked.Load() != 3 {
		t.Error("asked", asked.Load())
	}
	asked.Store(-100)
	c2, folder := shop(t, func(w http.ResponseWriter, _ *http.Request) { asked.Add(1); w.WriteHeader(http.StatusBadGateway) })
	if err := c2.Get(context.Background(), folder, "Piano", c2.Instruments["Piano"].Files, func(int64) {}); err == nil || asked.Load() != -96 {
		t.Error(err, asked.Load())
	}
}

func TestUpdate(t *testing.T) {
	c, folder := shop(t, named)
	place := func(name string) string { return filepath.Join(folder, "s", name) }
	there := func(name string) bool { _, err := os.Stat(place(name)); return err == nil }

	// The large version counts when all of it is there.
	c.all(t, folder, []Step{{"Piano", c.Instruments["Piano"].Files}, {"Flute", c.Instruments["Flute"].Files[:1]}})
	if c.largest(folder).Instruments["Piano"].SFZ != "p.sfz" {
		t.Error("the large piano is not complete")
	}
	if err := c.Want(folder, []string{"Piano", "Oboe"}, true); err != nil {
		t.Fatal(err)
	}
	// One file is damaged, one instrument was never finished, and one was wanted only in part.
	if err := os.WriteFile(place("p1.wav"), []byte("p1-wav"), 0o644); err != nil {
		t.Fatal(err)
	}
	damaged, err := c.Check(context.Background(), folder, func(int64) {})
	if err != nil || len(damaged) != 1 || damaged[0] != place("p1.wav") {
		t.Fatal(damaged, err)
	}
	steps, err := c.Update(folder, damaged)
	if err != nil {
		t.Fatal(err)
	}
	c.all(t, folder, steps)
	for _, name := range []string{"p1.wav", "p2.wav", "o1.wav", "LICENSE"} {
		if !there(name) {
			t.Error("no", name)
		}
	}
	if damaged, _ := c.Check(context.Background(), folder, func(int64) {}); len(damaged) > 0 {
		t.Error(damaged)
	}
	if c.largest(folder).Instruments["Piano"].SFZ != "large.sfz" {
		t.Error("the large piano is not used")
	}
	if steps, _ := c.Update(folder, nil); len(steps) > 0 {
		t.Error("not up to date:", steps)
	}

	// Files of an older version are found, and nothing else.
	if err := os.WriteFile(place("old.wav"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := c.Unused(folder)
	if err != nil || len(old) != 1 || old[0].Place != place("old.wav") {
		t.Fatal(old, err)
	}
	if err := c.Clean(folder, old); err != nil || there("old.wav") {
		t.Error("the old file is still there", err)
	}

	// The licence stays as long as someone needs it.
	if _, _, err := c.Remove(folder, []string{"Oboe"}); err != nil || there("o1.wav") || !there("LICENSE") || !there("f1.wav") {
		t.Error("wrong files after remove", err)
	}
	if steps, _ := c.Update(folder, nil); len(steps) > 0 {
		t.Error("what was removed comes back:", steps)
	}
}
