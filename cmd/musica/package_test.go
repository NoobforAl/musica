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
	anna, ben := slowFolder(t), slowFolder(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	musica := func(code int, want string, args ...string) {
		t.Helper()
		var out bytes.Buffer
		if got := run(args, &out, &out); got != code || !strings.Contains(out.String(), want) {
			t.Errorf("musica %v: %d, %s", args, got, out.String())
		}
	}
	t.Chdir(anna)
	write("oud/readme.txt", "An oud")
	musica(1, "package.toml", "package", "pack", "oud")
	about := "name = \"anna/oud\"\nversion = \"1.0.0\"\nauthors = [\"Anna\"]\nlicense = \"CC0-1.0\"\n"
	write("oud/package.toml", about)
	musica(1, "no .muse file", "package", "pack", "oud")
	write("oud/oud.muse", "instrument Oud like Guitar {\n    strings C2 F2 A2 D3 G3 C4\n    range C2 to C6\n    sound \"sounds/oud.sfz\"\n}\npattern Run() { D3 E3 F3 G3 each eighth }\n")
	musica(1, "sounds/oud.sfz", "package", "pack", "oud")
	write("oud/sounds/oud.sfz", "<region> sample=oud.wav")
	musica(1, "oud.wav is missing", "package", "pack", "oud")
	write("oud/sounds/oud.wav", "wave")
	musica(1, "who recorded sounds/oud.wav", "package", "pack", "oud")
	write("oud/package.toml", about+"[[recordings]]\nin = \"sounds\"\nauthor = \"Clara\"\nlicense = \"CC-BY-4.0\"\n")
	write("oud/notes.docx", "private")
	musica(0, "Left out: notes.docx", "package", "pack", "oud")
	musica(1, "already there", "package", "pack", "oud")

	t.Chdir(ben)
	write("song.muse", "use \"packages/anna/oud/oud\"\ncomposition Song {\n    instrument Oud\n    measure 1 { oud.Run()  G3 half }\n}\n")
	musica(1, "musica package fetch", "check", "song.muse")
	musica(0, "use \"anna/oud\"", "package", "add", filepath.Join(anna, "anna-oud-1.0.0.zip"))
	musica(0, "no mistakes", "check", "song.muse")
	musica(0, "anna/oud 1.0.0  ready", "package", "list")
	musica(0, "Recordings in sounds by Clara, CC-BY-4.0", "package", "credits")
	musica(0, "ready", "package", "fetch")
	if _, err := os.Stat("packages/anna/oud/notes.docx"); err == nil {
		t.Error("a file that was left out is there")
	}
	if err := os.RemoveAll("packages"); err != nil {
		t.Fatal(err)
	}
	musica(0, "missing", "package", "list")
	musica(1, "folder on another computer", "package", "fetch")
	musica(0, "Ready", "package", "add", filepath.Join(anna, "oud")) // the folder gives the same
	musica(0, "ready", "package", "list")
	musica(0, "removed", "package", "remove", "anna/oud")
	musica(2, "musica package add", "package", "ad")
}

// Someone starts a package and uses it in a piece that is still being written, by its folder.
func TestOwnPackage(t *testing.T) {
	t.Chdir(slowFolder(t))
	musica := func(code int, want string, args ...string) {
		t.Helper()
		var out bytes.Buffer
		if got := run(args, &out, &out); got != code || !strings.Contains(out.String(), want) {
			t.Errorf("musica %v: %d, no %q in %s", args, got, want, out.String())
		}
	}
	change := func(name, from, to string) {
		t.Helper()
		text, err := os.ReadFile(name)
		if err != nil || !strings.Contains(string(text), from) {
			t.Fatalf("%s has no %q: %v", name, from, err)
		}
		if err := os.WriteFile(name, []byte(strings.Replace(string(text), from, to, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	musica(1, "cannot be the name", "package", "new", "My Scales")
	musica(0, "runs.muse", "package", "new", "runs")
	musica(1, "has files in it", "package", "new", "runs")
	musica(0, "in place of me", "package", "check", "runs")
	for _, name := range []string{"runs/runs.muse", "runs/example.muse"} { // tidy, and possible to play
		before, _ := os.ReadFile(name)
		musica(0, "", "fmt", name)
		if after, _ := os.ReadFile(name); !bytes.Equal(before, after) {
			t.Errorf("musica fmt changed %s:\n%s", name, after)
		}
		musica(0, "no warnings", "lint", name)
	}
	musica(0, "song.muse", "init", "song")
	t.Chdir("song")
	const piece = "use \"me/runs\" as lib\ncomposition Song {\n    instrument SoftKeys\n    measure 1 { lib.Runs(C4)  lib.Runs(G4) }\n}\n"
	if err := os.WriteFile("song.muse", []byte(piece), 0o644); err != nil {
		t.Fatal(err)
	}
	musica(1, "musica package fetch", "check")
	musica(0, `use "me/runs"`, "package", "add", "../runs")
	change("muse.toml", `"me/runs" = { version = "0.1.0", folder = "../runs" }`, `"me/runs" = { version = "0.1.0", folder = "../runs" } # mine`)
	musica(0, "no mistakes", "check")
	if err := os.RemoveAll("packages"); err != nil {
		t.Fatal(err)
	}
	musica(0, "ready", "package", "fetch")
	musica(0, "no mistakes", "check")

	change("../runs/runs.muse", "first + P4", "first + P5") // still the same version
	musica(0, "ready", "package", "fetch")
	if text, _ := os.ReadFile("packages/me/runs/runs.muse"); !strings.Contains(string(text), "P5") {
		t.Error("the change in the folder did not arrive")
	}
	change("packages/me/runs/runs.muse", "P5", "M7")
	musica(1, "were changed on this computer", "package", "fetch")
	change("packages/me/runs/runs.muse", "M7", "P5")

	change("../runs/package.toml", "0.1.0", "0.2.0")
	musica(1, "asks for version 0.1.0", "package", "fetch")
	change("muse.toml", "0.1.0", "0.2.0")
	musica(0, "warning[E902]", "check")
	musica(0, "ready", "package", "fetch")
	musica(0, "me/runs 0.2.0", "package", "list")

	// Two that are called the same. Musica does not guess.
	if err := os.MkdirAll("me", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("me/runs.muse", []byte("pattern Runs(first) { first quarter }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	musica(1, "error[E220]", "check")
	if err := os.RemoveAll("me"); err != nil {
		t.Fatal(err)
	}

	musica(0, "removed", "package", "remove", "me/runs")
	if text, _ := os.ReadFile("muse.toml"); strings.Contains(string(text), "me/runs") || !strings.Contains(string(text), "[project]") {
		t.Errorf("%s", text)
	}
	change("muse.toml", "[project]", "[project")
	musica(1, "error[E901]", "check")
	musica(1, "muse.toml", "package", "add", "../runs")
	if _, err := os.Stat("packages/me/runs"); err == nil {
		t.Error("it was installed, but muse.toml could not be changed")
	}
}
