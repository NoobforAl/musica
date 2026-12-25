package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/sounds"
	"musicalang/internal/syntax"
)

// marks are the words in the language for the styles of the recordings.
var marks = map[string]string{"short": "staccato", "pluck": "pizzicato", "tremolo": "tremolo"}

// listInstruments shows the instruments that come with Musica, or all about some of them.
func listInstruments(args []string, stdout, stderr io.Writer) int {
	catalog := sounds.Load()
	if len(args) == 0 {
		for _, g := range instrument.Groups {
			fmt.Fprintf(stdout, "%s\n", g.About)
			for _, name := range g.Names {
				i := instrument.Built[name]
				limits := "no limits"
				if i.Low != "" {
					limits = i.Low + " to " + i.High
				} else if i.Unpitched() {
					limits = "drums"
				}
				state := "simple sound"
				if _, ok := catalog.Instruments[i.Recorded]; ok {
					state = "recorded"
				}
				fmt.Fprintf(stdout, "  %-21s %-12s %s\n", name, limits, state)
			}
			fmt.Fprintln(stdout)
		}
		fmt.Fprintf(stdout, "Ensembles: %s\n\nMore about one of them: musica instruments Violin\n", strings.Join(slices.Sorted(maps.Keys(instrument.Ensembles)), ", "))
		return 0
	}
	for _, name := range args {
		if e := instrument.Ensembles[name]; e != nil {
			fmt.Fprintf(stdout, "%s: write \"players %s\", then use these names\n", name, name)
			for _, m := range e.Members {
				fmt.Fprintf(stdout, "  %-10s %s\n", m.As.Text, m.What.Text)
			}
			continue
		}
		i := instrument.Built[name]
		if i == nil {
			known := map[string]bool{}
			for n := range instrument.Built {
				known[n] = true
			}
			for n := range instrument.Ensembles {
				known[n] = true
			}
			fmt.Fprintf(stderr, "Musica has no instrument called %s.", name)
			if n := syntax.Closest(name, known); n != "" {
				fmt.Fprintf(stderr, " Did you mean %s?", n)
			}
			fmt.Fprintln(stderr)
			return 1
		}
		describe(i, catalog, stdout)
	}
	return 0
}

func describe(i *instrument.Instrument, catalog *sounds.Catalog, w io.Writer) {
	fmt.Fprintln(w, i.Name)
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(w, "  %-9s %s\n", name, value)
		}
	}
	if i.Low != "" {
		line("range", i.Low+" to "+i.High)
	}
	line("strings", strings.Join(i.Open, " "))
	if i.Frets > 0 {
		line("frets", fmt.Sprint(i.Frets))
	}
	line("drums", strings.Join(i.Drums, " "))
	line("clef", i.Clef)
	line("written", i.Written)
	from, ok := catalog.Instruments[i.Recorded]
	if !ok {
		line("sound", "a simple built-in one: "+i.Tone)
		return
	}
	s := catalog.Sources[from.Source]
	line("sound", fmt.Sprintf("recorded: %s, %s", s.Name, s.Licence))
	var own []string
	for _, style := range slices.Sorted(maps.Keys(from.Styles)) {
		if m := marks[style]; m != "" {
			own = append(own, m)
		}
	}
	if len(own) == 0 && len(from.Styles) > 0 {
		line("vowels", "ah eh ee oh oo")
	}
	line("also", strings.Join(own, ", "))
}
