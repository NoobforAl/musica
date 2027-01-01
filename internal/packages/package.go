// Package packages shares instruments, sounds and patterns between people. A package is a
// folder, or a zip file of one, with a package.toml. Musica copies it into the folder of the
// piece, as packages/owner/name. So use "packages/anna/oud/oud" is an ordinary file: it needs
// no internet, and it goes along when someone copies the folder.
//
// Packages come from strangers. They hold only music, sounds and texts, never programs, and
// nothing in them can be written outside their folder.
package packages

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Limits for one package.
const (
	maxZip       = 2 << 30  // bytes to download
	maxSize      = 4 << 30  // bytes after unpacking
	maxFiles     = 20_000   // also counts what is left out
	maxDirectory = 16 << 20 // bytes of the list of files in a zip file
	maxAbout     = 64 << 10 // bytes of package.toml, and of muse.lock
	maxPath      = 200      // bytes in the name of a file
)

// AboutName is the file that says what a package is.
const AboutName = "package.toml"

// Folder is where a piece keeps its packages.
const Folder = "packages"

var recordings = []string{".wav", ".flac", ".ogg", ".aif", ".aiff", ".mp3", ".sf2", ".sf3"}

// allowed are the kinds of files in a package. Everything else is left out.
var allowed = append([]string{".muse", ".sfz", ".toml", ".txt", ".md"}, recordings...)

var (
	goodName    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/[a-z0-9]+(-[a-z0-9]+)*$`)
	goodVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
	// Windows gives these names to devices, whatever follows the first dot.
	device = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³]) *(\.|$)`)
)

// About is what package.toml says.
type About struct {
	Name       string      `toml:"name"` // owner/name
	Version    string      `toml:"version"`
	About      string      `toml:"about"`
	Authors    []string    `toml:"authors"`
	License    string      `toml:"license"` // of the texts and the music
	Page       string      `toml:"page"`
	Recordings []Recording `toml:"recordings"`
}

// Recording says who made the recordings in a folder of the package.
type Recording struct {
	In      string `toml:"in"` // a folder or a file; "." is the whole package
	Author  string `toml:"author"`
	License string `toml:"license"`
	Page    string `toml:"page"`
}

// Contents is a package that was looked at, but not copied yet.
type Contents struct {
	About About
	Left  []string // files that are not for a package
	files []file
	// taken says that a piece uses it, so it is worth keeping.
	taken bool
}

type file struct {
	name string // with slashes, from the folder of the package
	size int64
	open func() (io.ReadCloser, error)
}

// Size is how many bytes the package has after unpacking.
func (c *Contents) Size() (total int64) {
	for _, f := range c.files {
		total += f.size
	}
	return total
}

// Music lists the .muse files that a piece can use, without the ones in inner folders.
func (c *Contents) Music() (out []string) {
	for _, f := range c.files {
		if name, ok := strings.CutSuffix(f.name, ".muse"); ok && !strings.Contains(name, "/") {
			out = append(out, name)
		}
	}
	return out
}

// ReadFolder looks at a package in a folder.
func ReadFolder(root *os.Root) (*Contents, error) {
	files, err := inFolder(root)
	if err != nil {
		return nil, err
	}
	return contents(files)
}

func inFolder(root *os.Root) ([]file, error) {
	var files []file
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && name != "." && (hidden(name) || name == Folder):
			return fs.SkipDir
		case d.IsDir() || hidden(name):
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%q is a link or a device. A package has only ordinary files", name)
		case len(files) == maxFiles:
			return fmt.Errorf("it has more than %d files", maxFiles)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, file{name, info.Size(), func() (io.ReadCloser, error) { return root.Open(filepath.FromSlash(name)) }})
		return nil
	})
	return files, err
}

