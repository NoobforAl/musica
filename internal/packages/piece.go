package packages

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// LockName is the file beside a piece that says which packages it uses.
const LockName = "muse.lock"

const lockTop = "# Musica writes this file. It says exactly which packages this piece uses.\n# Keep it with the piece. On another computer, run: musica package fetch\n"

// Locked is a package that a piece uses.
type Locked struct {
	Name    string `toml:"name"`
	Version string `toml:"version"`
	From    string `toml:"from,omitempty"` // address, or empty if it came from this computer
	Sum     string `toml:"sum"`            // SHA-256 of names and contents
}

// Piece is the folder of a piece, with its packages.
type Piece struct {
	Packages []Locked
	Arrived  func(have, total int64) // how far a download is; total is -1 if nobody knows it. It may be nil
	root     *os.Root
	client   *http.Client
	github   string // the address of GitHub; another one in tests
	store    store
}

var goodSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Open reads which packages the piece in a folder uses.
func Open(folder string) (*Piece, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	p := &Piece{root: root, github: gitHub, store: openStore(), client: &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("the address leads to one that is not safe")
		}
		return nil
	}}}
	if err := p.read(); err != nil {
		p.Close()
		return nil, fmt.Errorf("%s: %w", LockName, err)
	}
	return p, nil
}

// Close ends the use of the folder.
func (p *Piece) Close() { _ = p.root.Close() }

