package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"muselang/internal/diag"
	"muselang/internal/engine"
	"muselang/internal/export/midi"
	"muselang/internal/plan"
	"muselang/internal/plugins"
	"muselang/internal/sounds"
	"muselang/internal/studio"
	"muselang/internal/timing"
)

// request is what the user asked to hear or save.
type request struct {
	song   string // the .muse file
	out    string // the file to write
	piece  string
	from   string
	volume float64
	simple bool // only the built-in sounds
	room   string
	feel   string
	// For render: how loud the whole piece must be in LUFS, and whether each player gets a file.
	loudness *float64
	players  bool
}

// soundRequest reads the words after muse play, render or export midi.
func soundRequest(args []string) (*request, error) {
	r := &request{volume: 1}
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		if !strings.HasPrefix(name, "-") {
			switch {
			case strings.HasSuffix(name, ".muse") && r.song == "":
				r.song = args[i]
			case !strings.HasSuffix(name, ".muse") && r.out == "":
				r.out = args[i]
			default:
				return nil, fmt.Errorf("%s is one file too many", args[i])
			}
			continue
		}
		if name == "--simple" && !joined {
			r.simple = true
			continue
		}
		if name == "--players" && !joined {
			r.players = true
			continue
		}
		if !slices.Contains([]string{"--from", "--piece", "--volume", "--room", "--feel", "--loudness"}, name) {
			return nil, fmt.Errorf("unknown option %s", name)
		}
		if !joined {
			if i++; i == len(args) {
				return nil, fmt.Errorf("something is missing after %s", name)
			}
			value = args[i]
		}
		switch name {
		case "--from":
			r.from = value
		case "--piece":
			r.piece = value
		case "--room":
			if _, ok := plan.Rooms[value]; !ok {
				return nil, errors.New("choose a room: --room none, small, hall or church")
			}
			r.room = value
		case "--feel":
			if !slices.Contains([]string{"exact", "natural", "swing"}, value) {
				return nil, errors.New("choose a feel: --feel exact, natural or swing")
			}
			r.feel = value
		case "--loudness":
			v, err := strconv.ParseFloat(value, 64)
			if value == "streaming" {
				v, err = studio.Streaming, nil
			}
			if err != nil || !(v >= -50 && v <= -5) {
				return nil, errors.New("write the loudness like this: --loudness streaming, or a number from -50 to -5, such as --loudness -16")
			}
			r.loudness = &v
		case "--volume":
			v, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
			if err != nil || math.IsNaN(v) || v <= 0 || v > 1000 {
				return nil, errors.New("write the volume like this: --volume 70%")
			}
			r.volume = v / 100
		}
	}
	if r.song == "" {
		files, _ := filepath.Glob("*.muse")
		if len(files) != 1 {
			return nil, errors.New("write the name of the piece's file, such as song.muse")
		}
		r.song = files[0]
	}
	return r, nil
}

// name is the name of a file to write when the user gave none.
func (r *request) name(ending string) string {
	if r.out != "" {
		return r.out
	}
	return strings.TrimSuffix(filepath.Base(r.song), ".muse") + ending
}

// perform compiles the file and chooses the piece. It prints what is wrong.
func (r *request) perform(stderr io.Writer) (*plan.Plan, bool) {
	music, ok := compile(r.song, stderr)
	if !ok {
		return nil, false
	}
	set, ok := settings(r.song, stderr)
	if !ok {
		return nil, false
	}
	if r.feel != "" {
		studio.SetFeel(music, r.feel)
	}
	p, err := studio.Plan(music, r.song, r.piece)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, false
	}
	p.Credits = set.Credits(p.Credits)
	p.Gain *= r.volume
	return p, true
}

// place finds where to start: "bar 12", "measure 12" or just "12".
func place(p *plan.Plan, text string) (timing.Flicks, error) {
	if text == "" {
		return 0, nil
	}
	words := strings.Fields(strings.ToLower(text))
	if len(words) == 2 && (words[0] == "bar" || words[0] == "measure") {
		words = words[1:]
	}
	number, err := strconv.Atoi(words[0])
	if len(words) != 1 || err != nil {
		return 0, fmt.Errorf(`write the place like this: --from "bar 12"`)
	}
	for _, m := range p.Measures {
		if m.Number == number {
			return m.Start, nil
		}
	}
	return 0, fmt.Errorf("there is no measure %d. The last one is %d", number, p.Measures[len(p.Measures)-1].Number)
}

