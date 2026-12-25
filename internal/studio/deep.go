package studio

import (
	"context"
	"fmt"
	"strings"

	"muselang/internal/analysis"
	"muselang/internal/diag"
	"muselang/internal/ir"
	"muselang/internal/project"
	"muselang/internal/source"
)

// pieces are all pieces of a file, also those that main makes from inputs.
func pieces(music *ir.Music) []*ir.Piece {
	all := append([]*ir.Piece(nil), music.Pieces...)
	if music.Main != nil {
		for _, p := range music.Main.Plays {
			if p.Made != nil {
				all = append(all, p.Made)
			}
		}
	}
	return all
}

// Deep judges how the pieces of a file are built, and adds what it found to the messages. A
// style that is not empty counts in place of the one in muse.toml.
func Deep(ctx context.Context, music *ir.Music, set *project.Project, style string, to *diag.List) ([]*analysis.Report, error) {
	o := set.Judging()
	if style != "" {
		o.Style = style
	}
	all := pieces(music)
	reports := make([]*analysis.Report, 0, len(all))
	for _, p := range all {
		r, err := analysis.Piece(ctx, p, o)
		if err != nil {
			return nil, err
		}
		kept := r.Findings[:0]
		for _, f := range r.Findings {
			severity, on := severityOf(set, f.Code, diag.Info)
			if !on {
				continue
			}
			f.Severity = severity.String()
			kept = append(kept, f)
			if d, ok := noted(f, severity, music.Sources); ok {
				if len(all) > 1 {
					d.Where = r.Piece + ", " + d.Where
				}
				to.Add(d)
			}
		}
		r.Findings = kept
		reports = append(reports, r)
	}
	return reports, nil
}

// severityOf is what the project says about a rule, or the usual severity.
func severityOf(set *project.Project, code string, usual diag.Severity) (s diag.Severity, on bool) {
	switch set.Lint.Severity[code] {
	case "error":
		return diag.Error, true
	case "warning":
		if usual == diag.Info && !strings.HasPrefix(code, "M") && !strings.HasPrefix(code, "S") {
			return usual, true // a hint of muse lint stays one
		}
		return diag.Warning, true
	case "off":
		return usual, false
	}
	return usual, true
}

// noted turns a finding into a message.
func noted(f *analysis.Finding, severity diag.Severity, files map[string]*source.File) (d diag.Diagnostic, ok bool) {
	file := files[f.Place.Origin.File]
	if file == nil {
		return d, false
	}
	d = diag.Diagnostic{
		Severity: severity, Code: f.Code, File: file, Span: f.Place.Origin.Span, Message: f.Message, Where: f.Place.Where(),
		Why: strings.Join(f.Evidence, "; ") + ". " + map[analysis.Kind]string{
			analysis.Fact: "A fact, not a mistake.", analysis.Observation: "An observation, not a mistake.", analysis.Interpretation: "An interpretation: others can hear it in another way.",
		}[f.Kind],
	}
	if f.More > 0 {
		d.Where += fmt.Sprintf(", and %d more like this", f.More)
	}
	for _, x := range f.Also {
		label := x.Where()
		if x.Label != "" {
			label += ": " + x.Label
		}
		d.See(files[x.Origin.File], x.Origin.Span, label)
	}
	if c := f.Place.Call; c != nil && files[c.Origin.File] != nil {
		d.From = &diag.Place{File: files[c.Origin.File], Span: c.Origin.Span}
	}
	return d, true
}
