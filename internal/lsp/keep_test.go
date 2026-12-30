package lsp

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/studio"
)

// desk is a server without the pipes, to see what it keeps.
type desk struct {
	t      *testing.T
	s      *server
	folder string
}

func (d *desk) name(file string) string { return filepath.Join(d.folder, filepath.FromSlash(file)) }

func (d *desk) write(file, text string) {
	d.t.Helper()
	if err := os.MkdirAll(filepath.Dir(d.name(file)), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(d.name(file), []byte(text), 0o644); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) tell(method, file string, more object) {
	document := object{"uri": uriOf(d.name(file)), "version": 1}
	for k, v := range more {
		document[k] = v
	}
	d.s.handle(&message{Method: method, Params: encode(object{"textDocument": document, "contentChanges": []object{{"text": more["text"]}}})})
}

func (d *desk) open(file, text string) { d.tell("textDocument/didOpen", file, object{"text": text}) }
func (d *desk) change(file, text string) {
	d.tell("textDocument/didChange", file, object{"text": text})
}
func (d *desk) close(file string) { d.tell("textDocument/didClose", file, nil) }
func (d *desk) save(file string)  { d.tell("textDocument/didSave", file, nil) }
func (d *desk) watched() {
	d.s.handle(&message{Method: "workspace/didChangeWatchedFiles", Params: encode(object{})})
}

func (d *desk) checks() map[string]*studio.Checked {
	out := map[string]*studio.Checked{}
	for _, f := range d.s.files {
		out[strings.TrimPrefix(f.name, filepath.ToSlash(d.folder)+"/")] = f.checked
	}
	return out
}

func newServer() *server {
	return &server{conn: &conn{out: io.Discard}, log: log.New(io.Discard, "", 0), files: map[string]*file{}, playability: true}
}

// Only the files that a change concerns are checked again, and every file always shows what a
// server that knows nothing yet would show.
func TestChecksOnlyWhatChanged(t *testing.T) {
	const (
		notes  = "pattern Leap(a) {\n    a half\n}\n"
		broken = "pattern Leap(a) {\n    a haf\n}\n"
		tune   = "use \"notes\"\npattern Tune {\n    notes.Leap(A4) notes.Leap(B4)\n}\n"
		solo   = "use Violin as vi\ncomposition A {\n    measure 1 { vi. F3 half G4 half }\n}\n"
		end    = "composition A {\n    instrument Flute\n    measure 1 { C5 whole }\n}\n"
	)
	d := &desk{t, newServer(), t.TempDir()}
	d.write("lib/notes.muse", notes)
	d.write("lib/tune.muse", tune)
	texts := map[string]string{
		"solo.muse":   solo,
		"song.muse":   "use \"lib/tune\"\n" + strings.Replace(end, "C5 whole", "tune.Tune", 1),
		"folder.muse": "use \"lib\"\n" + end,
		"lost.muse":   "use \"later\"\n" + end,
		"pack.muse":   "use \"anna/oud\"\n" + end,
		"rain.muse":   "main {\n    play \"rain.wav\"\n}\n",
	}
	for _, name := range sortedKeys(texts) {
		d.write(name, texts[name])
		d.open(name, texts[name])
	}
	d.s.showMistakes()

	for _, step := range []struct {
		about string
		do    func()
		again string // the files that are checked again
	}{
		{"nothing", func() { d.save("song.muse") }, ""},
		{"a file is closed", func() { d.close("solo.muse") }, ""},
		{"and opened", func() { d.open("solo.muse", solo) }, "solo.muse"},
		{"a used file is opened", func() { d.open("lib/notes.muse", notes) }, "lib/notes.muse"},
		{"a file that nobody uses", func() { d.change("solo.muse", solo+"\n") }, "solo.muse"},
		{"a file that is used through another", func() { d.change("lib/notes.muse", broken) }, "folder.muse lib/notes.muse song.muse"},
		{"and is not saved", func() { d.save("solo.muse"); d.close("lib/notes.muse") }, "folder.muse song.muse"},
		{"another program writes a file", func() { d.write("lib/tune.muse", tune+"// new\n"); d.save("solo.muse") }, "folder.muse song.muse"},
		{"and nobody tells about it", func() { d.write("lib/tune.muse", tune); d.change("solo.muse", solo) }, "folder.muse solo.muse song.muse"},
		{"a missing file is written in the editor", func() { d.open("later.muse", notes) }, "later.muse lost.muse"},
		{"and left", func() { d.close("later.muse") }, "lost.muse"},
		{"and saved", func() { d.write("later.muse", notes); d.watched() }, "lost.muse"},
		{"and removed", func() { _ = os.Remove(d.name("later.muse")); d.watched() }, "lost.muse"},
		{"a new file in a folder", func() { d.write("lib/more.muse", "note home = D3\n"); d.watched() }, "folder.muse"},
		{"a package", func() { d.write("packages/anna/oud/oud.muse", notes); d.watched() }, "pack.muse"},
		{"a sound that is damaged", func() { d.write("rain.wav", "no sound"); d.save("solo.muse") }, "rain.muse"},
		{"the lock of the packages", func() { d.write("muse.lock", ""); d.watched() }, ""},
	} {
		before := d.checks()
		step.do()
		d.s.showMistakes()
		var again []string
		for name, c := range d.checks() {
			if c != before[name] {
				again = append(again, name)
			}
		}
		slices.Sort(again)
		if got := strings.Join(again, " "); got != step.again {
			t.Errorf("%s: checked again: %q, want %q", step.about, got, step.again)
		}
		d.asNew(step.about)
	}
}

// asNew compares what the server shows with a new one that has the same files open.
func (d *desk) asNew(about string) {
	d.t.Helper()
	other := newServer()
	other.playability = d.s.playability
	for uri, f := range d.s.files {
		other.files[uri] = &file{uri: uri, name: f.name, saved: f.saved, text: f.text}
	}
	for uri, f := range d.s.files {
		if got, want := string(encode(d.s.mistakes(f))), string(encode(other.mistakes(other.files[uri]))); got != want {
			d.t.Errorf("%s: %s\n got %s\nwant %s", about, f.name, got, want)
		}
	}
}

// The settings of a project change the advice, but not the music.
func TestSettingsChangeOnlyAdvice(t *testing.T) {
	d := &desk{t, newServer(), t.TempDir()}
	d.open("a.muse", "use Violin as vi\ncomposition A {\n    measure 1 { vi. F3 half G4 half }\n}\n")
	d.s.showMistakes()
	f := d.s.files[uriOf(d.name("a.muse"))]
	checked, advice := f.checked, f.advice
	for _, step := range []struct {
		about string
		do    func()
		codes string
	}{
		{"usual", func() { d.save("a.muse") }, "P101"},
		{"off in muse.toml", func() { d.write("muse.toml", "[lint.severity]\nP101 = \"off\"\n"); d.watched() }, ""},
		{"a damaged muse.toml", func() { d.write("muse.toml", "[lint.severity]\nP999 = \"off\"\n"); d.watched() }, "E901"},
		{"no muse.toml", func() { _ = os.Remove(d.name("muse.toml")); d.watched() }, "P101"},
		{"off in the editor", func() {
			d.s.handle(&message{Method: "workspace/didChangeConfiguration", Params: encode(object{"settings": object{"musica": object{"playability": false}}})})
		}, ""},
	} {
		step.do()
		d.s.showMistakes()
		var codes []string
		for _, m := range d.s.mistakes(f) {
			codes = append(codes, m.Code)
		}
		if got := strings.Join(codes, " "); got != step.codes {
			t.Errorf("%s: %q, want %q", step.about, got, step.codes)
		}
		if step.about == "usual" && f.advice != advice {
			t.Error("the advice was worked out again, but nothing changed")
		}
		if f.checked != checked {
			t.Errorf("%s: the file was checked again", step.about)
		}
		d.asNew(step.about)
	}
}
