// Command musica is the command-line tool for the Musica music language.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/ir"
	"musicalang/internal/lsp"
	"musicalang/internal/packages"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// version is set by tools/package for a release.
var version = "0.0.0-dev"

const usage = `Musica: a language for composing music.

Usage:
  musica init [folder]    Start a new piece: writes song.muse and muse.toml
  musica check [files]    Look for mistakes.
                          --json writes each one on a line for other programs;
                          --deep also judges how the music is built: harmony, melody,
                          rhythm, structure, tension and coherence;
                          --sound also plays it silently, and tells who cannot be
                          heard, what is muddy, too loud, or on one side
  musica fmt [files]      Tidy the layout of the files
  musica view [file]      Show a piece by measure or by part
  musica lint [files]     Warn about music that people cannot play.
                          --profile beginner, intermediate, advanced or professional;
                          --json writes each warning on a line for other programs
  musica explain P201     Explain a warning or a mistake
  musica play [file]      Play a piece
  musica render [file] [out.wav]
                          Save a piece as sound: .wav .flac .mp3 .ogg .opus .m4a
  musica loudness [file]  Tell how loud a piece and each of its players are
  musica compare before.wav after.wav
                          Measure what is different between two sound files.
                          --json writes it for other programs
  musica score [file] [out.html]
                          Write the sheet music: .html to read and print, or .svg
  musica import song.musicxml [out.muse]
                          Make a Musica file from MusicXML, .mxl, MIDI or a
                          recording (.wav, .mp3 ...)
  musica export midi [file] [out.mid]
                          Save a piece as MIDI, for other music programs
  musica export musicxml [file] [out.musicxml]
                          Save the sheet music for MuseScore, Dorico and others
  musica instruments      List the instruments, or tell more: musica instruments Violin
  musica sounds           List the recorded instruments, get them and keep them up to date
  musica models           List the models that learned from recordings, get or remove them
  musica plugins          List the CLAP plugins of this computer, and choose which ones Musica may use
  musica package          Get instruments and sounds from other people, or share yours
  musica lsp              Help an editor while you write. Editors start this
  musica version          Print the version
  musica help             Show this message

Without files, check, lint and fmt use every .muse file in this folder.

With every command:
  --color never         Messages without colours. always keeps them, also in a file

For view, and for fmt to write the file that way:
  --by part             Each player's music in one place
  --by measure          Everyone together, measure by measure
  --only alto,tenor     Show only these players (view only)

For check --deep:
  --style jazz          Judge it as general, classical, baroque, romantic, jazz,
                        contemporary, minimalist or experimental music
  --verbose             Show every measurement, and the tension of each measure

For check --sound:
  --simple              Use only the built-in sounds
  --verbose             Show how well each player is heard

For play, render and loudness:
  --from "bar 12"       Start at this measure
  --piece Name          Choose one of several pieces in the file
  --volume 70%          Make everything softer or louder
  --room church         The room around the players: none, small, hall or church
  --simple              Use only the built-in sounds
  --feel natural        Play like a person: exact, natural or swing.
                        Without it, the word feel in the piece decides

For render:
  --loudness streaming  As loud as on Spotify and YouTube, or a number in LUFS
  --players             Write one more .wav file for each player

For score and export musicxml:
  --piece Name          Choose one of several pieces in the file
  --only alto,tenor     Write only these players
  --concert             Write every note as it sounds, also for the clarinet
  --fingers             Show how it is played: tablature, fingers and valves
  --handwritten         score: like a page that someone wrote with a pen

For import of MIDI and recordings:
  --grid eighth         The shortest note to round to. Without it: sixteenth
  --tempo 96            Recordings: quarter notes a minute, if Musica guesses wrong
  --meter 3/4           Recordings: the meter. Without it: 4/4
  --instrument Guitar   Recordings: who plays. Without it: Piano
`

// maxShown is how many messages are printed for one file.
const maxShown = 20

// style is how messages look. main chooses it.
var style diag.Style

// waitForEnter waits until someone presses Enter. play changes it, because it already reads
// what is typed.
var waitForEnter = func() { _, _ = os.Stdin.Read(make([]byte, 1)) }

func main() {
	args, color := withoutColor(os.Args[1:])
	switch color {
	case "", "auto":
		style.Color = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && showsColors(os.Stderr) && showsColors(os.Stdout)
	case "always", "never":
		style.Color = color == "always"
	default:
		fmt.Fprintln(os.Stderr, "Write --color always or --color never.")
		os.Exit(2)
	}
	code := run(args, os.Stdout, os.Stderr)
	if code != 0 && ownWindow() {
		fmt.Fprint(os.Stderr, "\nPress Enter to close this window.")
		waitForEnter()
	}
	os.Exit(code)
}

