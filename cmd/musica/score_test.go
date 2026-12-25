package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const duet = `use Violin as vi
use Cello as vc
composition "Duet" {
    meter 3/4
    measure 1 {
        vi.D5 half  vi.E5 quarter
        vc.D3 half.
    }
}
`

// slowFolder is t.TempDir for files that other programs open. On Windows a virus scanner can hold
// a new file for a moment after it was deleted, and then the folder is not empty yet.
func slowFolder(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "musica-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 50 {
			if err = os.RemoveAll(folder); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Error(err)
	})
	return folder
}

// Sheet music goes out, is drawn, and comes back.
func TestSheetMusic(t *testing.T) {
	name := "verovio"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if os.Getenv("MUSICA_VEROVIO") == "" {
		path, err := filepath.Abs(filepath.Join("..", "..", "engine", "build", "release", name))
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("MUSICA_VEROVIO", path)
	}
	_, err := os.Stat(os.Getenv("MUSICA_VEROVIO"))
	built := err == nil
	t.Chdir(slowFolder(t))
	if err := os.WriteFile("duet.muse", []byte(duet), 0o600); err != nil {
		t.Fatal(err)
	}
	guitar := "use Guitar as gt\ncomposition G {\n    measure 1 { gt. chord E2 B2 E3 half  G3 half }\n}\n"
	if err := os.WriteFile("guitar.muse", []byte(guitar), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() { // the tablature shows the same notes, so they are not read twice
		b, err := os.ReadFile("again.muse")
		if text := string(b); err != nil || strings.Count(text, "G3") != 1 || strings.Contains(text, "also") {
			t.Error(err, text)
		}
	}()
	if err := os.WriteFile("broken.xml", []byte("<score"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		verovio bool
		args    string
		code    int
		want    string
	}{
		{false, "export musicxml duet.muse", 0, "Wrote duet.musicxml"},
		{false, "export musicxml duet.muse cello.musicxml --only vc --concert", 0, "Wrote cello.musicxml"},
		{false, "export musicxml guitar.muse --fingers", 0, "Wrote guitar.musicxml"},
		{false, "import guitar.musicxml again.muse", 0, "Wrote again.muse"},
		{true, "score guitar.muse --fingers", 0, "Wrote guitar.html"},
		{false, "export musicxml duet.muse --only", 2, "--only alto,tenor"},
		{false, "export musicxml duet.muse --only flute", 1, "flute"},
		{false, "export musicxml duet.muse --volume 50%", 2, "only takes the options"},
		{false, "import duet.musicxml", 1, "duet.muse is already there"},
		{false, "import duet.musicxml back.muse", 0, "Wrote back.muse"},
		{false, "check back.muse", 0, ""},
		{false, "export midi duet.muse", 0, "Wrote duet.mid"},
		{false, "import duet.mid played.muse --grid eighth", 0, "Wrote played.muse"},
		{false, "check played.muse", 0, ""},
		{false, "import duet.mid other.muse --grid lots", 1, "duet.mid"},
		{false, "import duet.musicxml other.muse --grid eighth", 2, "only for MIDI"},
		{false, "import duet.pdf", 2, "MusicXML"},
		{false, "import broken.xml", 1, "not a correct XML file"},
		{false, "import missing.xml", 1, "missing.xml"},
		{false, "import duet.musicxml song.txt", 2, "end with .muse"},
		{false, "import", 2, "musica import song.musicxml"},
		{false, "score duet.muse duet.pdf", 2, ".html"},
		{true, "score duet.muse", 0, "Wrote duet.html"},
		{true, "score duet.muse pen.html --handwritten", 0, "Wrote pen.html"},
		{true, "score duet.muse duet.svg --only vi", 0, "Wrote duet.svg"},
	} {
		if c.verovio && !built {
			continue
		}
		var out bytes.Buffer
		if code := run(strings.Fields(c.args), &out, &out); code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("musica %s gave %d:\n%s", c.args, code, out.String())
		}
	}
	back, err := os.ReadFile("back.muse")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"Duet"`, "D5 half", "D3 half."} {
		if !strings.Contains(string(back), want) {
			t.Errorf("no %s in the imported piece:\n%s", want, back)
		}
	}
	if built {
		pen, err := os.ReadFile("pen.html")
		if err != nil || !strings.Contains(string(pen), "page hand") {
			t.Errorf("not handwritten: %v", err)
		}
	}
	if _, err := os.Stat("broken.muse"); err == nil {
		t.Error("a broken file left a piece behind")
	}
}
