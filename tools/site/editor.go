package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"musicalang/internal/sounds"
	"musicalang/internal/studio"
)

// starter is a piece that the editor can open, with the files that it uses.
type starter struct {
	ID    string            `json:"id"`
	Title string            `json:"title"`
	Files map[string]string `json:"files"` // the piece itself has the name of the example
}

// editor is the page where people write music without installing anything. editors/web builds
// the program for it into dist/editor.
func (s *site) editor() error {
	all := []starter{}
	add := func(id, title, file string) error {
		files, err := s.together(file)
		if err == nil && files != nil {
			all = append(all, starter{id, title, files})
		}
		return err
	}
	if err := add("canon", "Canon", "site/canon.muse"); err != nil {
		return err
	}
	text, err := s.read("examples/README.md")
	if err != nil {
		return err
	}
	for _, m := range exampleLine.FindAllStringSubmatch(text, -1) {
		if err := add(m[2], m[1], "examples/"+m[2]+".muse"); err != nil {
			return err
		}
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}

	folder := filepath.Join(s.root, "dist", "editor")
	size := 0
	list, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, f := range list {
		content, err := os.ReadFile(filepath.Join(folder, f.Name()))
		if err != nil {
			return err
		}
		s.files["editor/"+f.Name()] = content
		if strings.HasSuffix(f.Name(), ".gz") {
			size += len(content)
		}
	}
	p := &page{URL: "editor.html", Title: "Try Musica in your browser", Nav: "Try it", Kind: "editor",
		About: "Write music as text in your browser, see it as sheet music and hear the notes. Nothing to install."}
	p.Body, err = s.fill("editor.html", map[string]any{
		"Title": p.Title, "Examples": template.JS(b), "Built": s.files["editor/editor.js"] != nil && s.files["editor/THIRD-PARTY.txt"] != nil,
		"Size":        (size + 3_500_000 + 500_000) / 1_000_000, // with Verovio, which the web server packs
		"Instruments": len(sounds.Load().Instruments) - 2,
	})
	s.add(p)
	s.find(p.Title, p.URL, "Page", "")
	return err
}

// together is a piece and all files that it uses, by their names beside it. It is nil for a piece
// with a sound file, which the browser cannot play.
func (s *site) together(file string) (map[string]string, error) {
	text, err := s.read(file)
	if err != nil {
		return nil, err
	}
	name := filepath.ToSlash(filepath.Join(s.root, filepath.FromSlash(file)))
	files, silent := map[string]string{path.Base(file): text}, true
	load := studio.Loader(name, nil)
	c := studio.Compile(name, text, func(other string) (string, error) {
		text, err := load(other)
		if err == nil && strings.HasSuffix(other, ".muse") {
			beside, err := filepath.Rel(filepath.Dir(name), other)
			if err != nil {
				return "", err
			}
			files[filepath.ToSlash(beside)] = strings.ReplaceAll(text, "\r\n", "\n")
		}
		silent = silent && (strings.HasSuffix(other, ".muse") || strings.HasSuffix(other, "/"))
		return text, err
	})
	if !c.Fine() {
		return nil, fmt.Errorf("%s: %s", file, c.Diags.Sorted()[0].Message)
	}
	if !silent {
		return nil, nil
	}
	return files, nil
}
