package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"muselang/internal/analysis"
	"muselang/internal/diag"
	"muselang/internal/studio"
)

// checkOptions are what the user wrote after muse check.
type checkOptions struct {
	deep, machine, verbose bool
	style                  string
	files                  []string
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
	if !o.deep && (o.style != "" || o.verbose) {
		return o, errors.New("--style and --verbose belong to the deep check: muse check --deep")
	}
	return o, nil
}

// deepVersion changes when other programs have to read the result in another way.
const deepVersion = 1

// checkDeep judges how the pieces of a file are built.
func checkDeep(name string, o checkOptions, stdout, stderr io.Writer) bool {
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
	found := &diag.List{}
	reports, err := studio.Deep(context.Background(), c.Music, set, o.style, found)
	if err != nil {
		fmt.Fprintln(stderr, "muse:", err)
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