// useSounds finds the sounds of the players, and says how to get recordings that are missing.
func (r *request) useSounds(p *plan.Plan, stdout io.Writer) error {
	if r.simple {
		err := studio.Clips(p, filepath.Dir(r.song))
		plugins.Use(p)
		warn(stdout, p.Warnings)
		return err
	}
	missing, err := studio.Sounds(p, filepath.Dir(r.song))
	if err != nil {
		return err
	}
	warn(stdout, p.Warnings)
	if len(missing.Files) > 0 {
		fmt.Fprintf(stdout, "Simple built-in sounds are used for: %s.\nTo hear recorded ones (%s), run: muse sounds get %s\n",
			missing.Instruments(), studio.Megabytes(missing.Size), quoted(r.song))
	}
	return nil
}

func warn(stdout io.Writer, warnings []string) {
	for _, w := range warnings {
		fmt.Fprintln(stdout, "Warning:", diag.Clean(w))
	}
}

// quoted puts a file name in quotes if a command line would read it as two.
func quoted(name string) string {
	if strings.Contains(name, " ") {
		return `"` + name + `"`
	}
	return name
}

func clock(t timing.Flicks) string {
	s := int(t.Seconds() + 0.5)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ---- muse export midi ----

func export(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "musicxml" {
		return exportMusicXML(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "midi" {
		fmt.Fprintln(stderr, "Write the format: muse export midi song.muse, or muse export musicxml song.muse")
		return 2
	}
	r, err := soundRequest(args[1:])
	if err == nil && (r.from != "" || r.volume != 1 || r.simple || r.room != "" || r.loudness != nil || r.players) {
		err = errors.New("muse export midi only takes the options --piece and --feel")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	p, ok := r.perform(stderr)
	if !ok {
		return 1
	}
	name := r.name(".mid")
	shared := 0
	err = studio.Replace(name, func(part string) error {
		f, err := os.Create(part)
		if err != nil {
			return err
		}
		shared, err = midi.Write(f, p)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		fmt.Fprintln(stderr, "Muse cannot write", name+":", err)
		return 1
	}
	fmt.Fprintln(stdout, "Wrote", name)
	if p.Designed() {
		fmt.Fprintln(stdout, "MIDI has no effects and no sounds of your own, so the file has only the notes, the volume and the side of each player.")
	}
	if len(p.Free) > 0 {
		fmt.Fprintf(stdout, "These keep their own tempo, so in MIDI they sound right but do not line up with the measures: %s.\n", strings.Join(p.Free, ", "))
	}
	if shared > 0 {
		fmt.Fprintf(stdout, "MIDI has room for 16 instruments. %d of yours will sound like another one.\n", shared)
	}
	return 0
}

// ---- muse render and muse play ----

// prepare does what render and play share. The caller must close the engine.
func (r *request) prepare(stdout, stderr io.Writer) (e *engine.Engine, p *plan.Plan, from timing.Flicks, ok bool) {
	p, ok = r.perform(stderr)
	if !ok {
		return nil, nil, 0, false
	}
	from, err := place(p, r.from)
	if err == nil {
		err = r.useSounds(p, stdout)
	}
	if err == nil {
		studio.SetRoom(p, r.room)
		var path string
		if path, err = engine.Find(); err == nil {
			e, err = engine.Start(path)
		}
	}
	if err == nil {
		if err = e.Load(p); err != nil {
			e.Close()
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, 0, false
	}
	return e, p, from, true
}

func render(args []string, stdout, stderr io.Writer) int {
	r, err := soundRequest(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	name := r.name(".wav")
	if !slices.Contains([]string{".wav", ".flac", ".mp3", ".ogg", ".opus", ".m4a"}, strings.ToLower(filepath.Ext(name))) {
		fmt.Fprintf(stderr, "%s must end with .wav, .flac, .mp3, .ogg, .opus or .m4a\n", name)
		return 2
	}
	e, p, from, ok := r.prepare(stdout, stderr)
	if !ok {
		return 1
	}
	defer e.Close()
	var players []studio.PlayerFile
	if r.players {
		players = studio.PlayerFiles(p, name)
	}
	wish := engine.Wish{From: from, Loudness: r.loudness, Tags: map[string]string{"title": p.Title, "comment": strings.Join(p.Credits, "\n")}}
	m, err := studio.Render(e, wish, name, players, e.Stop)
	if err != nil {
		fmt.Fprintln(stderr, "Muse cannot write", name+":", err)
		return 1
	}
	warn(stdout, m.Troubles)
	fmt.Fprintf(stdout, "Wrote %s (%s)\n", name, clock(timing.Flicks(m.Seconds*timing.PerSecond)))
	for _, x := range players {
		fmt.Fprintln(stdout, "Wrote", x.File)
	}
	if m.Loudness != nil {
		fmt.Fprintf(stdout, "Loudness: %s\n", studio.Units(m.Loudness))
	}
	if r.loudness != nil && (m.Loudness == nil || math.Abs(*m.Loudness-*r.loudness) > 0.1) {
		fmt.Fprintf(stdout, "Warning: Muse could not bring it to %.1f LUFS.\n", *r.loudness)
	}
	tooLoud(stdout, m.Held, r.volume)
	return 0
}

// tooLoud says when the loudest moments had to be turned down so much that people may hear it.
func tooLoud(w io.Writer, held, volume float64) {
	if held >= studio.Held {
		fmt.Fprintf(w, "The loudest moments were turned down by %.0f dB, so that they are not distorted. To keep them as written, try: --volume %d%%\n", held, max(1, int(100*volume*math.Pow(10, -held/20))))
	}
}

// loudness measures a piece and tells how loud everyone is.
func loudness(args []string, stdout, stderr io.Writer) int {
	r, err := soundRequest(args)
	if err == nil && (r.out != "" || r.loudness != nil || r.players) {
		err = errors.New("muse loudness needs only a .muse file")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	e, p, from, ok := r.prepare(stdout, stderr)
	if !ok {
		return 1
	}
	defer e.Close()
	m, err := e.Render(engine.Wish{From: from, Apart: true})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if m.Loudness == nil {
		fmt.Fprintf(stdout, "%s is silent.\n", p.Title)
		return 0
	}
	fmt.Fprintf(stdout, "%s\n  Loudness: %s\n  Highest peak: %.1f dB\n  Loudest place: %s\n", p.Title, studio.Units(m.Loudness), 20*math.Log10(m.Peak), measureAt(p, m.Loudest))
	if len(m.Players) > 1 {
		fmt.Fprint(stdout, "\nEach player alone:\n")
		slices.SortStableFunc(m.Players, func(a, b engine.Alone) int { return cmp.Compare(b.Level(), a.Level()) })
		for _, x := range m.Players {
			fmt.Fprintf(stdout, "  %-30s %s\n", x.Name, studio.Units(x.Loudness))
		}
	}
	fmt.Fprintf(stdout, "\nStreaming services play music at about %.0f LUFS. For a file with that loudness: muse render %s --loudness streaming\n", studio.Streaming, quoted(r.song))
	tooLoud(stdout, m.Held, r.volume)
	return 0
}

func play(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	r, err := soundRequest(args)
	switch {
	case err != nil:
	case r.out != "":
		err = fmt.Errorf("muse play needs a .muse file, not %s", r.out)
	case r.loudness != nil || r.players:
		err = errors.New("--loudness and --players are for muse render")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	e, p, from, ok := r.prepare(stdout, stderr)
	if !ok {
		return 1
	}
	defer e.Close()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	if err := e.Play(from, os.Getenv("MUSE_SILENT") == ""); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	typed := make(chan string)
	gone := make(chan struct{})
	defer close(gone)
	go func() {
		lines := bufio.NewScanner(stdin)
		for lines.Scan() {
			select {
			case typed <- strings.TrimSpace(lines.Text()):
			case <-gone:
				return
			}
		}
	}()
	fmt.Fprintf(stdout, "Playing %s (%s). Enter: pause. A number: go to that measure. q: stop.\n", p.Title, clock(p.Length))
	screen := isTerminal(stdout)
	paused, shown := false, ""
	for {
		select {
		case <-stop:
			fmt.Fprintln(stdout)
			return 0
		case line := <-typed:
			switch line {
			case "q":
				return 0
			case "":
				if paused = !paused; paused {
					e.Pause()
					fmt.Fprintln(stdout, "Paused. Enter: go on.")
				} else {
					e.Resume()
				}
			default:
				to, err := place(p, line)
				if err != nil {
					fmt.Fprintln(stdout, "Enter: pause. A number: go to that measure. q: stop.")
					continue
				}
				e.Seek(to)
			}
		case m, ok := <-e.Messages():
			m, err := e.Check(m, ok)
			if err != nil {
				fmt.Fprintf(stderr, "\nThe music stopped: %v\n", err)
				return 1
			}
			if m.Type == "trouble" {
				if screen {
					fmt.Fprintln(stdout)
				}
				warn(stdout, []string{m.Text})
				continue
			}
			if text := measureAt(p, m.At); screen && !paused && text != shown {
				fmt.Fprintf(stdout, "\r%-40s", text)
				shown = text
			}
			if m.Type == "ended" {
				if screen {
					fmt.Fprintln(stdout)
				}
				tooLoud(stdout, m.Held, r.volume)
				if m.Dropouts > 0 {
					fmt.Fprintln(stdout, "Warning: the computer was too slow, so there were gaps in the sound.")
				}
				return 0
			}
		}
	}
}

func measureAt(p *plan.Plan, at timing.Flicks) string {
	i := sort.Search(len(p.Measures), func(i int) bool { return p.Measures[i].Start > at }) - 1
	if i < 0 {
		return ""
	}
	return fmt.Sprintf("Measure %d   %s", p.Measures[i].Number, clock(min(at, p.Length)))
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// ---- muse sounds ----

func soundsCommand(args []string, stdout, stderr io.Writer) int {
	catalog := sounds.Load()
	folder, err := sounds.Folder()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch {
	case len(args) == 0:
		fmt.Fprintf(stdout, "Recorded instruments, kept in %s:\n\n", folder)
		for _, name := range catalog.Names() {
			state := "ready"
			if missing := catalog.Missing(folder, name); len(missing) > 0 {
				state = studio.Megabytes(sounds.Size(missing)) + " to download"
			}
			s := catalog.Sources[catalog.Instruments[name].Source]
			fmt.Fprintf(stdout, "  %-20s  %-18s  %s, %s\n", name, state, s.Name, s.Licence)
		}
		fmt.Fprint(stdout, "\nTo download what a piece needs, run: muse sounds get song.muse\nTo download whole instruments: muse sounds get Violin Cello\nWho recorded them: muse sounds credits\n")
		return 0
	case args[0] == "credits" && len(args) == 1:
		for _, name := range catalog.Names() {
			s := catalog.Sources[catalog.Instruments[name].Source]
			fmt.Fprintf(stdout, "%s: %s by %s, %s, %s\n", name, s.Name, s.Author, s.Licence, s.Page)
			if s.Changes != "" {
				fmt.Fprintf(stdout, "  Changed for Muse: %s\n", s.Changes)
			}
		}
		return 0
	case args[0] == "get" && len(args) > 1:
		return getSounds(catalog, folder, args[1:], stdout, stderr)
	}
	fmt.Fprintln(stderr, "Write: muse sounds, muse sounds get Violin, or muse sounds credits")
	return 2
}

func getSounds(catalog *sounds.Catalog, folder string, args []string, stdout, stderr io.Writer) int {
	wanted := map[string]map[string]sounds.File{} // by instrument and path
	add := func(name string, files []sounds.File) {
		if wanted[name] == nil {
			wanted[name] = map[string]sounds.File{}
		}
		for _, f := range files {
			wanted[name][f.Path] = f
		}
	}
	for _, a := range args {
		if _, ok := catalog.Instruments[a]; ok {
			add(a, catalog.Missing(folder, a))
			continue
		}
		if !strings.HasSuffix(a, ".muse") {
			fmt.Fprintf(stderr, "There is no recorded sound for %s. To see all: muse sounds\n", a)
			return 2
		}
		music, ok := compile(a, stderr)
		if !ok {
			return 1
		}
		files, err := studio.Needed(music, folder)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for name, list := range files {
			add(name, list)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		files := slices.Collect(maps.Values(wanted[name]))
		total := sounds.Size(files)
		if total == 0 {
			fmt.Fprintf(stdout, "%s: ready\n", name)
			continue
		}
		fmt.Fprintf(stdout, "%s: downloading %s", name, studio.Megabytes(total))
		got, screen, shown := int64(0), isTerminal(stdout), time.Time{}
		err := catalog.Get(ctx, folder, name, files, func(size int64) {
			got += size
			if screen && time.Since(shown) > 200*time.Millisecond {
				fmt.Fprintf(stdout, "\r%s: downloading %s, %d%% ", name, studio.Megabytes(total), 100*got/total)
				shown = time.Now()
			}
		})
		if err != nil {
			fmt.Fprintf(stderr, "\n%v\nRun the same command to go on from here.\n", err)
			return 1
		}
		fmt.Fprint(stdout, ". Ready.\n")
	}
	return 0
}
