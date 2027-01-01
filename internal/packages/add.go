package packages

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"musicalang/internal/project"
)

// Added tells what came into the piece.
type Added struct {
	About  About
	Before *Locked // the one that it replaces, or nil
	Now    Locked
	Left   int   // files that were left out
	Size   int64 // after unpacking
	Use    []string
}

// Add gets a package and writes it into the muse.toml. what is an address, a project on GitHub,
// or a folder or zip file on this computer, counted from the piece. size is called with how much
// must be downloaded, or -1.
func (p *Piece) Add(ctx context.Context, what string, size func(int64)) (*Added, error) {
	from := ""
	if _, _, ok := onGitHub(what); ok || strings.Contains(what, "://") {
		var err error
		if from, err = p.resolve(ctx, what); err != nil {
			return nil, err
		}
	}
	var (
		c    *Contents
		done func()
		err  error
	)
	if from != "" {
		c, done, err = p.get(ctx, from, "", size)
	} else {
		c, done, err = p.here(what)
	}
	if done != nil {
		defer done()
	}
	if err != nil {
		return nil, err
	}
	if _, err := p.Wanted(); err != nil {
		return nil, mistake{err} // in muse.toml, which could not be changed afterwards
	}
	out := &Added{About: c.About, Left: len(c.Left), Size: c.Size(), Use: c.Use()}
	if l := p.Find(c.About.Name); l != nil {
		before := *l
		out.Before = &before
	}
	if err := p.Install(c, from, ""); err != nil {
		return nil, err
	}
	x := project.Package{Version: c.About.Version, From: from}
	if info, err := os.Stat(p.beside(what)); from == "" && err == nil && info.IsDir() && !filepath.IsAbs(what) && filepath.VolumeName(what) == "" {
		x.Folder = filepath.ToSlash(filepath.Clean(what))
	}
	if err := p.Record(c.About.Name, &x); err != nil {
		return nil, mistake{err}
	}
	out.Now = *p.Find(c.About.Name)
	return out, nil
}

// mistake is one in the settings of the piece, not in the package.
type mistake struct{ error }

func (m mistake) Unwrap() error { return m.error }

// InSettings reports whether the settings of the piece are wrong, and not a package.
func InSettings(err error) bool { _, ok := errors.AsType[mistake](err); return ok }

// beside is the full name of a file that is counted from the piece.
func (p *Piece) beside(name string) string {
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return name
	}
	return filepath.Join(p.root.Name(), name)
}

// here looks at a folder or a zip file on this computer.
func (p *Piece) here(name string) (*Contents, func(), error) {
	full := p.beside(name)
	info, err := os.Stat(full)
	if err != nil {
		return nil, nil, errors.New("there is no such file or folder. An address begins with https:// or github.com/")
	}
	if info.IsDir() {
		root, err := os.OpenRoot(full)
		if err != nil {
			return nil, nil, err
		}
		c, err := ReadFolder(root)
		return c, func() { _ = root.Close() }, err
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, nil, err
	}
	c, err := ReadZip(f, info.Size())
	return c, func() { _ = f.Close() }, err
}

// Fetch gets every package that the piece asks for. size is called before each download, got
// with what a new package says about itself, and ready when a package is there.
func (p *Piece) Fetch(ctx context.Context, size func(name string, bytes int64), got func(About), ready func(name, version string)) error {
	wanted, failed := p.Wanted()
	if failed != nil {
		return failed
	}
	list := append([]Locked{}, p.Packages...)
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		if p.Find(name) == nil {
			list = append(list, Locked{Name: name, Version: wanted[name].Version})
		}
	}
	for _, l := range list {
		var err error
		told := func(bytes int64) { size(l.Name, bytes) }
		if x, ok := wanted[l.Name]; ok && (x.Folder != "" || !l.Fits(x) || p.Find(l.Name) == nil) {
			l.Version = x.Version
			err = p.getNew(ctx, l.Name, x, told, got)
		} else {
			err = p.getAgain(ctx, l, told)
		}
		if err == nil {
			ready(l.Name, l.Version)
		} else {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", l.Name, err))
		}
	}
	return failed
}

// getNew gets a package that is not in muse.lock yet, or in another version. What is in a folder
// on this computer may have changed since.
func (p *Piece) getNew(ctx context.Context, name string, x project.Package, size func(int64), got func(About)) error {
	var (
		c    *Contents
		done func()
		err  error
	)
	switch {
	case x.From != "":
		c, done, err = p.get(ctx, x.From, "", size)
	case x.Folder != "":
		c, done, err = p.OpenLocal(x.Folder)
	default:
		return errors.New("muse.toml does not say where it is. Ask for it, then run: musica package add, and its address or folder")
	}
	if err != nil {
		return err
	}
	defer done()
	if a := c.About; a.Name != name || a.Version != x.Version {
		return fmt.Errorf("there is %s %s, but muse.toml asks for version %s", a.Name, a.Version, x.Version)
	}
	if l := p.Find(name); l != nil && l.Same(c) && l.Fits(x) {
		if state, err := p.State(*l); err != nil || state == Ready {
			c.taken = err == nil
			return err
		}
	}
	if err := p.Install(c, x.From, ""); err != nil {
		return err
	}
	got(c.About)
	return nil
}

// getAgain brings back exactly the package of muse.lock.
func (p *Piece) getAgain(ctx context.Context, l Locked, size func(int64)) error {
	state, err := p.State(l)
	switch {
	case err != nil || state == Ready:
		return err
	case state == Changed:
		return ErrChanged
	case l.From == "":
		return errors.New("it came from a folder on another computer. Ask for it, then run: musica package add, and its folder")
	}
	c, done, err := p.get(ctx, l.From, l.Sum, size)
	if err != nil {
		return err
	}
	defer done()
	if c.About.Name != l.Name {
		return errors.New("its address now has another package")
	}
	return p.Install(c, l.From, l.Sum)
}