// withoutColor takes --color out of the words of a command. It works with all of them.
func withoutColor(args []string) (rest []string, color string) {
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		if name != "--color" {
			rest = append(rest, args[i])
			continue
		}
		if color = value; !joined && i+1 < len(args) {
			i++
			color = args[i]
		}
		if color == "" {
			color = "missing"
		}
	}
	return rest, color
}

// run executes the command and returns the process exit code: 1 for mistakes in the music,
// 2 for a wrong command.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return 0
	}
	switch rest := args[1:]; args[0] {
	case "version":
		fmt.Fprintln(stdout, "musica", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	case "init":
		return initialize(rest, stdout, stderr)
	case "check":
		o, err := readCheckOptions(rest)
		if err != nil {
			fmt.Fprintln(stderr, "musica:", err)
			return 2
		}
		code := each(o.files, stdout, stderr, func(name string, stdout, stderr io.Writer) bool {
			if o.deep || o.sound {
				return checkMore(name, o, stdout, stderr)
			}
			return check(name, o.machine, stdout, stderr)
		})
		return max(code, checkSettings(o.files, o.machine, stdout, stderr))
	case "lint":
		return lintFiles(rest, stdout, stderr)
	case "explain":
		return explain(rest, stdout, stderr)
	case "fmt":
		by, only, files, err := viewOptions(rest)
		if err == nil && only != nil {
			err = errors.New("--only is for musica view. musica fmt always keeps everyone")
		}
		if err != nil {
			fmt.Fprintln(stderr, "musica:", err)
			return 2
		}
		if by != "" {
			return each(files, stdout, stderr, func(name string, stdout, stderr io.Writer) bool { return turnFile(name, by, stdout, stderr) })
		}
		return each(rest, stdout, stderr, tidy)
	case "view":
		return viewFile(rest, stdout, stderr)
	case "play":
		return play(rest, os.Stdin, stdout, stderr)
	case "render":
		return render(rest, stdout, stderr)
	case "loudness":
		return loudness(rest, stdout, stderr)
	case "compare":
		return compare(rest, stdout, stderr)
	case "import":
		return importFile(rest, stdout, stderr)
	case "score":
		return score(rest, stdout, stderr)
	case "export":
		return export(rest, stdout, stderr)
	case "instruments":
		return listInstruments(rest, stdout, stderr)
	case "sounds":
		return soundsCommand(rest, os.Stdin, stdout, stderr)
	case "models":
		return modelsCommand(rest, stdout, stderr)
	case "plugins":
		return pluginsCommand(rest, os.Stdin, stdout, stderr)
	case "package":
		return packageCommand(rest, stdout, stderr)
	case "lsp":
		if len(rest) > 0 && rest[0] != "--stdio" {
			fmt.Fprintln(stderr, "musica lsp takes no words. Editors start it.")
			return 2
		}
		if err := lsp.Serve(os.Stdin, stdout, lsp.Options{Version: version, Silent: os.Getenv("MUSICA_SILENT") != "", Log: stderr}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "ir": // for people who work on Musica
		if len(rest) != 1 {
			fmt.Fprintln(stderr, "musica ir needs one file.")
			return 2
		}
		return each(rest, stdout, stderr, dump)
	default:
		fmt.Fprintf(stderr, "musica: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	return 0
}

// each runs a command on every file, going on after one with mistakes.
// each works on several files at the same time. What it prints stays in the order of the files.
func each(files []string, stdout, stderr io.Writer, do func(name string, stdout, stderr io.Writer) bool) int {
	if len(files) == 0 {
		files, _ = filepath.Glob("*.muse")
		if len(files) == 0 {
			fmt.Fprintln(stderr, "There are no .muse files in this folder. To start a piece, run: musica init")
			return 2
		}
	}
	var names []string
	for _, f := range files {
		if strings.HasPrefix(f, "-") {
			fmt.Fprintf(stderr, "musica: unknown option %s\n", f)
			return 2
		}
		if !slices.Contains(names, f) { // musica fmt must not write a file twice at once
			names = append(names, f)
		}
	}
	type result struct {
		out, err bytes.Buffer
		ok       bool
		done     chan struct{}
	}
	results := make([]*result, len(names))
	places := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range names {
		results[i] = &result{done: make(chan struct{})}
	}
	go func() {
		for i, name := range names {
			places <- struct{}{}
			go func() {
				r := results[i]
				r.ok = do(name, &r.out, &r.err)
				close(r.done)
				<-places
			}()
		}
	}()
	code := 0
	for _, r := range results {
		<-r.done
		_, _ = r.err.WriteTo(stderr)
		_, _ = r.out.WriteTo(stdout)
		if !r.ok {
			code = 1
		}
	}
	return code
}

// read gives the text of a file, or says why it cannot.
func read(name string, stderr io.Writer) (string, bool) {
	text, err := os.ReadFile(name)
	if err != nil {
		fmt.Fprintf(stderr, "Musica cannot read %s: %v\n", name, err)
	}
	return string(text), err == nil
}

// compile reads a file and prints its messages. It reports false if there are mistakes.
func compile(name string, stderr io.Writer) (*ir.Music, bool) {
	text, ok := read(name, stderr)
	if !ok {
		return nil, false
	}
	c := studio.Compile(name, text, studio.Loader(name, nil))
	printAll(stderr, c.Diags)
	return c.Music, c.Fine()
}

func printAll(w io.Writer, diags *diag.List) {
	all := diags.Sorted()
	for i, d := range all {
		if i == maxShown {
			fmt.Fprintf(w, "… and %d more.\n\n", len(all)-i)
			break
		}
		style.Print(w, d)
	}
}

// check looks for mistakes in a piece.
func check(name string, machine bool, stdout, stderr io.Writer) bool {
	text, ok := read(name, stderr)
	if !ok {
		return false
	}
	c := studio.Compile(name, text, studio.Loader(name, nil))
	if machine {
		forMachines(stdout, c.Diags)
		return c.Fine()
	}
	printAll(stderr, c.Diags)
	if !c.Fine() {
		fmt.Fprintf(stderr, "%s: %s\n", name, counted(c.Diags))
		return false
	}
	music := c.Music
	fmt.Fprintf(stdout, "%s: no mistakes\n", name)
	for _, p := range music.Pieces {
		played, _ := p.Timeline.Play()
		var end timing.Flicks
		if n := len(played); n > 0 {
			last := played[n-1]
			end = p.Timeline.TempoMap(played).Time(last.Start.Add(p.Timeline.Measures[last.Measure].Length))
		}
		fmt.Fprintf(stdout, "  %s: measures played %d, players %d, time %s\n", p.Name, len(played), len(p.Players), clock(end))
	}
	if m := music.Main; m != nil {
		if l, problem := m.Layout(); problem == nil {
			fmt.Fprintf(stdout, "  main: pieces %d, time %s\n", len(m.Plays), clock(l.End))
		}
	}
	return true
}

// checkSettings looks for mistakes in the muse.toml of each folder, once.
func checkSettings(files []string, machine bool, stdout, stderr io.Writer) (code int) {
	if len(files) == 0 {
		files = []string{"song.muse"} // any name: only the folder counts
	}
	seen := map[string]bool{}
	for _, name := range files {
		folder := filepath.Dir(name)
		set, err := project.Find(folder)
		all := &diag.List{}
		if err == nil && set.File != "" && !seen[set.File] {
			seen[set.File] = true
			var list []diag.Diagnostic
			if list, err = packages.Differences(filepath.Dir(set.File)); err == nil {
				for _, d := range list {
					d.File = near(d.File)
					all.Add(d)
				}
			}
		}
		if bad, ok := errors.AsType[*project.Mistake](err); ok {
			if seen[bad.File.Name] {
				continue
			}
			seen[bad.File.Name] = true
			bad.File = near(bad.File)
			all.Add(bad.Diagnostic)
		} else if err != nil {
			fmt.Fprintln(stderr, "musica:", diag.Clean(err.Error()))
			code = 1
		}
		if machine {
			forMachines(stdout, all)
		} else {
			printAll(stderr, all)
		}
		if all.Errors() > 0 {
			code = 1
		}
	}
	return code
}

// near names a file from the current folder, if it is in it.
func near(f *source.File) *source.File {
	here, err := os.Getwd()
	if err != nil {
		return f
	}
	name, err := filepath.Rel(here, f.Name)
	if err != nil || !filepath.IsLocal(name) {
		return f
	}
	out := *f
	out.Name = filepath.ToSlash(name)
	return &out
}

// counted is such as 1 error, 2 warnings.
func counted(l *diag.List) string {
	var n [3]int
	for _, d := range l.Sorted() {
		n[d.Severity]++
	}
	var parts []string
	for i, k := range n {
		if k == 1 {
			parts = append(parts, "1 "+diag.Severity(i).String())
		} else if k > 1 {
			parts = append(parts, fmt.Sprintf("%d %ss", k, diag.Severity(i)))
		}
	}
	return strings.Join(parts, ", ")
}

func tidy(name string, stdout, stderr io.Writer) bool {
	old, ok := read(name, stderr)
	if !ok {
		return false
	}
	diags := &diag.List{}
	f := syntax.Parse(source.New(filepath.ToSlash(name), old), diags)
	if diags.Errors() > 0 {
		printAll(stderr, diags)
		fmt.Fprintf(stderr, "%s was not changed, because of the mistakes above.\n", name)
		return false
	}
	if text := format.File(f); text != old {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return false
		}
		fmt.Fprintln(stdout, "Tidied", name)
	}
	return true
}

func dump(name string, stdout, stderr io.Writer) bool {
	music, ok := compile(name, stderr)
	if !ok {
		return false
	}
	e := json.NewEncoder(stdout)
	e.SetEscapeHTML(false)
	e.SetIndent("", " ")
	return e.Encode(music) == nil
}
