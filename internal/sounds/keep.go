package sounds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"musicalang/internal/home"
)

// record is the file that remembers which whole instruments the person wanted, so that an
// update can bring them again when a new version of Musica has other recordings.
const record = "instruments.json"

// Kept says which whole instruments the person wanted, and which of them in the large version.
type Kept map[string]Wish

// Wish is how much of an instrument the person wanted.
type Wish struct {
	Large bool `json:"large,omitempty"`
}

// Kept reads the record. Instruments that are complete belong to it too, because older
// versions of Musica did not write one.
func (c *Catalog) Kept(folder string) Kept {
	k := Kept{}
	if text, err := os.ReadFile(filepath.Join(folder, record)); err == nil {
		_ = json.Unmarshal(text, &k) // without a record, only what is complete counts
	}
	for name := range k {
		if _, ok := c.Instruments[name]; !ok {
			delete(k, name)
		}
	}
	for name, i := range c.Instruments {
		if _, ok := k[name]; !ok && len(i.missing(folder, i.Files)) == 0 {
			k[name] = Wish{}
		}
	}
	return k
}

func (k Kept) write(folder string) error {
	text, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	if err := home.Make(folder); err != nil {
		return err
	}
	part, err := os.CreateTemp(folder, "part-*")
	if err != nil {
		return err
	}
	_, err = part.Write(append(text, '\n'))
	if err = errors.Join(err, part.Close()); err == nil {
		err = os.Rename(part.Name(), filepath.Join(folder, record))
	}
	if err != nil {
		_ = os.Remove(part.Name())
	}
	return err
}

// Want remembers that the person wants whole instruments.
func (c *Catalog) Want(folder string, names []string, large bool) error {
	k := c.Kept(folder)
	for _, name := range names {
		k[name] = Wish{Large: k[name].Large || large && c.Instruments[name].Large != nil}
	}
	return k.write(folder)
}

// All lists the files of a whole instrument. The large version comes with the usual one,
// which plays until the other is complete.
func (i Instrument) All(large bool) []File {
	files := slices.Clone(i.Files)
	if large && i.Large != nil {
		files = append(files, i.Large.Files...)
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(files, func(f File) bool {
		again := seen[f.Path]
		seen[f.Path] = true
		return again
	})
}

// Lacks lists what a whole instrument still needs.
func (c *Catalog) Lacks(folder, name string, large bool) []File {
	i := c.Instruments[name]
	return i.missing(folder, i.All(large))
}

// largest gives the instruments their large version if it is on this computer.
func (c *Catalog) largest(folder string) *Catalog {
	out := &Catalog{Sources: c.Sources, Instruments: maps.Clone(c.Instruments)}
	for name, i := range c.Instruments {
		if i.Large != nil && i.Large.ready(folder) {
			out.Instruments[name] = *i.Large
		}
	}
	return out
}

// places are the full names of all files of the catalog.
func (c *Catalog) places(folder string) map[string]File {
	out := map[string]File{}
	for _, i := range c.Instruments {
		for _, f := range i.All(true) {
			if f.Text == "" {
				out[i.place(folder, f.Path)] = f
			}
		}
	}
	return out
}

// Check reads every recording that is on this computer, and lists those that are damaged.
// done is called with the size of each file that was read.
func (c *Catalog) Check(ctx context.Context, folder string, done func(int64)) (damaged []string, err error) {
	var (
		wait  sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	places := make(chan struct{}, min(runtime.GOMAXPROCS(0), 8))
	for place, f := range c.places(folder) {
		if ctx.Err() != nil {
			break
		}
		places <- struct{}{}
		wait.Go(func() {
			defer func() { <-places }()
			good, err := Intact(place, f)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil && first == nil:
				first = err
			case err == nil && !good:
				damaged = append(damaged, place)
				done(f.Size)
			case err == nil:
				done(f.Size)
			}
		})
	}
	wait.Wait()
	slices.Sort(damaged)
	return damaged, errors.Join(first, ctx.Err())
}

// Intact reports whether a file on this computer is the one that was tested. It reads all of it.
func Intact(place string, f File) (bool, error) {
	in, err := os.Open(place)
	if err != nil {
		return false, err
	}
	defer func() { _ = in.Close() }()
	sum := sha256.New()
	size, err := io.Copy(sum, io.LimitReader(in, f.Size+1))
	return size == f.Size && hex.EncodeToString(sum.Sum(nil)) == f.SHA256, err
}

// Present is the size of all recordings of the catalog that are on this computer.
func (c *Catalog) Present(folder string) (total int64) {
	for place := range c.places(folder) {
		if info, err := os.Stat(place); err == nil {
			total += info.Size()
		}
	}
	return total
}

// Step is one part of a long download.
type Step struct {
	Name  string
	Files []File
}

// Update finds out what an update must download: all of the instruments that the person
// wanted, and new copies of the damaged files, which it deletes.
func (c *Catalog) Update(folder string, damaged []string) (steps []Step, err error) {
	bad := map[string]bool{}
	for _, place := range damaged {
		bad[place] = true
	}
	kept := c.Kept(folder)
	for _, place := range damaged {
		if err := os.Remove(place); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	for _, name := range c.Names() {
		i := c.Instruments[name]
		wish, whole := kept[name]
		step := Step{Name: name}
		for _, f := range i.missing(folder, i.All(true)) {
			place := i.place(folder, f.Path)
			usual := slices.ContainsFunc(i.Files, func(g File) bool { return g.Path == f.Path })
			if !seen[place] && (bad[place] || whole && (usual || wish.Large)) {
				seen[place] = true
				step.Files = append(step.Files, f)
			}
		}
		if len(step.Files) > 0 {
			steps = append(steps, step)
		}
	}
	return steps, kept.write(folder)
}

// Old is a file in the folder of the sounds that this version of Musica does not use.
type Old struct {
	Place string
	Size  int64
}

// Unused finds files that no instrument uses: recordings of older versions, and parts of
// downloads that were stopped. It only looks in the folders of the sources: the person can
// keep other things beside them.
func (c *Catalog) Unused(folder string) (old []Old, err error) {
	known := c.places(folder)
	err = filepath.WalkDir(folder, func(place string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case d.IsDir() && filepath.Dir(place) == filepath.Clean(folder):
			if _, ours := c.Sources[d.Name()]; !ours {
				return filepath.SkipDir
			}
			return nil
		case !d.Type().IsRegular() || filepath.Dir(place) == filepath.Clean(folder):
			return nil
		}
		if _, ok := known[place]; ok {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), "part-") && time.Since(info.ModTime()) < time.Hour {
			return nil // another Musica may be downloading it now
		}
		old = append(old, Old{place, info.Size()})
		return nil
	})
	return old, err
}

