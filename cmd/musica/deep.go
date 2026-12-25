package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"musicalang/internal/analysis"
	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/ir"
	"musicalang/internal/listening"
	"musicalang/internal/plugins"
	"musicalang/internal/project"
	"musicalang/internal/studio"
)

// checkOptions are what the user wrote after musica check.
type checkOptions struct {
	deep, sound, simple, machine, verbose bool
	style                                 string
	files                                 []string
}

func readCheckOptions(args []string) (o checkOptions, err error) {
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		next := func() string {
			if !joined {
				if i++; i < len(args) {
					value = args[i]
				}
			}
			return value
		}
		switch name {
		case "--json":
			o.machine = true
		case "--format":
			switch next() {
			case "json":
				o.machine = true
			case "text":
				o.machine = false
			default:
				return o, fmt.Errorf("the format can be text or json, not %q", value)
			}
		case "--deep":
			o.deep = true
		case "--sound":
			o.sound = true
		case "--simple":
			o.simple = true
		case "--verbose":
			o.verbose = true
		case "--style":
			o.style = next()
			if !slices.Contains(analysis.Styles(), o.style) {
				return o, fmt.Errorf("the style can be %s, not %q", strings.Join(analysis.Styles(), ", "), o.style)
			}
		default:
			o.files = append(o.files, args[i])
		}
	}
	if !o.deep && o.style != "" {
		return o, errors.New("--style belongs to the deep check: musica check --deep")
	}
	if !o.deep && !o.sound && o.verbose {
		return o, errors.New("--verbose belongs to musica check --deep and musica check --sound")
	}
	if !o.sound && o.simple {
		return o, errors.New("--simple belongs to the sound check: musica check --sound")
	}
	return o, nil
}

// deepVersion changes when other programs have to read the result in another way.
const deepVersion = 1

// checkMore checks a file, and then how its music is built, how it sounds, or both.
func checkMore(name string, o checkOptions, stdout, stderr io.Writer) bool {
	if !o.machine && !check(name, false, stdout, stderr) {
		return false
	}
	set, ok := settings(name, stderr)
	if !ok {
		return false
	}
	text, ok := read(name, stderr)
	if !ok {
		return false
	}
	c := studio.Compile(name, text, studio.Loader(name, nil))
	if o.machine {
		forMachines(stdout, c.Diags)
	}
	if !c.Fine() {
		return false
	}
	fine := !o.deep || judge(name, c.Music, set, o, stdout, stderr)
	return (!o.sound || hear(name, c.Music, set, o, stdout, stderr)) && fine
}

// judge tells how the pieces of a file are built.
func judge(name string, music *ir.Music, set *project.Project, o checkOptions, stdout, stderr io.Writer) bool {
	found := &diag.List{}
	reports, err := studio.Deep(context.Background(), music, set, o.style, found)
	if err != nil {
		fmt.Fprintln(stderr, "musica:", err)
		return false
	}
	if o.machine {
		_ = json.NewEncoder(stdout).Encode(map[string]any{"deep": deepVersion, "file": name, "pieces": reports})
		return found.Errors() == 0
	}
	fmt.Fprintln(stdout)
	printAll(stdout, found)
	for _, r := range reports {
		printReport(stdout, r, o.verbose)
	}
	return found.Errors() == 0
}

// soundVersion is like deepVersion, for the sound check.
const soundVersion = 1

// hear checks the finished sound of a file: main, or each of its pieces.
func hear(name string, music *ir.Music, set *project.Project, o checkOptions, stdout, stderr io.Writer) bool {
	pieces := []string{""}
	if music.Main == nil {
		pieces = pieces[:0]
		for _, p := range music.Pieces {
			pieces = append(pieces, p.Name)
		}
	}
	// Ctrl+C must not leave the large temporary files behind.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	found := &diag.List{}
	reports := []*listening.Report{}
	for _, piece := range pieces {
		r, err := hearPiece(ctx, name, piece, music, set, o.simple, found)
		if err != nil {
			fmt.Fprintf(stderr, "Musica cannot check the sound of %s: %s\n", name, diag.Clean(err.Error()))
			return false
		}
		reports = append(reports, r)
	}
	if o.machine {
		_ = json.NewEncoder(stdout).Encode(map[string]any{"sound": soundVersion, "file": name, "pieces": reports})
		return found.Errors() == 0
	}
	fmt.Fprintln(stdout)
	printAll(stdout, found)
	for _, r := range reports {
		printSound(stdout, r, o.verbose)
	}
	return found.Errors() == 0
}