// ReadZip looks at a package in a zip file.
func ReadZip(from io.ReaderAt, size int64) (*Contents, error) {
	limited := &budget{from: from, left: maxDirectory}
	z, err := zip.NewReader(limited, size)
	switch {
	case errors.Is(err, errDirectory):
		return nil, errDirectory
	case err != nil:
		return nil, errors.New("it is not a zip file, or it is damaged")
	case len(z.File) > maxFiles:
		return nil, fmt.Errorf("it has more than %d files", maxFiles)
	}
	limited.opened = true
	var files []file
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if err := safe(name); err != nil {
			return nil, err
		}
		switch {
		case strings.HasSuffix(f.Name, "/") && f.Mode().IsDir() || hidden(name):
			continue
		case !f.Mode().IsRegular():
			return nil, fmt.Errorf("%q is a link or a device. A package has only ordinary files", name)
		case f.UncompressedSize64 > maxSize:
			return nil, errTooBig
		}
		files = append(files, file{name, int64(f.UncompressedSize64), f.Open}) //nolint:gosec // checked above
	}
	return contents(inner(files))
}

var (
	errTooBig    = fmt.Errorf("it is too big. A package has at most %d GB after unpacking", maxSize>>30)
	errDirectory = errors.New("its list of files is too long")
)

// budget limits what is read to find the list of files: a small part of the zip file.
type budget struct {
	from   io.ReaderAt
	left   int
	opened bool
}

func (b *budget) ReadAt(p []byte, at int64) (int, error) {
	if !b.opened {
		if b.left -= len(p); b.left < 0 {
			return 0, errDirectory
		}
	}
	return b.from.ReadAt(p, at)
}

// inner takes away one folder around everything, as in the zip files that GitHub makes.
func inner(files []file) []file {
	if len(files) == 0 {
		return files
	}
	around, _, _ := strings.Cut(files[0].name, "/")
	for _, f := range files {
		if !strings.HasPrefix(f.name, around+"/") {
			return files
		}
	}
	var out []file
	for _, f := range files {
		f.name = strings.TrimPrefix(f.name, around+"/")
		if !strings.HasPrefix(f.name, Folder+"/") {
			out = append(out, f)
		}
	}
	return out
}

func hidden(name string) bool {
	return strings.HasPrefix(name, ".") && name != "." || strings.Contains(name, "/.")
}

// safe refuses names that lead out of the folder, or that mean something else on some system.
func safe(name string) error {
	bad := fmt.Errorf("the file name %q cannot be used in a package", name)
	if name == "" || len(name) > maxPath || !utf8.ValidString(name) || strings.ContainsAny(name, `\:*?"<>|`) || strings.ContainsFunc(name, unprintable) {
		return bad
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part || device.MatchString(part) {
			return bad // also . and ..
		}
	}
	return nil
}

func unprintable(r rune) bool { return !unicode.IsPrint(r) }

// contents checks the files of a package and reads its package.toml.
func contents(files []file) (*Contents, error) {
	c := &Contents{}
	seen := map[string]bool{}
	var total int64
	for _, f := range files {
		if ext := strings.ToLower(path.Ext(f.name)); !slices.Contains(allowed, ext) && (ext != "" || !strings.HasPrefix(path.Base(f.name), "LICENSE")) {
			c.Left = append(c.Left, f.name)
			continue
		}
		if err := safe(f.name); err != nil {
			return nil, err
		}
		// Windows and macOS keep only one of these.
		if low := strings.ToLower(f.name); seen[low] {
			return nil, fmt.Errorf("two files have the name %q", f.name)
		} else {
			seen[low] = true
		}
		if total += f.size; f.size > maxSize || total > maxSize {
			return nil, errTooBig
		}
		c.files = append(c.files, f)
	}
	slices.SortFunc(c.files, func(a, b file) int { return strings.Compare(a.name, b.name) })
	for _, f := range c.files {
		if f.name == AboutName {
			return c, c.about(f)
		}
	}
	return nil, errors.New("it has no file package.toml, so it is not a package")
}

func (c *Contents) about(f file) error {
	if f.size > maxAbout {
		return errors.New("its package.toml is too long")
	}
	in, err := f.open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	text, err := io.ReadAll(io.LimitReader(in, maxAbout))
	if err != nil {
		return err
	}
	data, err := toml.Decode(string(text), &c.About)
	if err != nil {
		if wrong, ok := errors.AsType[toml.ParseError](err); ok {
			return fmt.Errorf("package.toml, line %d: %s", wrong.Position.Line, wrong.Message)
		}
		return fmt.Errorf("package.toml: %w", err)
	}
	if left := data.Undecoded(); len(left) > 0 {
		return fmt.Errorf("package.toml: Musica does not know %q", left[0].String())
	}
	if err := c.About.check(); err != nil {
		return fmt.Errorf("package.toml: %w", err)
	}
	for _, f := range c.files {
		if slices.Contains(recordings, strings.ToLower(path.Ext(f.name))) && !slices.ContainsFunc(c.About.Recordings, func(r Recording) bool { return r.has(f.name) }) {
			return fmt.Errorf("package.toml does not say who recorded %s, and under which licence. Add a part [[recordings]] with in, author and license", f.name)
		}
	}
	return nil
}

