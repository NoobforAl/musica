// Package studio does what the command line and the editor both need: it reads a piece with
// the files that belong to it, checks it, and finds its sounds. So both always agree.
package studio

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"muselang/internal/diag"
	"muselang/internal/ir"
	"muselang/internal/lint"
	"muselang/internal/project"
	"muselang/internal/sema"
	"muselang/internal/source"
	"muselang/internal/syntax"
)

// Checked is a file that was read, with everything that is wrong in it.
type Checked struct {
	File  *syntax.File
	Music *ir.Music // only complete if there are no mistakes
	Diags *diag.List
}

// Fine reports whether there are no mistakes.
func (c *Checked) Fine() bool { return c.Diags.Errors() == 0 }

// Open gives the text of a file that is open in an editor. It may be nil.
type Open func(name string) (text string, ok bool)

// Compile checks a text. load reads the files that it uses. See Loader.
func Compile(name, text string, load sema.Load) *Checked {
	c := &Checked{Diags: &diag.List{}}
	c.File = syntax.Parse(source.New(filepath.ToSlash(name), text), c.Diags)
	c.Music = sema.Compile(c.File, load, c.Diags)
	return c
}

// Loader reads the files that a piece uses from its folder, or from open.
func Loader(name string, open Open) sema.Load {
	name = filepath.ToSlash(name)
	return func(other string) (string, error) {
		if open != nil && !isSound(other) {
			if text, ok := open(other); ok {
				return text, nil
			}
		}
		return readUsed(name, other)
	}
}

// readUsed reads a file that a piece uses.
func readUsed(piece, other string) (string, error) {
	inside, err := filepath.Rel(path.Dir(path.Clean(piece)), other)
	if err != nil {
		return "", err
	}
	if isSound(other) {
		return lengthOf(filepath.Dir(piece), inside)
	}
	if strings.HasSuffix(other, "/") {
		names, err := ListInside(filepath.Dir(piece), inside)
		return strings.Join(names, "\n"), err
	}
	return ReadInside(filepath.Dir(piece), inside)
}

// ListInside gives the .muse files directly in a folder, in alphabetical order. The folder is
// inside another one that may come from someone else, so links must not lead out of that.
func ListInside(folder, name string) (names []string, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if info, err := root.Stat(name); err != nil || !info.IsDir() {
		return nil, errors.New("this is not a folder")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	list, err := f.Readdirnames(mostNames)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	for _, n := range list {
		if !strings.HasSuffix(n, ".muse") || strings.HasPrefix(n, ".") || strings.ContainsAny(n, "\r\n") {
			continue
		}
		if info, err := root.Stat(filepath.Join(name, n)); err == nil && info.Mode().IsRegular() {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, nil
}

// mostNames is how many files of a folder are looked at.
const mostNames = 10_000

// maxFile is the most bytes of a file that another file uses. Music is much smaller.
const maxFile = 8 << 20

// ReadInside reads a file in a folder that may come from someone else. os.Root refuses links
// that lead out of the folder. Only ordinary files count: a device or a pipe could have no end.
func ReadInside(folder, name string) (string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(name) // before opening, because opening a pipe waits
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("this is not an ordinary file")
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	text, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err == nil && len(text) > maxFile {
		err = errors.New("this file is too large")
	}
	if err != nil {
		return "", err
	}
	return string(text), nil
}

// Lint adds warnings about music that people cannot play.
func Lint(music *ir.Music, set *project.Project, to *diag.List) {
	pieces := append([]*ir.Piece(nil), music.Pieces...)
	if music.Main != nil {
		for _, p := range music.Main.Plays {
			if p.Made != nil {
				pieces = append(pieces, p.Made)
			}
		}
	}
	for _, p := range pieces {
		for _, f := range lint.Piece(p, set.Rules()) {
			severity := diag.Warning
			if f.Certainty == lint.Hint {
				severity = diag.Info
			}
			switch set.Lint.Severity[f.Code] {
			case "error":
				severity = diag.Error
			case "off":
				continue
			}
			to.Add(message(f, severity, music.Sources, len(pieces) > 1))
		}
	}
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