// Together lists the other instruments that go when these go: the two voices that borrow their
// recordings, and those that they borrow from.
func (c *Catalog) Together(names []string) (also []string) {
	first := func(i Instrument) string { return i.Source + "/" + i.SFZ }
	for _, name := range c.Names() {
		if !slices.Contains(names, name) && slices.ContainsFunc(names, func(n string) bool { return first(c.Instruments[n]) == first(c.Instruments[name]) }) {
			also = append(also, name)
		}
	}
	return also
}

// Remove deletes the recordings of instruments, but not those that another instrument on
// this computer needs. It returns how much space that gave, and who else lost their sound.
func (c *Catalog) Remove(folder string, names []string) (freed int64, _ []string, err error) {
	gone := map[string]bool{}
	for _, name := range names {
		gone[name] = true
	}
	kept, also := c.Kept(folder), c.Together(names)
	for _, name := range also {
		gone[name] = true
	}
	needed := map[string]bool{}
	for name, i := range c.Instruments {
		if gone[name] {
			continue
		}
		for _, f := range i.All(true) {
			needed[i.place(folder, f.Path)] = true
		}
	}
	for name := range gone {
		delete(kept, name)
		i := c.Instruments[name]
		for _, f := range i.All(true) {
			place := i.place(folder, f.Path)
			info, err := os.Stat(place)
			if f.Text != "" || needed[place] || err != nil {
				continue
			}
			if err := os.Remove(place); err != nil {
				return freed, also, err
			}
			freed += info.Size()
		}
	}
	c.tidy(folder)
	return freed, also, kept.write(folder)
}

// Clean deletes files that Unused found.
func (c *Catalog) Clean(folder string, old []Old) error {
	for _, o := range old {
		if err := os.Remove(o.Place); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	c.tidy(folder)
	return nil
}

// tidy deletes empty folders of the sources.
func (c *Catalog) tidy(folder string) {
	var dirs []string
	for source := range c.Sources {
		_ = filepath.WalkDir(filepath.Join(folder, source), func(place string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				dirs = append(dirs, place)
			}
			return nil
		})
	}
	for _, dir := range slices.Backward(dirs) {
		_ = os.Remove(dir) // this only works for an empty one
	}
}

// Find gives the names of instruments that people wrote, in any mix of large and small
// letters. "all" is every one.
func (c *Catalog) Find(names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		if strings.EqualFold(n, "all") {
			return c.Names(), nil
		}
		i := slices.IndexFunc(c.Names(), func(known string) bool { return strings.EqualFold(known, n) })
		if i < 0 {
			return nil, fmt.Errorf("there is no recorded sound for %s", path.Base(n))
		}
		out = append(out, c.Names()[i])
	}
	return out, nil
}
