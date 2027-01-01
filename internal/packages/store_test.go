package packages

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A package that was downloaded once helps every project, and is never taken for another one.
func TestStore(t *testing.T) {
	shared := t.TempDir()
	t.Setenv("MUSICA_PACKAGES", shared)
	about := func(version string) entry {
		return entry{name: AboutName, text: "name = \"anna/oud\"\nversion = \"" + version + "\"\nabout = \"An oud\"\nauthors = [\"Anna\"]\nlicense = \"CC0-1.0\"\n"}
	}
	first := zipped(t, about("1.0.0"), entry{name: "oud.muse", text: "one"})
	other := zipped(t, about("1.0.0"), entry{name: "oud.muse", text: "two"})
	data := first
	asked := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write(data)
	}))
	address, tag := server.URL+"/oud.zip", server.URL+"/anna/oud/archive/refs/tags/v1.0.0.zip"
	open := func() *Piece {
		p := piece(t, t.TempDir())
		p.client.Transport = server.Client().Transport
		p.github = server.URL + "/"
		return p
	}
	add := func(p *Piece, what string) error {
		_, err := p.Add(context.Background(), what, func(int64) {})
		return err
	}
	music := func(p *Piece) string {
		text, _ := os.ReadFile(filepath.Join(p.root.Name(), "packages", "anna", "oud", "oud.muse"))
		return string(text)
	}
	is := func(what string, err error, p *Piece, want string, times int) {
		t.Helper()
		if err != nil || music(p) != want || asked != times {
			t.Errorf("%s: %v, %q, asked %d times", what, err, music(p), asked)
		}
	}
	files := func() (out []string) {
		_ = filepath.WalkDir(shared, func(name string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				out = append(out, filepath.Base(name))
			}
			return nil
		})
		return out
	}

	p := open()
	is("one version on GitHub", add(p, tag), p, "one", 1)
	if got := files(); len(got) != 1 || !strings.HasPrefix(got[0], "oud@1.0.0-") {
		t.Fatal("kept:", got)
	}
	data = other
	p = open()
	is("the same in a second project", add(p, tag), p, "one", 1)
	p = open()
	is("its short address, with a version", add(p, "github.com/anna/oud@1.0.0"), p, "one", 1)

	// muse.lock asks for exactly one content.
	lock := p.Packages[0]
	p = open()
	p.Packages = []Locked{lock}
	is("from muse.lock", p.getAgain(context.Background(), lock, func(int64) {}), p, "one", 1)
	lock.Sum = strings.Repeat("0", 64)
	p = open()
	p.Packages = []Locked{lock}
	if err := p.getAgain(context.Background(), lock, func(int64) {}); err == nil || music(p) != "" || asked != 2 {
		t.Error("another content was taken", err, asked)
	}

	// Another address can have something new at any time.
	data = first
	p = open()
	is("another address", add(p, address), p, "one", 3)
	data = other
	p = open()
	is("something new there", add(p, address), p, "two", 4)
	if got := files(); len(got) != 2 {
		t.Error("kept:", got)
	}

	// A damaged file is downloaded again, and nothing unfinished is left.
	for _, name := range openStore().find(tag) {
		text, _ := os.ReadFile(name)
		i := strings.Index(string(text), "oud.muse") + len("oud.muse")
		text[i] ^= 0xff
		if err := os.WriteFile(name, text, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p = open()
	is("after damage", add(p, tag), p, "two", 5)
	if slices.ContainsFunc(files(), func(name string) bool { return strings.HasPrefix(name, "part-") }) {
		t.Error("left:", files())
	}

	server.Close()
	p = open()
	is("without internet", add(p, address), p, "two", 5)
	p = open()
	if add(p, server.URL+"/none.zip") == nil {
		t.Error("a package came from nowhere")
	}
	// A store that cannot be used changes nothing else.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSICA_PACKAGES", blocked)
	again := httptest.NewTLSServer(server.Config.Handler)
	defer again.Close()
	p = open()
	p.client.Transport = again.Client().Transport
	is("without a store", add(p, again.URL+"/oud.zip"), p, "two", 6)
}