func (p *Piece) read() error {
	info, err := p.root.Stat(LockName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxAbout {
		return errors.New("this is not a file of Musica")
	}
	text, err := p.root.ReadFile(LockName)
	if err != nil {
		return err
	}
	var lock struct {
		Package []Locked `toml:"package"`
	}
	if _, err := toml.Decode(string(text), &lock); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, l := range lock.Package {
		switch {
		case checkName(l.Name) != nil:
			return checkName(l.Name)
		case seen[l.Name]:
			return fmt.Errorf("%s is there twice", l.Name)
		case !goodVersion.MatchString(l.Version) || !goodSum.MatchString(l.Sum):
			return fmt.Errorf("the version or the sum of %s is damaged", l.Name)
		}
		if l.From != "" {
			if err := checkAddress(l.From); err != nil {
				return err
			}
		}
		seen[l.Name] = true
	}
	p.Packages = lock.Package
	return nil
}

func (p *Piece) write() error {
	slices.SortFunc(p.Packages, func(a, b Locked) int { return cmp.Compare(a.Name, b.Name) })
	var out strings.Builder
	out.WriteString(lockTop)
	for _, l := range p.Packages {
		fmt.Fprintf(&out, "\n[[package]]\nname = %q\nversion = %q\n", l.Name, l.Version)
		if l.From != "" {
			fmt.Fprintf(&out, "from = %q\n", l.From) // an address has no signs that need care
		}
		fmt.Fprintf(&out, "sum = %q\n", l.Sum)
	}
	part := LockName + "." + rand.Text()
	if err := p.root.WriteFile(part, []byte(out.String()), 0o644); err != nil {
		return err
	}
	if err := p.root.Rename(part, LockName); err != nil {
		_ = p.root.Remove(part)
		return err
	}
	return nil
}

// Find returns a package that the piece uses, or nil.
func (p *Piece) Find(name string) *Locked {
	for i := range p.Packages {
		if p.Packages[i].Name == name {
			return &p.Packages[i]
		}
	}
	return nil
}

// State says whether a package is there as it should be.
type State int

// The states of a package.
const (
	Ready State = iota
	Missing
	Changed // someone changed, added or removed files
)

func place(name string) string { return filepath.Join(Folder, filepath.FromSlash(name)) }

// State looks at the files of a package.
func (p *Piece) State(l Locked) (State, error) {
	if _, err := p.root.Lstat(place(l.Name)); errors.Is(err, fs.ErrNotExist) {
		return Missing, nil
	}
	root, err := p.root.OpenRoot(place(l.Name))
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	c, err := ReadFolder(root)
	if err != nil {
		return Changed, nil //nolint:nilerr // what was installed could be read
	}
	for _, name := range c.Left {
		// Windows makes these when someone looks into a folder.
		if low := strings.ToLower(path.Base(name)); low != "thumbs.db" && low != "desktop.ini" {
			return Changed, nil
		}
	}
	sum, err := c.copyTo(nil)
	if err == nil && sum != l.Sum {
		return Changed, nil
	}
	return Ready, err
}

// About reads what an installed package says about itself.
func (p *Piece) About(l Locked) (About, error) {
	c, err := p.installed(l)
	if err != nil {
		return About{}, err
	}
	return c.About, nil
}

// installed looks at a package that is here. Its files can no longer be opened.
func (p *Piece) installed(l Locked) (*Contents, error) {
	root, err := p.root.OpenRoot(place(l.Name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return ReadFolder(root)
}

func checkAddress(address string) error {
	u, err := url.Parse(address)
	switch {
	case err != nil || u.Host == "" || strings.ContainsFunc(address, unprintable) || strings.ContainsAny(address, "\"\\ ") || len(address) > 1000:
		return fmt.Errorf("this address cannot be used: %.100q", address)
	case u.Scheme != "https":
		return errors.New("the address of a package must begin with https://")
	case u.User != nil:
		return errors.New("the address has a password in it. Everyone who gets the piece could read it")
	}
	return nil
}

// get gives the package from an address. The caller calls done when it is not needed anymore.
// want is the expected sum, or empty for a new package. One that was downloaded before is taken
// if it has this sum, or if its address always has the same version. At other addresses there
// can be something newer, so there it only helps without internet. size is called before a
// download, with its size or -1.
func (p *Piece) get(ctx context.Context, address, want string, size func(int64)) (*Contents, func(), error) {
	if err := checkAddress(address); err != nil {
		return nil, nil, err
	}
	kept, sum, shut := p.store.open(address)
	if kept != nil && (sum == want || want == "" && p.fixed(address)) {
		return kept, shut, nil
	}
	c, done, err := p.download(ctx, address, size)
	if kept != nil {
		if errors.Is(err, errNoAnswer) && want == "" && ctx.Err() == nil {
			return kept, shut, nil
		}
		shut()
	}
	return c, done, err
}

var errNoAnswer = errors.New("the download failed")

// download gets a zip file. It stays on this computer if the package is then installed.
func (p *Piece) download(ctx context.Context, address string, size func(int64)) (c *Contents, done func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errNoAnswer, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode != http.StatusOK:
		return nil, nil, fmt.Errorf("the download failed: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	case strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html"):
		return nil, nil, errors.New("this address shows a web page. Copy the address of the zip file itself")
	case resp.ContentLength > maxZip:
		return nil, nil, errTooBig
	}
	size(resp.ContentLength)
	part, err := p.store.part()
	if err != nil {
		return nil, nil, err
	}
	done = func() {
		_ = part.Close()
		if c != nil && c.taken {
			p.store.keep(part.Name(), address, c.About)
		}
		_ = os.Remove(part.Name()) // if it is still there
	}
	from := io.Reader(resp.Body)
	if p.Arrived != nil {
		from = &counted{resp.Body, 0, resp.ContentLength, p.Arrived}
	}
	n, err := io.Copy(part, io.LimitReader(from, maxZip+1))
	if err == nil && n > maxZip {
		err = errTooBig
	}
	if err != nil {
		done()
		return nil, nil, fmt.Errorf("the download failed: %w", err)
	}
	if c, err = ReadZip(part, n); err != nil {
		done()
		return nil, nil, err
	}
	return c, done, nil
}

// counted tells how much of a download is there.
type counted struct {
	io.Reader
	have, total int64
	told        func(have, total int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.have += int64(n)
	c.told(c.have, c.total)
	return n, err
}

// ErrChanged protects what a person changed in a package.
var ErrChanged = errors.New("its files were changed on this computer")

// Install copies a package into the folder of the piece, in place of an older one. from is the
// address it came from, or empty. want is the expected sum, or empty for a new package.
func (p *Piece) Install(c *Contents, from, want string) error {
	name := c.About.Name
	old := p.Find(name)
	if old == nil {
		if _, err := p.root.Lstat(place(name)); err == nil {
			return fmt.Errorf("the folder %s/%s is already there, and Musica did not make it. Move it away first", Folder, name)
		}
	} else if err := p.untouched(*old); err != nil {
		return err
	}
	// Everything is written beside its place first, so a stop in the middle breaks nothing.
	if err := p.root.MkdirAll(filepath.Dir(place(name)), 0o755); err != nil {
		return err
	}
	fresh := filepath.Join(Folder, ".new-"+rand.Text())
	defer func() { _ = p.root.RemoveAll(fresh) }()
	if err := p.root.Mkdir(fresh, 0o755); err != nil {
		return err
	}
	root, err := p.root.OpenRoot(fresh)
	if err != nil {
		return err
	}
	sum, err := c.copyTo(root)
	if err = errors.Join(err, root.Close()); err != nil {
		return err
	}
	if want != "" && sum != want {
		return errors.New("it is not the package that this piece was made with, so it was thrown away. Someone changed it at its address")
	}
	aside := filepath.Join(Folder, ".old-"+rand.Text())
	if err := p.root.Rename(place(name), aside); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := p.root.Rename(fresh, place(name)); err != nil {
		_ = p.root.Rename(aside, place(name))
		return err
	}
	_ = p.root.RemoveAll(aside)
	c.taken = true
	l := Locked{Name: name, Version: c.About.Version, From: from, Sum: sum}
	if old == nil {
		p.Packages = append(p.Packages, l)
	} else {
		*old = l
	}
	return p.write()
}

func (p *Piece) untouched(l Locked) error {
	state, err := p.State(l)
	if err == nil && state == Changed {
		err = fmt.Errorf("%w. To keep them, move the folder %s/%s to another place. Otherwise delete it. Then try again", ErrChanged, Folder, l.Name)
	}
	return err
}

// Remove takes a package away.
func (p *Piece) Remove(name string) error {
	l := p.Find(name)
	if l == nil {
		return fmt.Errorf("this piece has no package %s", name)
	}
	if err := p.untouched(*l); err != nil {
		return err
	}
	if err := p.root.RemoveAll(place(name)); err != nil {
		return err
	}
	_ = p.root.Remove(filepath.Dir(place(name))) // only if it is empty
	p.Packages = slices.DeleteFunc(p.Packages, func(l Locked) bool { return l.Name == name })
	return p.write()
}

// Inside reports whether a file belongs to an installed package, so an editor must not change it.
func Inside(name string) bool {
	parts := strings.Split(filepath.ToSlash(name), "/")
	for i := 0; i+3 < len(parts); i++ {
		if parts[i] == Folder {
			if _, err := os.Stat(strings.Join(parts[:i+3], "/") + "/" + AboutName); err == nil {
				return true
			}
		}
	}
	return false
}
