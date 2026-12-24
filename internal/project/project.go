package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"muselang/internal/lint"
	"muselang/internal/syntax"
)

// Name is the file name of project settings.
const Name = "muse.toml"

// Project is what a muse.toml says. Without one, everything has its usual value.
type Project struct {
	File    string `toml:"-"`
	Project struct {
		Name    string   `toml:"name"`
		Authors []string `toml:"authors"`
		License string   `toml:"license"`
	} `toml:"project"`
	Lint struct {
		Severity map[string]string `toml:"severity"` // error, warning or off, by code
	} `toml:"lint"`
}

// Find reads the muse.toml in a folder, or in the nearest folder above it that has one.
func Find(folder string) (*Project, error) {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	for {
		text, err := inside(folder)
		if err == nil {
			return read(filepath.Join(folder, Name), text)
		}
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, err
		}
		above := filepath.Dir(folder)
		if above == folder {
			return &Project{}, nil
		}
		folder = above
	}
}

// largest is the most bytes that a muse.toml may have.
const largest = 1 << 20

// inside reads the muse.toml of one folder. People share projects, so a link that leads out
// of the folder is refused, and so is anything that is not a file.
func inside(folder string) (string, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(Name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > largest {
		return "", fmt.Errorf("%s is not a settings file, or is too large", filepath.Join(folder, Name))
	}
	text, err := root.ReadFile(Name)
	return string(text), err
}

func read(name, text string) (*Project, error) {
	p := &Project{File: name}
	data, err := toml.Decode(text, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if left := data.Undecoded(); len(left) > 0 {
		key := left[0]
		known := map[string]bool{"project": true, "lint": true, "name": true, "authors": true, "license": true, "severity": true}
		help := "It can have [project] with name, authors and license, and [lint.severity]."
		if n := syntax.Closest(key[len(key)-1], known); n != "" {
			help = "Did you mean " + n + "?"
		}
		return nil, fmt.Errorf("%s: Muse does not know %q. %s", name, key.String(), help)
	}
	for code, s := range p.Lint.Severity {
		if !lint.Known(code) {
			return nil, fmt.Errorf("%s: there is no rule %s. To see all: muse explain", name, code)
		}
		if !slices.Contains([]string{"error", "warning", "off"}, s) {
			return nil, fmt.Errorf("%s: %s can be \"error\", \"warning\" or \"off\", not %q", name, code, s)
		}
	}
	return p, nil
}

// Credits adds the authors and the licence of the project to the credits of a piece that
// does not name its own.
func (p *Project) Credits(credits []string) []string {
	has := func(role string) bool {
		return slices.ContainsFunc(credits, func(c string) bool { return strings.HasPrefix(c, role+": ") })
	}
	composer, license := has("composer"), has("license")
	if len(p.Project.Authors) > 0 && !composer {
		credits = append(credits, "composer: "+strings.Join(p.Project.Authors, ", "))
	}
	if p.Project.License != "" && !license {
		credits = append(credits, "license: "+p.Project.License)
	}
	return credits
}
