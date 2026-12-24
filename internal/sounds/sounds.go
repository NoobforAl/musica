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

// Catalog lists the recorded instruments that Muse knows. Every file has a fixed version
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
	Changes string `json:"changes,omitempty"` // what Muse does differently
}

// Instrument is one recorded instrument.
type Instrument struct {
	Source string            `json:"source"`
	SFZ    string            `json:"sfz"`              // the file that describes the held sound
	Gain   float64           `json:"gain"`             // makes instruments from different libraries equally loud
	Styles map[string]string `json:"styles,omitempty"` // files for other ways to play, or for other vowels
	Files  []File            `json:"files"`
}

// File is one file of a source.
type File struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Text   string `json:"text,omitempty"` // the content, for small files that Muse brings itself

	// For a file inside a zip file: only this part of it is downloaded.
	Zip    string `json:"zip,omitempty"`
	At     int64  `json:"at,omitempty"`
	Packed int64  `json:"packed,omitempty"`
}

// Size is how many bytes must be downloaded for all files.
func (i Instrument) Size() (total int64) {
	for _, f := range i.Files {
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

// Load returns the catalog that is part of Muse.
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

// Folder is where sounds are kept. MUSE_SOUNDS changes it.
func Folder() (string, error) {
	if f := os.Getenv("MUSE_SOUNDS"); f != "" {
		return filepath.Abs(f)
	}
	base, err := os.UserCacheDir()
	return filepath.Join(base, "muse", "sounds"), err
}

func (i Instrument) place(folder, path string) string {
	return filepath.Join(folder, i.Source, filepath.FromSlash(path))
}

// SFZ returns the instrument's sound file if everything it needs is there.
func (c *Catalog) SFZ(folder, name string) (string, bool) {
	i, ok := c.Instruments[name]
	if !ok {
		return "", false
	}
	missing := i.missing(folder)
	for _, f := range missing {
		if f.Text == "" {
			return "", false
		}
	}
	// Muse brings these itself. After an update of Muse, they may be new.
	for _, f := range missing {
		if fetch(context.Background(), "", f, i.place(folder, f.Path)) != nil {
			return "", false
		}
	}
	return i.place(folder, i.SFZ), true
}

func (i Instrument) missing(folder string) (out []File) {
	for _, f := range i.Files {
		place := i.place(folder, f.Path)
		info, err := os.Stat(place)
		same := err == nil && info.Size() == f.Size
		if same && f.Text != "" { // a small change may keep the size
			text, err := os.ReadFile(place)
			same = err == nil && string(text) == f.Text
		}
		if !same {
			out = append(out, f)
		}
	}
	return out
}

// Missing is how many bytes must still be downloaded for an instrument.
func (c *Catalog) Missing(folder, name string) int64 {
	i := c.Instruments[name]
	return Instrument{Files: i.missing(folder)}.Size()
}

// Get downloads what is missing for an instrument. After an interruption, the next call goes
// on where this one stopped. done is called with the size of each finished file.
func (c *Catalog) Get(ctx context.Context, folder, name string, done func(int64)) error {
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
	for _, f := range i.missing(folder) {
		places <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wait.Go(func() {
			defer func() { <-places }()
			err := fetch(ctx, c.Sources[i.Source].Files, f, i.place(folder, f.Path))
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

func fetch(ctx context.Context, base string, f File, to string) (err error) {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	var in io.Reader = strings.NewReader(f.Text)
	if f.Text == "" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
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
			return err
		}
		expected := http.StatusOK
		if f.Zip != "" {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", f.At, f.At+f.Packed-1))
			expected = http.StatusPartialContent
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("the download failed: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != expected {
			return fmt.Errorf("the download of %s failed: %s", f.Path, resp.Status)
		}
		in = resp.Body
		if f.Zip != "" {
			in = flate.NewReader(io.LimitReader(resp.Body, f.Packed))
		}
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
		return fmt.Errorf("the download failed: %w", err)
	}
	if size != f.Size || hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("%s is not the file that was expected, so it was thrown away", f.Path)
	}
	return os.Rename(part.Name(), to)
}
