package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveSound(t *testing.T) {
	withEngine(t)
	t.Setenv("MUSICA_SOUNDS", t.TempDir())
	folder, e, song, _ := folderWithPiece(t)
	doc := object{"uri": song}
	var ready struct {
		Engine  string
		Pieces  []string
		Missing struct{ Instruments, Size string }
	}
	e.ask("musica/soundReady", object{"textDocument": doc}, &ready)
	if ready.Engine != "" || !strings.Contains(ready.Missing.Instruments, "Violin") || ready.Pieces == nil || len(ready.Pieces) > 0 { // main plays them all
		t.Errorf("%+v", ready)
	}

	// A space and a letter outside English, and a file that is already there.
	file := filepath.Join(folder, "my café.wav")
	if err := os.WriteFile(file, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	save := func(name, piece string) object {
		return object{"textDocument": doc, "file": uriOf(filepath.Join(folder, name)), "piece": piece}
	}
	var saved struct{ Seconds float64 }
	e.ask("musica/saveSound", save("my café.wav", ""), &saved)
	if data, err := os.ReadFile(file); err != nil || !bytes.HasPrefix(data, []byte("RIFF")) || saved.Seconds < 16 {
		t.Errorf("%v, %d bytes, %v seconds", err, len(data), saved.Seconds)
	}

	// As loud as on streaming services, with a file for each player. Files of players are only
	// replaced after a question.
	all := save("all.wav", "")
	all["players"], all["streaming"] = true, true
	var parts struct {
		Loudness string
		Players  int
		Exist    []string
	}
	e.ask("musica/saveSound", all, &parts)
	made, _ := filepath.Glob(filepath.Join(folder, "all - *.wav"))
	if parts.Loudness != "-14.0 LUFS" || parts.Players == 0 || len(made) != parts.Players || len(parts.Exist) > 0 {
		t.Errorf("%+v %v", parts, made)
	}
	if err := os.WriteFile(made[0], []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	parts.Players = 0
	e.ask("musica/saveSound", all, &parts)
	if data, _ := os.ReadFile(made[0]); len(parts.Exist) != len(made) || parts.Players != 0 || string(data) != "mine" {
		t.Errorf("a file was replaced without a question: %+v", parts)
	}
	all["replace"] = true
	parts.Exist = nil
	e.ask("musica/saveSound", all, &parts)
	if data, _ := os.ReadFile(made[0]); len(parts.Exist) > 0 || !bytes.HasPrefix(data, []byte("RIFF")) {
		t.Errorf("%+v, %d bytes", parts, len(data))
	}

	refused := func(params object, want string) {
		t.Helper()
		if p := e.try("musica/saveSound", params, nil); p == nil || !strings.Contains(p.Message, want) {
			t.Errorf("%v, not %q", p, want)
		}
	}
	refused(save("song.muse", ""), "must end with")
	refused(save("song.wav", "Nobody"), "no piece called Nobody")
	refused(save(filepath.Join("nowhere", "song.wav"), ""), "nowhere")
	refused(object{"textDocument": doc, "file": "untitled:a.wav"}, "on this computer")

	// Cancelled: the old file stays, and nothing half-made is left.
	before, _ := os.ReadFile(file)
	long := "use Violin as vi\ncomposition Long {\n    tempo 40\n    meter 4/4\n" + strings.Repeat("    measure { vi.C5 whole }\n", 900) + "}\n"
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": numbered(long)}}})
	if found := e.mistakes(song, 2); len(found) > 0 {
		t.Fatal(found[0])
	}
	e.id++
	id := json.RawMessage(fmt.Sprint(e.id))
	e.c.write(&message{ID: id, Method: "musica/saveSound", Params: encode(save("my café.wav", ""))})
	unfinished := func() []string {
		found, _ := filepath.Glob(filepath.Join(folder, ".musica-*"))
		return found
	}
	for deadline := time.Now().Add(20 * time.Second); len(unfinished()) == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it did not begin")
		}
	}
	started := time.Now()
	e.c.notify("$/cancelRequest", object{"id": id})
	m := e.next("the end")
	if m.Error == nil || m.Error.Code != cancelled {
		t.Errorf("%+v", m)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Error("stopping took", took)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(unfinished()) > 0 {
		t.Error("cancelling changed the folder", unfinished())
	}

	t.Setenv("MUSICA_ENGINE", filepath.Join(folder, "no-engine"))
	e.ask("musica/soundReady", object{"textDocument": doc}, &ready)
	if ready.Engine == "" || len(ready.Pieces) != 1 || ready.Pieces[0] != "Long" {
		t.Error("a missing engine was not noticed")
	}
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 3}, "contentChanges": []object{{"text": "composition"}}})
	refused(save("song.wav", ""), "mistakes")
	if p := e.try("musica/soundReady", object{"textDocument": doc}, nil); p == nil || !strings.Contains(p.Message, "mistakes") {
		t.Error(p)
	}
}

func numbered(text string) string {
	n := 0
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "    measure "); ok {
			n++
			line = fmt.Sprintf("    measure %d %s", n, rest)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
