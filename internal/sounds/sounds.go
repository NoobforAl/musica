package sounds

import (
	"compress/flate"
	"context"
	"crypto/sha256"
	_ "embed" // for the catalog
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed catalog.json
var catalogJSON []byte

// Catalog lists the recorded instruments that Musica knows. Every file has a fixed version
// and a SHA-256 sum, so what is downloaded is what was tested.
type Catalog struct {
	Sources     map[string]Source     `json:"sources"`
	Instruments map[string]Instrument `json:"instruments"`
}

// Source is a sound library.
type Source struct {
	Name    string `json:"name"`
	Author  string `json:"author"`
	Licence string `json:"licence"`
	Page    string `json:"page"`
	Files   string `json:"files"`             // address of the folder with the files
	Changes string `json:"changes,omitempty"` // what Musica does differently
}

// Instrument is one recorded instrument.
type Instrument struct {
	Source string            `json:"source"`
	SFZ    string            `json:"sfz"`              // the file that describes the held sound
	Gain   float64           `json:"gain"`             // makes instruments from different libraries equally loud
	Styles map[string]string `json:"styles,omitempty"` // files for other ways to play, or for other vowels
	Files  []File            `json:"files"`
	Large  *Instrument       `json:"large,omitempty"` // the same with many more recordings, for people who want it
}

// File is one file of a source.
type File struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Text   string `json:"text,omitempty"` // the content, for small files that Musica brings itself

	// For a file inside a zip file: only this part of it is downloaded.
	Zip    string `json:"zip,omitempty"`
	At     int64  `json:"at,omitempty"`
	Packed int64  `json:"packed,omitempty"`
}

// Size is how many bytes must be downloaded for files.
func Size(files []File) (total int64) {
	for _, f := range files {
		total += f.download()
	}
	return total
}

func (f File) download() int64 {
	if f.Zip != "" {
		return f.Packed
	}
	return f.Size
}

// Load returns the catalog that is part of Musica.
func Load() *Catalog {
	c := &Catalog{}
	if err := json.Unmarshal(catalogJSON, c); err != nil {
		panic(err) // a test reads it, so this cannot happen in a release
	}
	// There are recordings of four kinds of voices. The two between them borrow the nearest.
	for name, near := range map[string]string{"MezzoSoprano": "Alto", "Baritone": "Bass"} {
		c.Instruments[name] = c.Instruments[near]
	}
	return c
}

// Names lists the instruments in alphabetical order.
func (c *Catalog) Names() []string {
	var out []string
	for name := range c.Instruments {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Folder is where sounds are kept. MUSICA_SOUNDS changes it.
func Folder() (string, error) {
	if f := os.Getenv("MUSICA_SOUNDS"); f != "" {
		return filepath.Abs(f)
	}
	base, err := os.UserCacheDir()
	folder := filepath.Join(base, "musica", "sounds")
	// Musica was called Muse. Sounds that were downloaded then do not need a second download.
	if old := filepath.Join(base, "muse", "sounds"); !isFolder(folder) && isFolder(old) {
		folder = old
	}
	return folder, err
}

func isFolder(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func (i Instrument) place(folder, path string) string {
	return filepath.Join(folder, i.Source, filepath.FromSlash(path))
}

// Missing lists the recordings of an instrument that must still be downloaded.
func (c *Catalog) Missing(folder, name string) []File {
	i := c.Instruments[name]
	return i.missing(folder, i.Files)
}

func (i Instrument) missing(folder string, files []File) (out []File) {
	for _, f := range files {
		if f.Text != "" { // Musica brings these itself, and gives them to the engine
			continue
		}
		if info, err := os.Stat(i.place(folder, f.Path)); err != nil || info.Size() != f.Size {
			out = append(out, f)
		}
	}
	return out
}

// Get downloads files of an instrument. After an interruption, the next call goes
// on where this one stopped. done is called with the size of each finished file.
func (c *Catalog) Get(ctx context.Context, folder, name string, files []File, done func(int64)) error {
	i, ok := c.Instruments[name]
	if !ok {
		return fmt.Errorf("there is no recorded sound for %s", name)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wait  sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	places := make(chan struct{}, 6) // files at the same time
	for _, f := range i.missing(folder, files) {
		places <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wait.Go(func() {
			defer func() { <-places }()
			err := again(ctx, func() error { return fetch(ctx, c.Sources[i.Source].Files, f, i.place(folder, f.Path)) })
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				done(f.download())
			} else if first == nil {
				first = err
				cancel()
			}
		})
	}
	wait.Wait()
	if first == nil {
		first = ctx.Err()
	}
	return first
}

// errBusy is a failure that can go away by itself: a lost connection, or a server with too much to do.
var errBusy = errors.New("the download failed")

// errWrong is for a file that came, but is another one.
var errWrong = errors.New("is not the file that was expected, so it was thrown away")

// pause is how long the first rest is before a file is tried again.
var pause = time.Second

// quiet is how long a server may send nothing.
var quiet = 30 * time.Second

// listener starts the time again whenever something arrives.
type listener struct {
	io.Reader
	silent *time.Timer
}

func (l listener) Read(p []byte) (int, error) {
	n, err := l.Reader.Read(p)
	if n > 0 {
		l.silent.Reset(quiet)
	}
	return n, err
}

// again tries a download up to four times, because a long one must not end with one lost
// connection.
func again(ctx context.Context, try func() error) error {
	wait := pause
	for n := 1; ; n++ {
		err := try()
		if err == nil || !errors.Is(err, errBusy) || n == 4 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
			wait *= 3
		}
	}
}

// ask sends the request for a file, or for what follows its first bytes.
func ask(ctx context.Context, base string, f File, from int64) (*http.Response, error) {
	path := f.Path
	if f.Zip != "" {
		path = f.Zip
	}
	parts := strings.Split(path, "/")
	for k := range parts {
		parts[k] = url.PathEscape(parts[k])
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+strings.Join(parts, "/"), nil)
	if err != nil {
		return nil, err
	}
	expected := http.StatusOK
	switch {
	case f.Zip != "":
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", f.At, f.At+f.Packed-1))
		expected = http.StatusPartialContent
	case from > 0:
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		expected = http.StatusPartialContent
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBusy, err)
	}
	// A server that cannot go on may send all of it again.
	if resp.StatusCode == expected || from > 0 && resp.StatusCode == http.StatusOK && resp.ContentLength == f.Size {
		return resp, nil
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w: %s, %d %s", errBusy, f.Path, resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	return nil, fmt.Errorf("the download of %s failed: %d %s", f.Path, resp.StatusCode, http.StatusText(resp.StatusCode))
}

// is reports whether the bytes that came are the file that was tested.
func (f File) is(size int64, sum hash.Hash) error {
	if size != f.Size || hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("%s %w", f.Path, errWrong)
	}
	return nil
}

func fetch(ctx context.Context, base string, f File, to string) (err error) {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// A connection can stay open and send nothing more. Then a new one is better.
	silent := time.AfterFunc(quiet, cancel)
	defer silent.Stop()
	resp, err := ask(ctx, base, f, 0)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	var in io.Reader = listener{resp.Body, silent}
	if f.Zip != "" {
		in = flate.NewReader(io.LimitReader(in, f.Packed))
	}
	part, err := os.CreateTemp(filepath.Dir(to), "part-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(part.Name())
		}
	}()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(part, sum), io.LimitReader(in, f.Size+1))
	if err = errors.Join(err, part.Close()); err != nil {
		return fmt.Errorf("%w: %w", errBusy, err)
	}
	if err := f.is(size, sum); err != nil {
		return err
	}
	return os.Rename(part.Name(), to)
}
