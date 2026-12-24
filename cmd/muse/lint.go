package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"muselang/docs"
	"muselang/internal/diag"
	"muselang/internal/ir"
	"muselang/internal/lint"
	"muselang/internal/project"
	"muselang/internal/source"
)

// settings reads the muse.toml that belongs to a piece.
func settings(song string, stderr io.Writer) (*project.Project, bool) {
	p, err := project.Find(filepath.Dir(song))
	if err != nil {
		fmt.Fprintln(stderr, diag.Clean(err.Error()))
	}
	return p, err == nil
}

// lintFile warns about music that people cannot play.
func lintFile(name string, stdout, stderr io.Writer) bool {
	set, ok := settings(name, stderr)
	if !ok {
		return false
	}
	music, ok := compile(name, stderr)
	if !ok {
		return false
	}
	pieces := append([]*ir.Piece(nil), music.Pieces...)
	if music.Main != nil {
		for _, p := range music.Main.Plays {
			if p.Made != nil {
				pieces = append(pieces, p.Made)
			}
		}
	}
	diags := &diag.List{}
	for _, p := range pieces {
		for _, f := range lint.Piece(p) {
			severity := diag.Warning
			switch set.Lint.Severity[f.Code] {
			case "error":
				severity = diag.Error
			case "off":
				continue
			}
			diags.Add(message(f, severity, music.Sources, len(pieces) > 1))
		}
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

func message(f *lint.Finding, severity diag.Severity, files map[string]*source.File, several bool) diag.Diagnostic {
	d := diag.Diagnostic{
		Severity: severity, Code: f.Code, File: files[f.Origin.File], Span: f.Origin.Span, Message: f.Message, Help: f.Help, Why: f.Why,
		Where: fmt.Sprintf("measure %d, beat %s, %s", f.Measure, f.Beat, f.Player),
	}
	if several {
		d.Where = f.Piece + ", " + d.Where
	}
	if f.Count > 1 {
		d.Where += fmt.Sprintf(", %d times in all", f.Count)
	}
	if f.Call != nil {
		d.From = &diag.Place{File: files[f.Call.Origin.File], Span: f.Call.Origin.Span}
	}
	return d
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
