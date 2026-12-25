package packages

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"musicalang/internal/soundfont"
	"musicalang/internal/sounds"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// Check looks for mistakes in the music of a package, and for sound files that are missing.
func (c *Contents) Check(root *os.Root) error {
	music := 0
	for _, f := range c.files {
		if path.Ext(f.name) != ".muse" {
			continue
		}
		music++
		text, err := studio.ReadInside(root.Name(), filepath.FromSlash(f.name))
		if err != nil {
			return err
		}
		name := filepath.Join(root.Name(), filepath.FromSlash(f.name))
		read := studio.Compile(name, text, studio.Loader(name, nil))
		if !read.Fine() {
			return fmt.Errorf("%s has mistakes. To see them, run: musica check %s", f.name, name)
		}
		for _, d := range read.File.Decls {
			if i, ok := d.(*syntax.Instrument); ok {
				if err := c.sounds(root, path.Dir(f.name), i); err != nil {
					return fmt.Errorf("%s: %w", f.name, err)
				}
			}
		}
	}
	if music == 0 {
		return errors.New("it has no .muse file, so nobody can use it")
	}
	return nil
}

func (c *Contents) sounds(root *os.Root, folder string, i *syntax.Instrument) error {
	for _, l := range i.Layers {
		if err := c.sounds(root, folder, l); err != nil {
			return err
		}
	}
	for _, p := range i.Properties {
		if p.Name.Text != "sound" && p.Name.Text != "technique" {
			continue
		}
		name := path.Join(folder, strings.ReplaceAll(p.Values[len(p.Values)-1].Text, `\`, "/"))
		if strings.EqualFold(path.Ext(name), ".sfz") {
			if _, err := sounds.ReadSFZ(root, name); err != nil {
				return err
			}
			continue
		}
		f, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return fmt.Errorf("the sound file %s is missing", name)
		}
		info, err := f.Stat()
		if err == nil {
			_, err = soundfont.Read(f, info.Size())
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("the sound file %s cannot be used: %w", name, err)
		}
	}
	return nil
}

// Pack writes the package as a zip file.
func (c *Contents) Pack(to io.Writer) error {
	z := zip.NewWriter(to)
	for _, f := range c.files {
		out, err := z.Create(f.name)
		if err != nil {
			return err
		}
		in, err := f.open()
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if err = errors.Join(err, in.Close()); err != nil {
			return err
		}
	}
	return z.Close()
}
