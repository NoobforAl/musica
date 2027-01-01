package packages

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"musicalang/internal/diag"
	"musicalang/internal/project"
)

// The muse.toml of a piece says which packages it needs, for people. muse.lock says exactly
// which ones it got.

// Wanted are the packages in the muse.toml beside the piece. It is nil if there is no list.
func (p *Piece) Wanted() (map[string]project.Package, error) {
	set, err := project.Read(p.root.Name())
	if err != nil || set == nil {
		return nil, err
	}
	return set.Packages, nil
}

// Record writes a package into the muse.toml, or takes it away if x is nil. If the settings are
// in a folder above, they stay as they are, because a new file here would hide them.
func (p *Piece) Record(name string, x *project.Package) error {
	text, err := p.root.ReadFile(project.Name)
	if errors.Is(err, fs.ErrNotExist) {
		above, err := project.Find(p.root.Name())
		if err != nil || above.File != "" || x == nil {
			return err
		}
	} else if err != nil {
		return err
	}
	out, err := project.SetPackage(string(text), name, x)
	if err != nil || out == string(text) {
		return err
	}
	part := project.Name + "." + rand.Text()
	if err := p.root.WriteFile(part, []byte(out), 0o644); err != nil {
		return err
	}
	if err := p.root.Rename(part, project.Name); err != nil {
		_ = p.root.Remove(part)
		return err
	}
	return nil
}

// Fits reports whether what was installed is what the muse.toml asks for.
func (l Locked) Fits(x project.Package) bool {
	return l.Version == x.Version && (x.From == "" || x.From == l.From)
}

// Listed is a package of the piece for a person to look at: one that is here, or one that only
// muse.toml or muse.lock asks for.
type Listed struct {
	Locked
	State State
	Asks  string   // another version, which muse.toml asks for
	About *About   // nil if it is not here
	Use   []string // what stands after use
}

// List looks at every package of the piece. Large ones take a while.
func (p *Piece) List() (out []Listed, err error) {
	wanted, err := p.Wanted()
	if err != nil {
		return nil, err
	}
	for _, l := range p.Packages {
		x := Listed{Locked: l}
		if x.State, err = p.State(l); err != nil {
			return nil, fmt.Errorf("%s: %w", l.Name, err)
		}
		if c, err := p.installed(l); err == nil {
			x.About, x.Use = &c.About, c.Use()
		}
		if w, ok := wanted[l.Name]; ok && !l.Fits(w) {
			x.Asks = w.Version
		}
		out = append(out, x)
	}
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		if p.Find(name) == nil {
			w := wanted[name]
			out = append(out, Listed{Name: name, Version: w.Version, From: w.From, State: Missing})
		}
	}
	return out, nil
}

// Differences compares the muse.toml of a folder with its muse.lock. It downloads nothing.
func Differences(folder string) (list []diag.Diagnostic, err error) {
	set, err := project.Read(folder)
	if err != nil || set == nil || set.Packages == nil {
		return nil, err
	}
	p, err := Open(folder)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	say := func(name, message, help string) {
		m := set.Wrong(toml.Key{"packages", name}, message, help)
		m.Code, m.Severity = "E902", diag.Warning
		list = append(list, m.Diagnostic)
	}
	for _, name := range slices.Sorted(maps.Keys(set.Packages)) {
		l := p.Find(name)
		switch {
		case l == nil:
			say(name, "The package "+name+" is in muse.toml, but it is not here yet.", "Run: musica package fetch")
		case !l.Fits(set.Packages[name]):
			say(name, fmt.Sprintf("muse.toml asks for another version of %s than the one that is here, %s.", name, l.Version), "Run: musica package fetch")
		}
	}
	for _, l := range p.Packages {
		if _, ok := set.Packages[l.Name]; !ok {
			say("", l.Name+" is here, but it is not in muse.toml.", "Run: musica package remove "+l.Name+", or musica package add and its address")
		}
	}
	return list, nil
}

// OpenLocal looks at the folder of a package that the muse.toml names.
func (p *Piece) OpenLocal(folder string) (*Contents, func(), error) {
	root, err := p.walk(folder)
	if err != nil {
		return nil, nil, err
	}
	c, err := ReadFolder(root)
	if err != nil {
		_ = root.Close()
		return nil, nil, err
	}
	return c, func() { _ = root.Close() }, nil
}

// walk opens a folder that is counted from the piece, one step at a time. Someone else may
// have written the piece, and a link in it could lead to another computer. Even a look at
// such a link would sign in there, so a link is never followed.
func (p *Piece) walk(folder string) (*os.Root, error) {
	bad := fmt.Errorf("the folder %s cannot be read. It is counted from the folder of the piece", folder)
	at, err := filepath.Abs(p.root.Name())
	if err != nil {
		return nil, bad
	}
	steps := strings.Split(path.Clean(folder), "/")
	for len(steps) > 0 && steps[0] == ".." {
		at, steps = filepath.Dir(at), steps[1:]
	}
	root, err := os.OpenRoot(at)
	if err != nil {
		return nil, bad
	}
	for _, step := range steps {
		if step == "." {
			continue
		}
		info, err := root.Lstat(step)
		if err == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			_ = root.Close()
			return nil, fmt.Errorf("the folder %s goes through a link, %s. Musica does not follow links here. Write the real folder", folder, step)
		}
		var next *os.Root
		if err == nil {
			next, err = root.OpenRoot(step)
		}
		_ = root.Close()
		if err != nil {
			return nil, bad
		}
		root = next
	}
	return root, nil
}

// Same reports whether a package has exactly the contents that were installed.
func (l Locked) Same(c *Contents) bool {
	sum, err := c.copyTo(nil)
	return err == nil && sum == l.Sum
}

// Use is the shortest way to write use for the files of a package.
func (c *Contents) Use() (out []string) {
	_, own, _ := strings.Cut(c.About.Name, "/")
	for _, file := range c.Music() {
		if file == "example" {
			continue // for people who look into the package
		}
		if file == own {
			out = append([]string{c.About.Name}, out...)
		} else {
			out = append(out, c.About.Name+"/"+file)
		}
	}
	return out
}
