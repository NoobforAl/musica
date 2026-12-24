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
	"muselang/internal/lint/playability"
	"muselang/internal/source"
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
		Profile  string            `toml:"profile"`  // who should be able to play it
		Rules    []string          `toml:"rules"`
		Limits   struct {
			Piano  int     `toml:"piano"`  // semitones for one hand
			Frets  int     `toml:"frets"`  // neighbouring frets for the left hand
			Breath float64 `toml:"breath"` // seconds
		} `toml:"limits"` // in place of those of the profile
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
	f := source.New(name, text)
	data, err := toml.Decode(f.Text, p)
	var bad toml.ParseError
	if errors.As(err, &bad) {
		return nil, damaged(f, bad)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if left := data.Undecoded(); len(left) > 0 {
		key := left[0]
		known := map[string]bool{"project": true, "lint": true, "name": true, "authors": true, "license": true, "severity": true, "profile": true, "rules": true, "limits": true, "piano": true, "frets": true, "breath": true}
		help := "It can have [project] with name, authors and license, [lint] with profile and rules, [lint.severity] and [lint.limits]."
		if n := syntax.Closest(key[len(key)-1], known); n != "" {
			help = "Did you mean " + n + "?"
		}
		return nil, wrong(f, key, false, fmt.Sprintf("Muse does not know %q.", key.String()), help)
	}
	for code, s := range p.Lint.Severity {
		if !lint.Known(code) {
			return nil, wrong(f, toml.Key{"lint", "severity", code}, false, "There is no rule "+code+".", "To see all rules, run: muse explain")
		}
		if !slices.Contains([]string{"error", "warning", "off"}, s) {
			return nil, wrong(f, toml.Key{"lint", "severity", code}, true, fmt.Sprintf("%s cannot be %q.", code, s), `Write "error", "warning" or "off".`)
		}
	}
	if x := p.Lint.Profile; x != "" {
		if _, ok := playability.Profiles[x]; !ok {
			return nil, wrong(f, toml.Key{"lint", "profile"}, true, fmt.Sprintf("There is no profile %q.", x), "The profile can be beginner, intermediate, advanced or professional.")
		}
	}
	for _, x := range p.Lint.Rules {
		if !slices.Contains(lint.Sets, x) {
			return nil, wrong(f, toml.Key{"lint", "rules"}, true, fmt.Sprintf("There are no rules called %q.", x), "The rules can be: "+strings.Join(lint.Sets, ", ")+".")
		}
	}
	if x := p.Lint.Limits; x.Piano < 0 || x.Piano > 24 || x.Frets < 0 || x.Frets > 12 || x.Breath < 0 || x.Breath > 120 {
		return nil, wrong(f, toml.Key{"lint", "limits"}, false, "A limit here is not possible.", "piano is 1 to 24 semitones, frets is 1 to 12, and breath is 1 to 120 seconds.")
	}
	return p, nil
}

// Rules says how strict muse lint is in this project.
func (p *Project) Rules() lint.Options {
	o := lint.Options{Profile: p.Lint.Profile, Sets: p.Lint.Rules}
	if x := p.Lint.Limits; x.Piano != 0 || x.Frets != 0 || x.Breath != 0 {
		if o.Profile == "" {
			o.Profile = playability.Usual
		}
		o.Limits = playability.Profiles[o.Profile]
		o.Profile = "custom"
		if x.Piano != 0 {
			o.Limits.Span = x.Piano
		}
		if x.Frets != 0 {
			o.Limits.Frets = x.Frets
		}
		if x.Breath != 0 {
			o.Limits.Breath = x.Breath
		}
	}
	return o
}

// Profile chooses who should be able to play, in place of what muse.toml says.
func (p *Project) Profile(name string) error {
	if _, ok := playability.Profiles[name]; !ok {
		return fmt.Errorf("the profile can be beginner, intermediate, advanced or professional, not %q", name)
	}
	p.Lint.Profile = name
	p.Lint.Limits.Piano, p.Lint.Limits.Frets, p.Lint.Limits.Breath = 0, 0, 0
	return nil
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
