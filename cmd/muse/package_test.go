package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Anna makes a package, and Ben uses it.
func TestPackage(t *testing.T) {
	anna, ben := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	muse := func(code int, want string, args ...string) {
		t.Helper()
		var out bytes.Buffer
		if got := run(args, &out, &out); got != code || !strings.Contains(out.String(), want) {
			t.Errorf("muse %v: %d, %s", args, got, out.String())
		}
	}
	t.Chdir(anna)
	write("oud/readme.txt", "An oud")
	muse(1, "package.toml", "package", "pack", "oud")
	about := "name = \"anna/oud\"\nversion = \"1.0.0\"\nauthors = [\"Anna\"]\nlicense = \"CC0-1.0\"\n"
	write("oud/package.toml", about)
	muse(1, "no .muse file", "package", "pack", "oud")
	write("oud/oud.muse", "instrument Oud like Guitar {\n    strings C2 F2 A2 D3 G3 C4\n    range C2 to C6\n    sound \"sounds/oud.sfz\"\n}\npattern Run() { D3 E3 F3 G3 each eighth }\n")
	muse(1, "sounds/oud.sfz", "package", "pack", "oud")
	write("oud/sounds/oud.sfz", "<region> sample=oud.wav")
	muse(1, "oud.wav is missing", "package", "pack", "oud")
	write("oud/sounds/oud.wav", "wave")
	muse(1, "who recorded sounds/oud.wav", "package", "pack", "oud")
	write("oud/package.toml", about+"[[recordings]]\nin = \"sounds\"\nauthor = \"Clara\"\nlicense = \"CC-BY-4.0\"\n")
	write("oud/notes.docx", "private")
	muse(0, "Left out: notes.docx", "package", "pack", "oud")
	muse(1, "already there", "package", "pack", "oud")

	t.Chdir(ben)
	write("song.muse", "use \"packages/anna/oud/oud\"\ncomposition Song {\n    instrument Oud\n    measure 1 { oud.Run()  G3 half }\n}\n")
	muse(1, "muse package fetch", "check", "song.muse")
	muse(0, "use \"packages/anna/oud/oud\"", "package", "add", filepath.Join(anna, "anna-oud-1.0.0.zip"))
	muse(0, "no mistakes", "check", "song.muse")
	muse(0, "anna/oud 1.0.0  ready", "package", "list")
	muse(0, "Recordings in sounds by Clara, CC-BY-4.0", "package", "credits")
	muse(0, "ready", "package", "fetch")
	if _, err := os.Stat("packages/anna/oud/notes.docx"); err == nil {
		t.Error("a file that was left out is there")
	}
	if err := os.RemoveAll("packages"); err != nil {
		t.Fatal(err)
	}
	muse(0, "missing", "package", "list")
	muse(1, "folder on another computer", "package", "fetch")
	muse(0, "Ready", "package", "add", filepath.Join(anna, "oud")) // the folder gives the same
	muse(0, "ready", "package", "list")
	muse(0, "removed", "package", "remove", "anna/oud")
	muse(2, "muse package add", "package", "ad")
}
