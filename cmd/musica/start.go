package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"musicalang/internal/project"
)

// firstSong is what musica init writes.
const firstSong = `// Your first piece. Change the notes, then run: musica play
composition Song {
    instrument Piano
    tempo 100
    meter 4/4

    measure 1 { C4 C4 G4 G4 }
    measure 2 { A4 A4 G4 half }
}
`

const firstSettings = `# Settings of this piece. All of them can be left out.

[project]
name = "%s"
# authors = ["Your name"]
# license = "CC-BY-4.0"

# Who should be able to play it: beginner, intermediate, advanced or professional.
# [lint]
# profile = "intermediate"

# musica package add writes here which packages the piece needs.
`

func initialize(args []string, stdout, stderr io.Writer) int {
	folder := "."
	if len(args) > 0 {
		folder = args[0]
	}
	if len(args) > 1 || strings.HasPrefix(folder, "-") {
		fmt.Fprintln(stderr, "Write one folder: musica init my-song")
		return 2
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	name := filepath.Join(folder, "song.muse")
	err := writeNew(name, firstSong)
	if errors.Is(err, os.ErrExist) {
		fmt.Fprintf(stderr, "%s already exists, so nothing was changed.\n", name)
		return 1
	}
	if err == nil {
		// Settings in a folder above are for this piece too. A file here would hide them.
		if set, wrong := project.Find(folder); wrong == nil && set.File == "" {
			err = writeNew(filepath.Join(folder, project.Name), fmt.Sprintf(firstSettings, folderName(folder)))
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s. To hear it, run: musica play %s\n", name, name)
	return 0
}

// writeNew writes a file, but never in place of another one.
func writeNew(name, text string) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

// folderName is the name of a folder, as it can stand between quotes.
func folderName(folder string) string {
	full, err := filepath.Abs(folder)
	if err != nil {
		return "Song"
	}
	name := strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || strings.ContainsRune(`"\/:`, r) {
			return -1
		}
		return r
	}, filepath.Base(full))
	if name == "" {
		return "Song"
	}
	return name
}

var goodPackage = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// newPackage writes the folder of a package that works at once.
func newPackage(folder string, stdout io.Writer) error {
	full, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	name := filepath.Base(full)
	if !goodPackage.MatchString(name) || len(name) > 40 {
		return fmt.Errorf("%q cannot be the name of a package. Use small letters, numbers and -, such as my-scales", name)
	}
	if list, err := os.ReadDir(folder); err == nil && len(list) > 0 {
		return fmt.Errorf("the folder %s has files in it, so nothing was changed", folder)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	fill := strings.NewReplacer("NAME", name)
	for _, f := range [][2]string{
		{"package.toml", packageAbout}, {name + ".muse", packageMusic}, {"example.muse", packageExample}, {"README.md", packageReadme}, {"LICENSE", packageLicense},
	} {
		if err := writeNew(filepath.Join(folder, f[0]), fill.Replace(f[1])); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, `Wrote a package into %[1]s. Its music is in %[2]s.
To hear the example, run:    musica play %[3]s
To look for mistakes, run:   musica package check %[1]s
To use it in a piece, go to the folder of the piece and run: musica package add, and the folder of the package
`, folder, filepath.Join(folder, name+".muse"), filepath.Join(folder, "example.muse"))
	return nil
}

const packageAbout = `name = "me/NAME"      # your name, then the name of the package
version = "0.1.0"
about = "Say in one line what is in it"
authors = ["Me"]
license = "CC0-1.0"   # for the music and the texts

# If you add recordings, say for each folder who made them, and under which licence:
# [[recordings]]
# in = "sounds"
# author = "Me"
# license = "CC0-1.0"
`

const packageMusic = `// What others get from this package. They write: use "me/NAME"

// A pattern. Others choose the first note: Runs(C4)
pattern Runs(first) {
    first  first + M2  first + M3  first + P4  each eighth
}

// An instrument, made from one of Musica. It is softer and rounder than a piano.
instrument SoftKeys {
    range C2 to C7
    layer Piano { volume 70% }
    layer Harp { volume 40% }
}
`

const packageExample = `// Shows the package. To hear it, run: musica play example.muse
use "NAME" as lib

composition Example {
    instrument SoftKeys
    tempo 90
    measure 1 { lib.Runs(C4)  lib.Runs(G4) }
    measure 2 { chord C4 E4 G4 whole }
}
`

const packageReadme = `# NAME

Say here what is in the package, and for whom.

` + "```" + `musica
use "me/NAME" as lib

composition Song {
    instrument SoftKeys
    measure 1 { lib.Runs(C4)  lib.Runs(G4) }
}
` + "```" + `
`

const packageLicense = `NAME is given to everyone under CC0 1.0 Universal: https://creativecommons.org/publicdomain/zero/1.0/

You can use, change and share it without asking. If you want other rules, change this file and
the licence in package.toml.
`
