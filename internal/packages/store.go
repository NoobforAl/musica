package packages

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"musicalang/internal/home"
)

// Downloaded packages are also kept for all projects of a person, as zip files. So a second
// project gets a package without internet. Each project still has its own copy, which goes along
// when someone copies its folder.

// store is the folder with these files. An empty one keeps nothing.
type store string

func openStore() store {
	folder, err := home.For("packages", "MUSICA_PACKAGES")
	if err != nil {
		return ""
	}
	return store(folder)
}

// ending is how the file of an address ends. The same version can be at several addresses.
func ending(address string) string {
	sum := sha256.Sum256([]byte(address))
	return "-" + hex.EncodeToString(sum[:8]) + ".zip"
}

// find lists the files from an address.
func (s store) find(address string) (out []string) {
	if s == "" {
		return nil
	}
	makers, err := os.ReadDir(string(s))
	if err != nil {
		return nil
	}
	for _, m := range makers {
		if !m.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(string(s), m.Name()))
		for _, f := range files {
			if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ending(address)) {
				out = append(out, filepath.Join(string(s), m.Name(), f.Name()))
			}
		}
	}
	return out
}

// open gives the package from an address, and its sum. Without one that is whole, it is nil.
func (s store) open(address string) (c *Contents, sum string, done func()) {
	for _, name := range s.find(address) {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		info, err := f.Stat()
		if err == nil {
			c, err = ReadZip(f, info.Size())
		}
		if err == nil {
			sum, err = c.copyTo(nil) // reads everything, so it also finds damage
		}
		if err == nil {
			return c, sum, func() { _ = f.Close() }
		}
		_ = f.Close()
	}
	return nil, "", nil
}

// part makes a file for a download. If that is not possible in the store, it is somewhere else,
// and will not be kept.
func (s store) part() (*os.File, error) {
	if s != "" && home.Make(string(s)) == nil {
		// Downloads that ended with the computer. None takes more than two hours.
		old, _ := filepath.Glob(filepath.Join(string(s), "part-*"))
		for _, name := range old {
			if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(name)
			}
		}
		if f, err := os.CreateTemp(string(s), "part-*"); err == nil {
			return f, nil
		}
	}
	return os.CreateTemp("", "musica-package-*")
}

// keep gives a downloaded file its place. It is only a help for later, so nothing else fails
// if this does.
func (s store) keep(part, address string, a About) {
	if s == "" || filepath.Dir(part) != filepath.Clean(string(s)) {
		return
	}
	to := filepath.Join(string(s), filepath.FromSlash(a.Name)+"@"+a.Version+ending(address))
	if os.MkdirAll(filepath.Dir(to), 0o755) != nil {
		return
	}
	old := s.find(address)
	if os.Rename(part, to) != nil {
		return
	}
	for _, name := range old {
		if name != to {
			_ = os.Remove(name) // another version was at this address
		}
	}
}
