package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const twoPieces = `composition One {
    instrument Flute
    tempo 240
    fff
    measure 1 { C5 D5 E5 F5 }
    measure 2 { G5 whole }
}

composition Two {
    instrument DrumKit
    measure 1 { kick snare kick snare }
}
`

func TestListening(t *testing.T) {
	name := "musica-engine"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path, err := filepath.Abs(filepath.Join("..", "..", "engine", "build", "release", name))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("MUSICA_ENGINE") == "" {
		t.Setenv("MUSICA_ENGINE", path)
	}
	_, err = os.Stat(os.Getenv("MUSICA_ENGINE"))
	built := err == nil
	t.Setenv("MUSICA_SOUNDS", slowFolder(t))
	t.Setenv("MUSICA_SILENT", "1")
	t.Chdir(slowFolder(t))
	if err := os.WriteFile("two.muse", []byte(twoPieces), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("bad.muse", []byte("composition X {\nmeasure 1 { C4 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		engine bool
		args   string
		code   int
		want   string
	}{
		{false, "export midi two.muse", 1, `--piece "One" or --piece "Two"`},
		{false, "export midi two.muse --piece One", 0, "Wrote two.mid"},
		{false, "export midi two.muse --piece Three", 1, "no piece called Three"},
		{false, "export midi two.muse one.mid --piece=Two", 0, "Wrote one.mid"},
		{false, "export mp3 two.muse", 2, "Write the format"},
		{false, "export midi", 2, "such as song.muse"},
		{false, "export midi two.muse --piece", 2, "missing after --piece"},
		{false, "render two.muse x.txt --piece One", 2, "must end with .wav"},
		{false, "render two.muse --piece One --from 9", 1, "no measure 9. The last one is 2"},
		{false, "render two.muse --volume loud", 2, "--volume 70%"},
		{false, "render two.muse --fast", 2, "unknown option --fast"},
		{false, "play two.muse x.wav --piece One", 2, "needs a .muse file"},
		{false, "play bad.muse", 1, "error"},
		{false, "sounds", 0, "To download"},
		{false, "sounds credits", 0, "derived from the one by kinwie on that page\n  The licence: https://creativecommons.org/licenses/by/3.0/"},
		{false, "sounds", 0, "musica sounds get Piano --large"},
		{false, "sounds update", 0, "no recordings on this computer yet"},
		{false, "sounds get Violin --large", 2, "large version"},
		{false, "sounds get Violin --big", 2, "unknown option --big"},
		{false, "sounds get", 2, "musica sounds remove unused"},
		{false, "sounds remove all", 2, "delete this folder"},
		{false, "sounds remove Kazoo", 2, "no recorded sound for Kazoo"},
		{false, "sounds remove unused", 0, "nothing to delete"},
		{false, "sounds get Kazoo", 2, "no recorded sound for Kazoo"},
		{true, "render two.muse --piece One", 0, "Wrote two.wav"},
		{true, "render two.muse two.mp3 --piece One --from 2", 0, "Wrote two.mp3"},
		{false, "render two.muse --loudness loud", 2, "--loudness -16"},
		{false, "loudness two.muse --players", 2, "only a .muse file"},
		{false, "play two.muse --piece One --loudness -14", 2, "for musica render"},
		{false, "export midi two.muse --room hall", 2, "only takes the options"},
		{true, "render two.muse loud.wav --piece One --volume 1000%", 0, "try: --volume "},
		{true, "render two.muse as.wav --piece One --loudness streaming --players", 0, "Loudness: -14.0 LUFS"},
		{true, "loudness two.muse --piece One", 0, "Highest peak"},
		{true, "render two.muse no/x.wav --piece One", 1, "cannot write"},
		{true, "play two.muse --piece One --from 2", 0, "Playing One"},
	} {
		if c.engine && !built {
			continue
		}
		var out bytes.Buffer
		code := 0
		if args := strings.Fields(c.args); args[0] == "play" {
			code = play(args[1:], strings.NewReader(""), &out, &out)
		} else {
			code = run(args, &out, &out)
		}
		if code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("musica %s: code %d, want %d %q\n%s", c.args, code, c.code, c.want, &out)
		}
	}
	if built {
		var out bytes.Buffer
		if play([]string{"two.muse", "--piece", "One"}, strings.NewReader("\nx\n2\n\nq\n"), &out, &out) != 0 || !strings.Contains(out.String(), "Paused") {
			t.Error(out.String())
		}
		// Afterwards, one Enter is enough to close the window.
		keys, person := io.Pipe()
		go func() { _, _ = io.WriteString(person, "q\n") }()
		play([]string{"two.muse", "--piece", "One"}, keys, &out, &out)
		closed := make(chan struct{})
		go func() { waitForEnter(); close(closed) }()
		select {
		case <-closed:
			t.Error("the window closed without Enter")
		case <-time.After(100 * time.Millisecond):
		}
		go func() { _, _ = io.WriteString(person, "\n") }()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Error("Enter did not close the window")
		}
	}
	if err := os.WriteFile("precious", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.Symlink("precious", "link.mid") == nil { // Windows may not allow links
		var out bytes.Buffer
		run(strings.Fields("export midi two.muse link.mid --piece One"), &out, &out)
		if text, _ := os.ReadFile("precious"); string(text) != "keep" {
			t.Error("a link was followed")
		}
	}
	if left, _ := filepath.Glob(".musica-*"); len(left) > 0 {
		t.Error("left behind:", left)
	}
}
