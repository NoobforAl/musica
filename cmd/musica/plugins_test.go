package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The whole way of a plugin: found, refused, allowed, used, changed, forgotten. The plugins are
// those of the engine tests.
func TestPlugins(t *testing.T) {
	built, err := filepath.Abs(filepath.Join("..", "..", "engine", "build", "release"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(built, "musica-test-plugins.clap"))
	if err != nil {
		t.Skip("the engine is not built")
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	t.Setenv("MUSICA_ENGINE", filepath.Join(built, "musica-engine"+exe))
	t.Setenv("MUSICA_PLUGIN_HOST", filepath.Join(built, "musica-plugin-host"+exe))
	t.Setenv("MUSICA_SETTINGS", slowFolder(t))
	t.Setenv("MUSICA_SOUNDS", slowFolder(t))
	t.Setenv("MUSICA_SILENT", "1")
	folder := slowFolder(t)
	t.Setenv("CLAP_PATH", folder)
	file := filepath.Join(folder, "Tests.clap")
	if err := os.WriteFile(file, data, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(slowFolder(t))
	const piece = `instrument Lead like Piano {
    plugin "Test Sine" { "Level" 100% }
}
use Lead as lead {
    effects { plugin "Test Gain" as wah { "Level" 25%  "Mode" 0% } }
}
composition Song {
    tempo 120
    at measure 1 to 1 lead. wah "Level" 25% to 50%
    measure 1 { lead. A4 whole }
}
`
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("song.muse", piece)
	write("crash.muse", strings.NewReplacer("Test Gain", "Test Crash", " as wah", "", "    at measure 1 to 1 lead. wah \"Level\" 25% to 50%\n", "").Replace(piece))
	write("typo.muse", strings.Replace(piece, `"Level" 100%`, `"Levell" 100%`, 1))
	write("wrong.muse", strings.Replace(piece, `"Test Sine"`, `"Test Gain"`, 1))
	musica := func(answer string, args ...string) (int, string) {
		var out bytes.Buffer
		if args[0] == "plugins" {
			code := pluginsCommand(args[1:], strings.NewReader(answer), &out, &out)
			return code, out.String()
		}
		code := run(args, &out, &out)
		return code, out.String()
	}
	for _, c := range []struct {
		answer, args string
		code         int
		want, never  string
	}{
		{"", "check song.muse", 0, "no mistakes", ""},
		{"", "render song.muse a.wav --simple", 0, `Test Sine is not on this computer, or not allowed yet. See: musica plugins. You hear another sound`, ""},
		{"", "plugins", 0, `Tests: not allowed`, ""},
		{"no\n", "plugins allow Tests", 0, "Nothing was allowed", "Test Gain"},
		{"", "plugins allow Tests", 0, "Nothing was allowed", "Test Gain"},
		{"", "plugins show Test_Gain", 1, "no allowed plugin", ""},
		{"yes\n", "plugins allow Tests", 0, `"Test Sine" (instrument)`, "Plugins like to talk"},
		{"", "plugins", 0, `Tests: allowed. It has "Test Gain" (effect)`, "Bomb"},
		{"", "plugins show Test_Gain", 0, `"Level" 50%`, "Secret"},
		{"", "render song.muse b.wav --simple", 0, "Wrote b.wav", "Warning"},
		{"", "render crash.muse c.wav --simple", 0, "Warning: The plugin Test Crash crashed, so the music goes on without it.", ""},
		{"", "play crash.muse", 0, "The plugin Test Crash crashed", ""},
		{"", "render typo.muse d.wav --simple", 0, "Did you mean Level?", ""},
		{"", "render wrong.muse d.wav --simple", 0, "The plugin Test Gain is an effect, not an instrument.", ""},
		{"", "export midi song.muse", 0, "MIDI has no effects", ""},
		{"", "plugins allow Nothing", 1, "there is no plugin file", ""},
		{"", "plugins what", 2, "Usage", ""},
	} {
		args := strings.Fields(c.args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "_", " ")
		}
		code, out := musica(c.answer, args...)
		if code != c.code || !strings.Contains(out, c.want) || c.never != "" && strings.Contains(out, c.never) {
			t.Errorf("%s: code %d\n%s", c.args, code, out)
		}
	}
	a, _ := os.ReadFile("a.wav")
	b, _ := os.ReadFile("b.wav")
	if bytes.Equal(a, b) {
		t.Error("the plugins change nothing")
	}
	// Another file under the same name is not started.
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(f, "more")
	if err != nil || f.Close() != nil {
		t.Fatal(err)
	}
	if _, out := musica("", "render", "song.muse", "e.wav", "--simple"); !strings.Contains(out, "has changed since you allowed it") {
		t.Error(out)
	}
	if _, out := musica("", "plugins"); !strings.Contains(out, "has changed") {
		t.Error(out)
	}
	if code, out := musica("", "plugins", "forget", "Tests"); code != 0 || !strings.Contains(out, "not used any more") {
		t.Error(out)
	}
	if _, out := musica("", "render", "song.muse", "e.wav", "--simple"); !strings.Contains(out, "not allowed yet") {
		t.Error(out)
	}
}
