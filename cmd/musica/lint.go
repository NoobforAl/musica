package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"musicalang/docs"
	"musicalang/internal/analysis"
	"musicalang/internal/diag"
	"musicalang/internal/lint"
	"musicalang/internal/listening"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
)

// settings reads the muse.toml that belongs to a piece.
func settings(song string, stderr io.Writer) (*project.Project, bool) {
	p, err := project.Find(filepath.Dir(song))
	if bad, ok := errors.AsType[*project.Mistake](err); ok {
		bad.File = near(bad.File)
		style.Print(stderr, bad.Diagnostic)
	} else if err != nil {
		fmt.Fprintln(stderr, diag.Clean(err.Error()))
	}
	return p, err == nil
}

// lintFiles reads the options of musica lint, and checks each file.
func lintFiles(args []string, stdout, stderr io.Writer) int {
	var files []string
	profile, machine := "", false
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		switch name {
		case "--json":
			machine = true
		case "--profile":
			if !joined {
				if i++; i < len(args) {
					value = args[i]
				}
			}
			if err := (&project.Project{}).Profile(value); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			profile = value
		default:
			files = append(files, args[i])
		}
	}
	return each(files, stdout, stderr, func(name string, stdout, stderr io.Writer) bool {
		return lintFile(name, profile, machine, stdout, stderr)
	})
}

// forMachines writes each message on a line. Places are counted in bytes, lines from 1.
func forMachines(w io.Writer, list *diag.List) {
	out := json.NewEncoder(w)
	place := func(f *source.File, at source.Span) map[string]any {
		return map[string]any{"file": f.Name, "line": f.Line(at.Start), "start": at.Start, "end": at.End}
	}
	for _, d := range list.Sorted() {
		x := place(d.File, d.Span)
		x["code"], x["severity"], x["message"], x["help"] = d.Code, d.Severity.String(), d.Message, d.Help
		x["where"], x["why"], x["label"] = d.Where, d.Why, d.Label
		also := []any{}
		for _, p := range d.Also {
			y := place(p.File, p.Span)
			y["label"] = p.Label
			also = append(also, y)
		}
		x["also"] = also
		if d.Fix != nil {
			x["fix"] = map[string]any{"title": d.Fix.Title, "start": d.Fix.Span.Start, "end": d.Fix.Span.End, "text": d.Fix.Text}
		}
		_ = out.Encode(x)
	}
}

// lintFile warns about music that people cannot play.
func lintFile(name, profile string, machine bool, stdout, stderr io.Writer) bool {
	set, ok := settings(name, stderr)
	if !ok {
		return false
	}
	if profile != "" {
		_ = set.Profile(profile) // it was checked
	}
	music, ok := compile(name, stderr)
	if !ok {
		return false
	}
	diags := &diag.List{}
	studio.Lint(music, set, diags)
	if machine {
		forMachines(stdout, diags)
		return diags.Errors() == 0
	}
	printAll(stdout, diags)
	switch n := len(diags.Sorted()); n {
	case 0:
		fmt.Fprintf(stdout, "%s: no warnings\n", name)
	case 1:
		fmt.Fprintf(stdout, "%s: 1 warning. To learn more: musica explain %s\n", name, diags.Sorted()[0].Code)
	default:
		fmt.Fprintf(stdout, "%s: %d warnings. To learn more: musica explain %s\n", name, n, diags.Sorted()[0].Code)
	}
	return diags.Errors() == 0
}

func explain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "Write one code: musica explain P201")
		return 2
	}
	if len(args) == 0 {
		fmt.Fprint(stdout, "Musica warns about these with musica lint:\n\n")
		for _, r := range lint.Rules {
			fmt.Fprintf(stdout, "  %s  %s\n", r.Code, r.Title)
		}
		fmt.Fprint(stdout, "\nMusica tells about these with musica check --deep:\n\n")
		for _, r := range analysis.Rules {
			fmt.Fprintf(stdout, "  %s  %s\n", r.Code, r.Title)
		}
		fmt.Fprint(stdout, "\nMusica tells about these with musica check --sound:\n\n")
		for _, r := range listening.Rules {
			fmt.Fprintf(stdout, "  %s  %s\n", r.Code, r.Title)
		}
		fmt.Fprint(stdout, "\nMistakes that stop the music, such as:\n\n")
		for _, m := range docs.Codes() {
			if strings.HasPrefix(m[0], "E") {
				fmt.Fprintf(stdout, "  %s  %s\n", m[0], m[1])
			}
		}
		fmt.Fprint(stdout, "\nTo learn more, run: musica explain P201, or musica explain E301\n")
		return 0
	}
	code := strings.ToUpper(args[0])
	for _, r := range slices.Concat(lint.Rules, analysis.Rules, listening.Rules) {
		if r.Code == code {
			fmt.Fprintf(stdout, "%s: %s\n\n%s\n\nExample: %s.\n\nTo accept it in one measure, write this before the measure:\n  allow %s \"the reason\"\n\nTo change it for a whole project, write in muse.toml:\n  [lint.severity]\n  %s = \"off\"     # or \"warning\", or \"error\"\n",
				r.Code, r.Title, r.About, r.Example, r.Code, r.Code)
			return 0
		}
	}
	text, help, ok := docs.Message(code)
	if !ok {
		fmt.Fprintf(stderr, "Musica has no message with the code %q.\n", args[0])
		return 2
	}
	example, ok := docs.Example(code)
	if !ok {
		fmt.Fprintf(stdout, "%s, for example: %s\nTry: %s\n", code, text, help)
		return 0
	}
	right := example.Right
	fmt.Fprintf(stdout, "%s, for example:\n\n", code)
	brief := style
	brief.Brief = true
	for _, d := range studio.Compile("song.muse", example.Source, studio.Loader("song.muse", nil)).Diags.Sorted() {
		if d.Code != code {
			continue
		}
		brief.Print(stdout, d)
		if x := d.Fix; x != nil && right == "" {
			right = example.Source[:x.Span.Start] + x.Text + example.Source[x.Span.End:]
		}
		break
	}
	if right != "" {
		fmt.Fprintf(stdout, "Corrected:\n\n")
		for line := range strings.Lines(right) {
			fmt.Fprintf(stdout, "    %s", line)
		}
	}
	return 0
}