func hearPiece(ctx context.Context, name, piece string, music *ir.Music, set *project.Project, simple bool, found *diag.List) (*listening.Report, error) {
	p, err := studio.Plan(music, name, piece)
	if err != nil {
		return nil, err
	}
	built := "all instruments"
	if simple {
		err = studio.Clips(p, filepath.Dir(name))
		plugins.Use(p)
	} else {
		var missing studio.Missing
		missing, err = studio.Sounds(p, filepath.Dir(name))
		built = missing.Instruments()
	}
	if err != nil {
		return nil, err
	}
	studio.SetRoom(p, "")
	path, err := engine.Find()
	if err != nil {
		return nil, err
	}
	e, err := engine.Start(path)
	if err != nil {
		return nil, err
	}
	defer e.Close()
	return studio.Listen(ctx, e, p, music, piece, built, set, found)
}

func printSound(w io.Writer, r *listening.Report, verbose bool) {
	fmt.Fprintf(w, "%s, the finished sound\n\n  Loudness   %s\n", diag.Clean(r.Piece), studio.Units(r.Loudness))
	if len(r.Players) > 1 {
		side := "even"
		if r.Side >= 0.5 {
			side = fmt.Sprintf("the right is %.1f dB louder", r.Side)
		} else if r.Side <= -0.5 {
			side = fmt.Sprintf("the left is %.1f dB louder", -r.Side)
		}
		fmt.Fprintf(w, "  Sides      %s\n", side)
	}
	if len(r.Findings) == 0 && r.Loudness != nil {
		fmt.Fprintln(w, "  Musica found nothing unusual.")
	}
	if verbose && len(r.Players) > 0 {
		fmt.Fprintf(w, "  Low range  %.0f%% of the sound is between 100 and 300 Hz\n\n  player                          level   not covered by others\n", 100*r.Low)
		for _, x := range r.Players {
			fmt.Fprintf(w, "  %-28s %5.1f dB   %3.0f%%\n", diag.Clean(x.Name), x.Level, 100*x.Clear)
		}
	}
	for _, l := range r.Limits {
		fmt.Fprintln(w, "\n  "+diag.Clean(l))
	}
	fmt.Fprintln(w)
}

func printReport(w io.Writer, r *analysis.Report, verbose bool) {
	fmt.Fprintf(w, "%s, judged as %s music\n\n", diag.Clean(r.Piece), r.Style)
	enough := false
	for _, x := range r.Ratings {
		title := strings.ToUpper(x.Subject[:1]) + x.Subject[1:]
		if x.Value == nil {
			fmt.Fprintf(w, "  %-11s  –   not enough music to say: %s\n", title, x.Why)
			continue
		}
		enough = true
		fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  %-11s%3d   %s", title, *x.Value, diag.Clean(r.About(x))), " "))
		if verbose {
			for _, p := range x.Parts {
				fmt.Fprintf(w, "      %-22s %6.2f   usual %.2f to %.2f, counts %.1f times: %s\n", p.Name, p.Value, p.Low, p.High, p.Weight, p.About)
			}
		}
	}
	if enough {
		fmt.Fprintln(w, "\n  0 to 100 says how usual the music is for the style. It does not say how good it is.")
	}
	if verbose && len(r.Tension) > 0 {
		fmt.Fprintf(w, "\n  Tension of each measure, from 0 to 1\n\n  measure  total  dissonance   key  height  density  loudness  chords  rest\n")
		for _, t := range r.Tension {
			fmt.Fprintf(w, "  %7d  %5.2f  %10.2f  %4.2f  %6.2f  %7.2f  %8.2f  %6.2f  %4.2f\n", t.Measure, t.Total, t.Dissonance, t.Key, t.Height, t.Density, t.Loudness, t.Chords, t.Rest)
		}
	}
	for _, l := range r.Limits {
		fmt.Fprintln(w, "\n  "+l)
	}
	fmt.Fprintln(w)
}