func (r Recording) has(name string) bool {
	in := path.Clean(r.In)
	return in == "." || name == in || strings.HasPrefix(name, in+"/")
}

func (a *About) check() error {
	texts := append([]string{a.About, a.License, a.Page}, a.Authors...)
	for _, r := range a.Recordings {
		texts = append(texts, r.In, r.Author, r.License, r.Page)
	}
	for _, t := range texts { // they are shown in a terminal
		if len(t) > 500 || strings.ContainsFunc(t, unprintable) {
			return fmt.Errorf("this text is too long or has signs that cannot be shown: %.60q", t)
		}
	}
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	switch {
	case checkName(a.Name) != nil:
		return checkName(a.Name)
	case !goodVersion.MatchString(a.Version):
		return fmt.Errorf("the version %.40q must be three numbers, such as version = \"1.0.0\"", a.Version)
	case blank(a.License):
		return errors.New("a licence is missing. For example: license = \"CC0-1.0\"")
	case len(a.Authors) == 0 || slices.ContainsFunc(a.Authors, blank):
		return errors.New("say who made it. For example: authors = [\"Anna\"]")
	}
	for _, r := range a.Recordings {
		if blank(r.In) || blank(r.Author) || blank(r.License) {
			return errors.New("each [[recordings]] needs in, author and license")
		}
	}
	return nil
}

func checkName(name string) error {
	owner, own, _ := strings.Cut(name, "/")
	switch {
	case !goodName.MatchString(name) || len(name) > 80 || device.MatchString(owner) || device.MatchString(own):
		return fmt.Errorf("the name %.90q must be your name and the name of the package, in small letters: name = \"anna/oud\"", name)
	case owner == "musica" || owner == "muse":
		return errors.New("names that begin with musica/ or muse/ are kept for Musica itself")
	}
	return nil
}

// Plain takes away signs that could control a terminal. Messages can hold words of strangers.
func Plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unprintable(r) {
			return '?'
		}
		return r
	}, s)
}

// copyTo writes the files into a folder and returns the sum of the whole package. Without a
// folder it only makes the sum. The sum counts names and contents, not how they were packed.
func (c *Contents) copyTo(root *os.Root) (string, error) {
	sums, errs := make([][]byte, len(c.files)), make([]error, len(c.files))
	var wait sync.WaitGroup
	var failed atomic.Bool
	places := make(chan struct{}, min(8, runtime.GOMAXPROCS(0))) // files at the same time
	for i, f := range c.files {
		places <- struct{}{}
		wait.Go(func() {
			defer func() { <-places }()
			if !failed.Load() {
				sums[i], errs[i] = f.copyTo(root)
				failed.CompareAndSwap(false, errs[i] != nil)
			}
		})
	}
	wait.Wait()
	all := sha256.New()
	for i, f := range c.files {
		if errs[i] != nil {
			return "", fmt.Errorf("%s: %w", f.name, errs[i])
		}
		fmt.Fprintf(all, "%x  %s\n", sums[i], f.name)
	}
	return hex.EncodeToString(all.Sum(nil)), nil
}

func (f file) copyTo(root *os.Root) (sum []byte, err error) {
	in, err := f.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Close() }()
	h := sha256.New()
	to := io.Writer(h)
	if root != nil {
		name := filepath.FromSlash(f.name)
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return nil, err
		}
		out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, err
		}
		defer func() { err = errors.Join(err, out.Close()) }()
		to = io.MultiWriter(h, out)
	}
	// A zip file can lie about sizes, so never write more than it promised.
	size, err := io.Copy(to, io.LimitReader(in, f.size+1))
	if err == nil && size != f.size {
		err = errors.New("the file is damaged")
	}
	return h.Sum(nil), err
}
