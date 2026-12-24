package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"muselang/docs"
	"muselang/internal/diag"
	"muselang/internal/lint"
	"muselang/internal/project"
	"muselang/internal/studio"
)

// settings reads the muse.toml that belongs to a piece.
func settings(song string, stderr io.Writer) (*project.Project, bool) {
	p, err := project.Find(filepath.Dir(song))
	if err != nil {
		fmt.Fprintln(stderr, diag.Clean(err.Error()))
	}
	return p, err == nil
}

// lintFiles reads the options of muse lint, and checks each file.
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
		out := json.NewEncoder(stdout)
		for _, d := range diags.Sorted() {
			_ = out.Encode(map[string]any{
				"file": d.File.Name, "line": d.File.Line(d.Span.Start), "start": d.Span.Start, "end": d.Span.End, "code": d.Code,
				"severity": d.Severity.String(), "message": d.Message, "where": d.Where, "why": d.Why, "help": d.Help,
			})
		}
		return diags.Errors() == 0
	}
	printAll(stdout, diags)
	switch n := len(diags.Sorted()); n {
	case 0:
		fmt.Fprintf(stdout, "%s: no warnings\n", name)
	case 1:
		fmt.Fprintf(stdout, "%s: 1 warning. To learn more: muse explain %s\n", name, diags.Sorted()[0].Code)
	default:
		fmt.Fprintf(stdout, "%s: %d warnings. To learn more: muse explain %s\n", name, n, diags.Sorted()[0].Code)
	}
	return diags.Errors() == 0
}

func explain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "Write one code: muse explain P201")
		return 2
	}
	if len(args) == 0 {
		fmt.Fprint(stdout, "Muse warns about these with muse lint:\n\n")
		for _, r := range lint.Rules {
			fmt.Fprintf(stdout, "  %s  %s\n", r.Code, r.Title)
		}
		fmt.Fprint(stdout, "\nTo learn more, run: muse explain P201. It also knows the codes of mistakes, such as E301.\n")
		return 0
	}
	code := strings.ToUpper(args[0])
	for _, r := range lint.Rules {
		if r.Code == code {
			fmt.Fprintf(stdout, "%s: %s\n\n%s\n\nExample: %s.\n\nTo accept it in one measure, write this before the measure:\n  allow %s \"the reason\"\n\nTo change it for a whole project, write in muse.toml:\n  [lint.severity]\n  %s = \"off\"     # or \"warning\", or \"error\"\n",
				r.Code, r.Title, r.About, r.Example, r.Code, r.Code)
			return 0
		}
	}
	text, help, ok := docs.Message(code)
	if !ok {
		fmt.Fprintf(stderr, "Muse has no message with the code %q.\n", args[0])
		return 2
	}
	fmt.Fprintf(stdout, "%s, for example: %s\nTry: %s\n", code, text, help)
	return 0
}
