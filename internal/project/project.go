package project

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"musicalang/internal/analysis"
	"musicalang/internal/lint"
	"musicalang/internal/lint/playability"
	"musicalang/internal/listening"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// Name is the file name of project settings.
const Name = "muse.toml"

// Project is what a muse.toml says. Without one, everything has its usual value.
type Project struct {
	File    string `toml:"-"`
	source  *source.File
	Project struct {
		Name    string   `toml:"name"`
		Version string   `toml:"version"`
		Authors []string `toml:"authors"`
		License string   `toml:"license"`
	} `toml:"project"`
	Packages map[string]Package `toml:"packages"` // by name, such as anna/oud
	Lint     struct {
		Severity map[string]string `toml:"severity"` // error, warning or off, by code
		Profile  string            `toml:"profile"`  // who should be able to play it
		Rules    []string          `toml:"rules"`
		Limits   struct {
			Piano  int     `toml:"piano"`  // semitones for one hand
			Frets  int     `toml:"frets"`  // neighbouring frets for the left hand
			Breath float64 `toml:"breath"` // seconds
		} `toml:"limits"` // in place of those of the profile
	} `toml:"lint"`
	Deep struct {
		Style   string                        `toml:"style"`   // of music, for the deep check
		Weights map[string]map[string]float64 `toml:"weights"` // by subject and measurement
	} `toml:"deep"`
}

// Package is one that a piece needs. It comes from an address or from a folder. If both are
// missing, it came from this computer, and others have to ask for it.
type Package struct {
	Version string `toml:"version"`
	From    string `toml:"from"`
	Folder  string `toml:"folder"` // counted from the muse.toml
}

// Read reads the muse.toml of one folder. Without one, it gives nil.
func Read(folder string) (*Project, error) {
	text, err := inside(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // no settings are not a mistake
	} else if err != nil {
		return nil, err
	}
	return read(filepath.Join(folder, Name), text)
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
	p.source = f
	data, err := toml.Decode(f.Text, p)
	if bad, ok := errors.AsType[toml.ParseError](err); ok {
		return nil, damaged(f, bad)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if left := data.Undecoded(); len(left) > 0 {
		key := left[0]
		known := map[string]bool{"project": true, "lint": true, "name": true, "authors": true, "license": true, "severity": true, "profile": true, "rules": true, "limits": true, "piano": true, "frets": true, "breath": true, "version": true, "packages": true, "from": true, "folder": true, "deep": true, "style": true, "weights": true}
		help := "It can have [project] with name, version, authors and license, [packages], [lint] with profile and rules, [lint.severity] and [lint.limits], [deep] with style, and [deep.weights]."
		if n := syntax.Closest(key[len(key)-1], known); n != "" {
			help = "Did you mean " + n + "?"
		}
		return nil, wrong(f, key, false, fmt.Sprintf("Musica does not know %q.", key.String()), help)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Packages)) {
		x, key := p.Packages[name], toml.Key{"packages", name}
		switch {
		case !packageName.MatchString(name):
			return nil, wrong(f, key, false, fmt.Sprintf("%q cannot be a package.", name), `Write the name of its maker and its own name: "anna/oud" = { version = "1.0.0", from = "https://…" }`)
		case x.From != "" && x.Folder != "":
			return nil, wrong(f, key, true, name+" has an address and a folder.", "Keep one of them.")
		case x.From != "" && !strings.HasPrefix(x.From, "https://"):
			return nil, wrong(f, key, true, "The address of "+name+" must begin with https://", `For a folder on this computer, write folder = "../oud"`)
		case x.Folder != "" && !relative(x.Folder):
			return nil, wrong(f, key, true, "The folder of "+name+" must be counted from this file.", `Write for example folder = "../oud"`)
		}
	}
	for code, s := range p.Lint.Severity {
		if !lint.Known(code) && !analysis.Known(code) && !listening.Known(code) {
			return nil, wrong(f, toml.Key{"lint", "severity", code}, false, "There is no rule "+code+".", "To see all rules, run: musica explain")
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
	if x := p.Deep.Style; x != "" && !slices.Contains(analysis.Styles(), x) {
		return nil, wrong(f, toml.Key{"deep", "style"}, true, fmt.Sprintf("There is no style %q.", x), "The style can be "+strings.Join(analysis.Styles(), ", ")+".")
	}
	for _, subject := range slices.Sorted(maps.Keys(p.Deep.Weights)) {
		for _, name := range slices.Sorted(maps.Keys(p.Deep.Weights[subject])) {
			key, full := toml.Key{"deep", "weights", subject, name}, subject+"."+name
			if !slices.Contains(analysis.Measurements(), full) {
				help := "To see all measurements, run: musica check --deep --verbose"
				if n := closest(full); n != "" {
					help = "Did you mean " + n + "?"
				}
				return nil, wrong(f, key, false, "There is no measurement "+full+".", help)
			}
			if w := p.Deep.Weights[subject][name]; !(w >= 0 && w <= 10) { // also refuses nan
				return nil, wrong(f, key, true, "This weight is not possible.", "It can be 0 to 10. 1 is usual, and 0 leaves the measurement out.")
			}
		}
	}
	return p, nil
}

func closest(measurement string) string {
	known := map[string]bool{}
	for _, m := range analysis.Measurements() {
		known[m] = true
	}
	return syntax.Closest(measurement, known)
}

// Judging says how the deep check judges in this project.
func (p *Project) Judging() analysis.Options {
	o := analysis.Options{Style: p.Deep.Style, Weights: map[string]float64{}}
	for subject, list := range p.Deep.Weights {
		for name, w := range list {
			o.Weights[subject+"."+name] = w
		}
	}
	return o
}

var packageName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/[a-z0-9]+(-[a-z0-9]+)*$`)

// relative reports whether a folder is counted from the piece. Others would only be right on
// one computer, and on Windows some reach another computer.
func relative(folder string) bool {
	return !strings.ContainsAny(folder, `\:`) && !strings.HasPrefix(folder, "/")
}

// Rules says how strict musica lint is in this project.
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
