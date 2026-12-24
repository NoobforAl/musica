package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"muselang/internal/diag"
	"muselang/internal/syntax"
	"muselang/internal/view"
)

// viewOptions reads --by and --only, and returns what is left.
func viewOptions(args []string) (by string, only, rest []string, err error) {
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		if name != "--by" && name != "--only" {
			rest = append(rest, args[i])
			continue
		}
		if !joined {
			if i++; i < len(args) {
				value = args[i]
			}
		}
		if name == "--by" {
			if by = value; by != "part" && by != "measure" {
				return "", nil, nil, errors.New("write --by part or --by measure")
			}
			continue
		}
		for n := range strings.SplitSeq(value, ",") {
			if n = strings.TrimSpace(n); n != "" {
				only = append(only, n)
			}
		}
		if len(only) == 0 {
			return "", nil, nil, errors.New("write the players: --only alto,tenor")
		}
	}
	return by, only, rest, nil
}

// viewFile shows a piece by measure or by part. The file stays as it is.
func viewFile(args []string, stdout, stderr io.Writer) int {
	by, only, files, err := viewOptions(args)
	if err != nil {
		fmt.Fprintln(stderr, "muse:", err)
		return 2
	}
	if len(files) == 0 {
		files, _ = filepath.Glob("*.muse")
	}
	if len(files) != 1 || strings.HasPrefix(files[0], "-") {
		fmt.Fprintln(stderr, "Write one file: muse view song.muse --by part")
		return 2
	}
	text, ok := turn(files[0], by, only, stderr)
	if !ok {
		return 1
	}
	for line := range strings.Lines(text) {
		fmt.Fprintln(stdout, diag.Clean(strings.TrimRight(line, "\n")))
	}
	return 0
}

// turnFile writes a file in the other view.
func turnFile(name, by string, stdout, stderr io.Writer) bool {
	old, err := os.ReadFile(name)
	if err != nil {
		fmt.Fprintf(stderr, "Muse cannot read %s: %v\n", name, err)
		return false
	}
	text, ok := turn(name, by, nil, stderr)
	if !ok {
		fmt.Fprintf(stderr, "%s was not changed.\n", name)
		return false
	}
	if text == string(old) {
		return true
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return false
	}
	fmt.Fprintf(stdout, "Wrote %s by %s. The music is the same.\n", name, by)
	return true
}

func turn(name, by string, only []string, stderr io.Writer) (string, bool) {
	if _, ok := compile(name, stderr); !ok {
		return "", false
	}
	text, err := os.ReadFile(name)
	if err != nil {
		fmt.Fprintf(stderr, "Muse cannot read %s: %v\n", name, err)
		return "", false
	}
	o := view.Options{ByPart: by == "part", Only: only}
	if by == "" { // as the file is written
		f, _, ok := parse(name, stderr)
		if !ok {
			return "", false
		}
		o.ByPart = hasParts(f)
	}
	out, err := view.Turn(filepath.ToSlash(name), string(text), func(other string) (string, error) { return readUsed(name, other) }, o)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s\n", name, diag.Clean(err.Error()))
		return "", false
	}
	return out, true
}

func hasParts(f *syntax.File) bool {
	var look func([]syntax.Stmt) bool
	look = func(body []syntax.Stmt) bool {
		return slices.ContainsFunc(body, func(s syntax.Stmt) bool {
			switch s := s.(type) {
			case *syntax.Part:
				return true
			case *syntax.Section:
				return look(s.Body)
			case *syntax.Repeat:
				return look(s.Body)
			}
			return false
		})
	}
	return slices.ContainsFunc(f.Decls, func(d syntax.Decl) bool {
		c, ok := d.(*syntax.Composition)
		return ok && look(c.Body)
	})
}
