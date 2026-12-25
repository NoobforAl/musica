package packages

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const about = `name = "anna/oud"
version = "1.0.0"
authors = ["Anna"]
license = "CC0-1.0"
[[recordings]]
in = "sounds"
author = "Ben"
license = "CC-BY-4.0"
`

type entry struct {
	name, text string
	mode       fs.FileMode
}

func zipped(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode | 0o644)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func read(data []byte) (*Contents, error) { return ReadZip(bytes.NewReader(data), int64(len(data))) }

func piece(t *testing.T, folder string) *Piece {
	t.Helper()
	p, err := Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// all lists every file below a folder.
func all(t *testing.T, folder string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			name, err = filepath.Rel(folder, name)
			out = append(out, filepath.ToSlash(name))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

func TestBadZips(t *testing.T) {
	good := entry{name: AboutName, text: about}
	for name, entries := range map[string][]entry{
		"no about":           {{name: "a.muse"}},
		"out":                {good, {name: "../a.muse"}},
		"out, inside":        {good, {name: "x/../../a.muse"}},
		"absolute":           {good, {name: "/a.muse"}},
		"drive":              {good, {name: "C:/a.muse"}},
		"other computer":     {good, {name: `\\server\x\a.muse`}},
		"stream":             {good, {name: "a.muse:b.muse"}},
		"device":             {good, {name: "sounds/NUL.wav"}},
		"device with number": {good, {name: "com1.txt"}},
		"dot at the end":     {good, {name: "x./a.muse"}},
		"space at the end":   {good, {name: "x /a.muse"}},
		"two in one":         {good, {name: "a.muse"}, {name: "A.muse"}},
		"twice":              {good, {name: "a.muse"}, {name: "a.muse"}},
		"link":               {good, {name: "a.muse", text: "/etc/passwd", mode: fs.ModeSymlink}},
		"pipe":               {good, {name: "a.muse", mode: fs.ModeNamedPipe}},
		"escape sign":        {good, {name: "a\x1b[2J.muse"}},
		"turned text":        {good, {name: "a\u202e.muse"}},
		"not UTF-8":          {good, {name: "a\xff.muse"}},
		"long name":          {good, {name: strings.Repeat("a", 300) + ".muse"}},
		"no licence of wav":  {good, {name: "other/a.wav"}},
		"sf2 without one":    {good, {name: "soundsx/a.SF2"}},
	} {
		if _, err := read(zipped(t, entries...)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	many := []entry{good}
	for i := range maxFiles {
		many = append(many, entry{name: fmt.Sprint(i, ".txt")})
	}
	for name, data := range map[string][]byte{
		"not a zip": []byte("hello"), "empty": nil, "half": zipped(t, good)[:200], "many files": zipped(t, many...),
	} {
		if _, err := read(data); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A zip file can promise a small file and hold a big one, or promise a very big one.
func TestSizesInZip(t *testing.T) {
	build := func(promised uint64) []byte {
		var packed, out bytes.Buffer
		w := zip.NewWriter(&packed)
		f, _ := w.Create("x")
		_, _ = f.Write(make([]byte, 1<<20))
		_ = w.Close()
		in, _ := zip.NewReader(bytes.NewReader(packed.Bytes()), int64(packed.Len()))
		raw, _ := in.File[0].OpenRaw()
		z := zip.NewWriter(&out)
		a, _ := z.Create(AboutName)
		_, _ = a.Write([]byte(about))
		h := in.File[0].FileHeader
		h.Name, h.UncompressedSize64 = "a.txt", promised
		b, _ := z.CreateRaw(&h)
		var data bytes.Buffer
		_, _ = data.ReadFrom(raw)
		_, _ = b.Write(data.Bytes())
		_ = z.Close()
		return out.Bytes()
	}
	if _, err := read(build(1 << 40)); err == nil {
		t.Error("a very big file was taken")
	}
	c, err := read(build(10))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := piece(t, folder).Install(c, "", ""); err == nil {
		t.Error("a file was longer than promised")
	}
	if got := all(t, folder); got != "" {
		t.Error("left behind:", got)
	}
}

func TestAbout(t *testing.T) {
	for name, change := range map[string][2]string{
		"name":        {`"anna/oud"`, `"oud"`},
		"big letters": {`"anna/oud"`, `"Anna/oud"`},
		"out":         {`"anna/oud"`, `"../oud"`},
		"device":      {`"anna/oud"`, `"anna/nul"`},
		"reserved":    {`"anna/oud"`, `"musica/oud"`},
		"version":     {`"1.0.0"`, `"1.0"`},
		"licence":     {`"CC0-1.0"`, `" "`},
		"authors":     {`["Anna"]`, `[]`},
		"terminal":    {`["Anna"]`, `["\u001b[2J"]`},
		"unknown":     {`license = "CC0-1.0"`, "license = \"CC0-1.0\"\ninstall = \"run.sh\""},
		"recordings":  {`"CC-BY-4.0"`, `""`},
		"no TOML":     {`authors`, `auth ors`},
	} {
		if text := strings.Replace(about, change[0], change[1], 1); text == about {
			t.Error(name, "changes nothing")
		} else if _, err := read(zipped(t, entry{name: AboutName, text: text})); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestInstall(t *testing.T) {
	// As GitHub packs it, with things that do not belong in a package.
	data := zipped(t, entry{name: "oud-main/", mode: fs.ModeDir}, entry{name: "oud-main/package.toml", text: about}, entry{name: "oud-main/oud.muse", text: "one"},
		entry{name: "oud-main/.github/x.yml"}, entry{name: "oud-main/setup.exe", text: "bad"}, entry{name: "oud-main/LICENSE.exe", text: "bad"}, entry{name: "oud-main/LICENSE.txt.lnk", text: "bad"}, entry{name: "oud-main/sounds/a.wav", text: "wave"})
	c, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(c.Left) != "[setup.exe LICENSE.exe LICENSE.txt.lnk]" || fmt.Sprint(c.Music()) != "[oud]" {
		t.Error(c.Left, c.Music())
	}
	folder := t.TempDir()
	p := piece(t, folder)
	if err := p.Install(c, "", ""); err != nil {
		t.Fatal(err)
	}
	const want = "muse.lock packages/anna/oud/oud.muse packages/anna/oud/package.toml packages/anna/oud/sounds/a.wav"
	if got := all(t, folder); got != want {
		t.Error(got)
	}
	state := func() State {
		t.Helper()
		s, err := p.State(*p.Find("anna/oud"))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if state() != Ready {
		t.Error("not ready")
	}
	if !Inside(filepath.Join(folder, "packages/anna/oud/oud.muse")) || Inside(filepath.Join(folder, "packages/anna/other/oud.muse")) || Inside(filepath.Join(folder, "song.muse")) {
		t.Error("Inside is wrong")
	}
	// The work of a person is never lost.
	own := filepath.Join(folder, "packages/anna/oud/mine.docx")
	if err := os.WriteFile(own, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if state() != Changed || p.Install(c, "", "") == nil || p.Remove("anna/oud") == nil {
		t.Error("a new file was not noticed")
	}
	_ = os.Remove(own)
	if err := os.WriteFile(filepath.Join(folder, "packages/anna/oud/oud.muse"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if state() != Changed || p.Install(c, "", "") == nil {
		t.Error("a change was not noticed")
	}
	_ = os.WriteFile(filepath.Join(folder, "packages/anna/oud/oud.muse"), []byte("one"), 0o644)
	if err := p.Remove("anna/oud"); err != nil || all(t, folder) != "muse.lock" || len(piece(t, folder).Packages) != 0 {
		t.Error(err, all(t, folder))
	}
	// A folder that Musica did not make.
	if err := os.MkdirAll(filepath.Join(folder, "packages/anna/oud"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := p.Install(c, "", ""); err == nil {
		t.Error("a folder was replaced")
	}
}

func TestDownload(t *testing.T) {
	data := zipped(t, entry{name: AboutName, text: about}, entry{name: "oud.muse", text: "one"})
	var plain *httptest.Server
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good.zip":
			_, _ = w.Write(data)
		case "/moved.zip":
			http.Redirect(w, r, "/good.zip", http.StatusFound)
		case "/plain.zip":
			http.Redirect(w, r, plain.URL, http.StatusFound)
		case "/half.zip":
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			_, _ = w.Write(data[:50])
		case "/page":
			_, _ = w.Write([]byte("<!DOCTYPE html><p>oud"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	plain = httptest.NewServer(server.Config.Handler)
	defer plain.Close()
	open := func(folder string) *Piece {
		p := piece(t, folder)
		p.client.Transport = server.Client().Transport
		return p
	}
	get := func(p *Piece, address string) (*Contents, error) {
		c, done, err := p.Download(context.Background(), address, func(int64) {})
		if err == nil {
			t.Cleanup(done)
		}
		return c, err
	}
	folder := t.TempDir()
	p := open(folder)
	for _, bad := range []string{"/none.zip", "/half.zip", "/page", "/plain.zip"} {
		if _, err := get(p, server.URL+bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	for _, bad := range []string{plain.URL + "/good.zip", "file:///etc/passwd", "https://", strings.Replace(server.URL, "//", "//anna:secret@", 1) + "/good.zip"} {
		if _, err := get(p, bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	c, err := get(p, server.URL+"/moved.zip")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Install(c, server.URL+"/moved.zip", ""); err != nil {
		t.Fatal(err)
	}
	// On another computer there is only muse.lock.
	lock, err := os.ReadFile(filepath.Join(folder, LockName))
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, LockName), lock, 0o644); err != nil {
		t.Fatal(err)
	}
	p = open(other)
	l := p.Packages[0]
	if s, _ := p.State(l); s != Missing {
		t.Error("not missing")
	}
	if c, err = get(p, l.From); err != nil || p.Install(c, l.From, l.Sum) != nil || all(t, other) != all(t, folder) {
		t.Error(err, all(t, other))
	}
	// Now the address has something else.
	data = zipped(t, entry{name: AboutName, text: about}, entry{name: "oud.muse", text: "three"})
	third := t.TempDir()
	_ = os.WriteFile(filepath.Join(third, LockName), lock, 0o644)
	p = open(third)
	if c, err = get(p, l.From); err != nil {
		t.Fatal(err)
	}
	if err := p.Install(c, l.From, l.Sum); err == nil || all(t, third) != LockName {
		t.Error("another package was taken", err, all(t, third))
	}
}

func TestBadLocks(t *testing.T) {
	sum := strings.Repeat("a", 64)
	good := "[[package]]\nname = \"anna/oud\"\nversion = \"1.0.0\"\nfrom = \"https://example.org/a.zip\"\nsum = \"" + sum + "\"\n"
	for name, text := range map[string]string{
		"out":     strings.Replace(good, "anna/oud", "../../x", 1),
		"twice":   good + good,
		"sum":     strings.Replace(good, sum, "b", 1),
		"address": strings.Replace(good, "https:", "http:", 1),
		"file":    strings.Replace(good, "https://example.org/a.zip", `\\\\server\\x`, 1),
		"no TOML": "[[",
	} {
		folder := t.TempDir()
		if err := os.WriteFile(filepath.Join(folder, LockName), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if p, err := Open(folder); err == nil {
			p.Close()
			t.Errorf("%s: no error", name)
		}
	}
}

func TestPlain(t *testing.T) {
	if got := Plain("a\x1b[2J\nb\u202e é"); got != "a?[2J\nb? é" {
		t.Errorf("%q", got)
	}
}
