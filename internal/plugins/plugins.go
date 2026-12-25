// Package plugins finds the CLAP plugins of this computer. A plugin is a program from someone
// else, so none of them is ever started before the person at this computer has allowed it. The
// permission is kept with the settings of the user, never in a piece or a package.
package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/plan"
	"musicalang/internal/syntax"
)

const (
	loading    = 30 * time.Second
	maxAnswer  = 16 << 20
	maxFiles   = 2000
	maxPlugins = 256 // in one file
)

// File is a file with plugins on this computer. It has not been opened.
type File struct {
	Name string
	Path string
}

// Allowed is a file that may be used, and what was in it then.
type Allowed struct {
	Path    string   `json:"path"`
	Sum     string   `json:"sha256"`
	Plugins []Plugin `json:"plugins"`
}

// Plugin is one instrument or effect.
type Plugin struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Vendor     string  `json:"vendor"`
	Version    string  `json:"version"`
	Instrument bool    `json:"instrument"`
	Effect     bool    `json:"effect"`
	Params     []Param `json:"params"`
}

// Param is a setting of a plugin.
type Param struct {
	ID    uint32  `json:"id"`
	Name  string  `json:"name"`
	Group string  `json:"group,omitempty"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Usual float64 `json:"usual"`
	Steps bool    `json:"steps,omitempty"`
}

// Percent is the usual value as a piece writes it.
func (p Param) Percent() float64 { return 100 * (p.Usual - p.Low) / (p.High - p.Low) }

// folders are the places that CLAP names for plugins.
func folders() (out []string) {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		out = []string{filepath.Join(os.Getenv("COMMONPROGRAMFILES"), "CLAP"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Common", "CLAP")}
	case "darwin":
		out = []string{"/Library/Audio/Plug-Ins/CLAP", filepath.Join(home, "Library/Audio/Plug-Ins/CLAP")}
	default:
		out = []string{filepath.Join(home, ".clap"), "/usr/lib/clap"}
	}
	out = append(out, filepath.SplitList(os.Getenv("CLAP_PATH"))...)
	// A folder without its full name would depend on where someone is, such as in a piece from
	// the internet.
	return slices.DeleteFunc(out, func(f string) bool { return !filepath.IsAbs(f) })
}

// Find lists the files with plugins on this computer. It only looks at their names.
func Find() (out []File) {
	seen := map[string]bool{}
	for _, folder := range folders() {
		_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err != nil || len(out) >= maxFiles {
				return filepath.SkipDir
			}
			if !strings.EqualFold(filepath.Ext(path), ".clap") {
				return nil
			}
			real, err := filepath.EvalSymlinks(path)
			if err == nil && !seen[real] {
				seen[real] = true
				out = append(out, File{strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), real})
			}
			if d.IsDir() { // a bundle on a Mac
				return filepath.SkipDir
			}
			return nil
		})
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// sum is the checksum of a file, or of everything in a bundle.
func sum(path string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		inside, err := filepath.Rel(path, name)
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			to, err := os.Readlink(name)
			fmt.Fprintf(h, "%q -> %q\n", inside, to)
			return err
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a normal file", name)
		}
		fmt.Fprintf(h, "%q %d\n", inside, info.Size())
		_, err = io.Copy(h, f)
		return err
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// ---- What is allowed ----

func settings() (string, error) {
	if f := os.Getenv("MUSICA_SETTINGS"); f != "" {
		return filepath.Join(f, "plugins.json"), nil
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, "musica", "plugins.json"), err
}

// List gives the allowed files.
func List() ([]Allowed, error) {
	name, err := settings()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Allowed
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s is damaged. Delete it, and allow your plugins again: %w", name, err)
	}
	return out, nil
}

func save(all []Allowed) error {
	name, err := settings()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(all, "", " ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), "plugins-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Changed reports whether a file is not the one any more that was allowed.
func (a Allowed) Changed() bool {
	now, err := sum(a.Path)
	return err != nil || now != a.Sum
}

// Allow remembers that a file may be used, and looks at what is in it. This starts the plugin,
// so ask must return true first.
func Allow(f File, ask func() bool) (Allowed, error) {
	before, err := sum(f.Path)
	if err != nil {
		return Allowed{}, err
	}
	if !ask() {
		return Allowed{}, ErrRefused
	}
	a := Allowed{Path: f.Path, Sum: before}
	if a.Changed() {
		return a, errors.New("the file changed just now. Try again")
	}
	if err := a.look(); err != nil {
		return a, err
	}
	all, err := List()
	if err != nil {
		return a, err
	}
	all = slices.DeleteFunc(all, func(b Allowed) bool { return b.Path == a.Path })
	return a, save(append(all, a))
}

// ErrRefused means that the person did not allow a plugin.
var ErrRefused = errors.New("nothing was allowed")

// Forget takes a permission back.
func Forget(path string) error {
	all, err := List()
	if err != nil {
		return err
	}
	return save(slices.DeleteFunc(all, func(a Allowed) bool { return a.Path == path }))
}

func (a *Allowed) look() error {
	found, err := host("list", a.Path)
	if err != nil {
		return err
	}
	var last error
	for _, p := range found[:min(len(found), maxPlugins)] {
		more, err := host("look", a.Path, p.ID)
		if err != nil || len(more) != 1 {
			last = fmt.Errorf("%s: %w", diag.Clean(p.Name), errors.Join(err, errors.New("it does not start")))
			continue
		}
		p = more[0]
		p.Name, p.Vendor, p.Version = diag.Clean(p.Name), diag.Clean(p.Vendor), diag.Clean(p.Version)
		if !p.Instrument && !p.Effect {
			continue
		}
		p.Params = named(p.Params)
		a.Plugins = append(a.Plugins, p)
	}
	if len(a.Plugins) == 0 {
		if last == nil {
			last = errors.New("it has no instrument and no effect")
		}
		return last
	}
	return nil
}

// named gives every setting a name of its own.
func named(params []Param) (out []Param) {
	count := map[string]int{}
	for _, p := range params {
		count[diag.Clean(p.Name)]++
	}
	seen := map[string]bool{}
	for _, p := range params {
		p.Name, p.Group = diag.Clean(p.Name), diag.Clean(p.Group)
		if count[p.Name] > 1 && p.Group != "" {
			p.Name = strings.Trim(p.Group, "/") + " " + p.Name
		}
		if p.Name == "" || strings.Contains(p.Name, `"`) || seen[p.Name] || !(p.High > p.Low) {
			continue // nobody could name it in a piece
		}
		seen[p.Name] = true
		out = append(out, p)
	}
	return out
}

// host runs musica-plugin-host, which starts the plugin.
func host(args ...string) (out []Plugin, err error) {
	program, err := engine.Program("musica-plugin-host", "MUSICA_PLUGIN_HOST", "the program that runs plugins")
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithTimeout(context.Background(), loading)
	defer stop()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = filepath.Dir(program) // Windows looks for parts of a plugin in the current folder too
	cmd.WaitDelay = time.Second
	said, problem := &limited{left: maxAnswer}, &limited{left: 1000}
	cmd.Stdout, cmd.Stderr = said, problem
	err = cmd.Run()
	switch text := strings.TrimSpace(diag.Clean(problem.String())); {
	case ctx.Err() != nil:
		return nil, errors.New("it does not answer")
	case err != nil && text != "" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1:
		return nil, errors.New(text)
	case err != nil:
		return nil, fmt.Errorf("it crashed (%w)", err)
	}
	if err := json.Unmarshal(said.Bytes(), &out); err != nil {
		return nil, errors.New("its answer cannot be read")
	}
	return out, nil
}

type limited struct {
	bytes.Buffer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	n := min(len(p), l.left)
	l.left -= n
	l.Buffer.Write(p[:n])
	return len(p), nil
}

// ---- Using them ----

// Use gives the plugins of a plan their files. Those that are missing or not allowed are taken
// out, and the plan gets a warning for each.
func Use(p *plan.Plan) {
	var find *finder
	told := map[string]bool{}
	use := func(want *plan.Plugin, instrument bool) *plan.Plugin {
		if want == nil {
			return nil
		}
		if find == nil {
			find = newFinder()
		}
		got, warnings := find.plugin(*want, instrument)
		for _, w := range warnings {
			if !told[w] {
				told[w] = true
				p.Warnings = append(p.Warnings, w)
			}
		}
		return got
	}
	effects := func(all []plan.Effect) (out []plan.Effect) {
		for _, e := range all {
			if e.Kind == "plugin" {
				if e.Plugin = use(e.Plugin, false); e.Plugin == nil {
					continue
				}
			}
			out = append(out, e)
		}
		return out
	}
	for i := range p.Tracks {
		p.Tracks[i].Plugin = use(p.Tracks[i].Plugin, true)
		p.Tracks[i].Effects = effects(p.Tracks[i].Effects)
	}
	for i := range p.Buses {
		p.Buses[i].Effects = effects(p.Buses[i].Effects)
	}
	p.Effects = effects(p.Effects)
}

type finder struct {
	allowed []Allowed
	err     error
	changed map[string]bool
	files   []File
	looked  bool
}

func newFinder() *finder {
	f := &finder{changed: map[string]bool{}}
	f.allowed, f.err = List()
	return f
}

func (f *finder) plugin(want plan.Plugin, instrument bool) (got *plan.Plugin, warnings []string) {
	without := "The effect is left out."
	if instrument {
		without = "You hear another sound in its place."
	}
	refuse := func(why string) (*plan.Plugin, []string) { return nil, []string{why + " " + without} }
	if f.err != nil {
		return refuse("Musica cannot read which plugins are allowed: " + f.err.Error() + ".")
	}
	name := diag.Clean(want.Name)
	for _, a := range f.allowed {
		for _, p := range a.Plugins {
			if !strings.EqualFold(p.Name, name) || instrument && !p.Instrument || !instrument && !p.Effect {
				continue
			}
			changed, known := f.changed[a.Path]
			if !known {
				changed = a.Changed()
				f.changed[a.Path] = changed
			}
			if changed {
				if _, err := os.Stat(a.Path); err != nil {
					return refuse(fmt.Sprintf("The plugin %s is not on this computer any more.", name))
				}
				return refuse(fmt.Sprintf("The file of the plugin %s has changed since you allowed it. If that was an update, run: musica plugins allow %q.", name, Base(a.Path)))
			}
			got, warnings = p.with(want)
			got.File = a.Path
			return got, warnings
		}
	}
	for _, a := range f.allowed {
		for _, p := range a.Plugins {
			if strings.EqualFold(p.Name, name) && instrument {
				return refuse(fmt.Sprintf("The plugin %s is an effect, not an instrument.", name))
			} else if strings.EqualFold(p.Name, name) {
				return refuse(fmt.Sprintf("The plugin %s is an instrument, not an effect.", name))
			}
		}
	}
	if !f.looked {
		f.files, f.looked = Find(), true
	}
	for _, file := range f.files {
		if strings.EqualFold(file.Name, name) {
			return refuse(fmt.Sprintf("The plugin %s is not allowed on this computer yet. If you trust it, run: musica plugins allow %q.", name, file.Name))
		}
	}
	return refuse(fmt.Sprintf("The plugin %s is not on this computer, or not allowed yet. See: musica plugins.", name))
}

// Base is the name of a file without its folder and ending.
func Base(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// with gives a plugin the settings that a piece writes, in its own units.
func (p Plugin) with(want plan.Plugin) (*plan.Plugin, []string) {
	out := &plan.Plugin{Name: p.Name, ID: p.ID}
	var warnings []string
	known := map[string]bool{}
	for _, x := range p.Params {
		known[x.Name] = true
	}
	for _, s := range want.Params {
		i := slices.IndexFunc(p.Params, func(x Param) bool { return strings.EqualFold(x.Name, s.Name) })
		if i < 0 {
			w := fmt.Sprintf("%s has no setting called %s.", p.Name, diag.Clean(s.Name))
			if c := syntax.Closest(s.Name, known); c != "" {
				w += " Did you mean " + c + "?"
			}
			warnings = append(warnings, fmt.Sprintf("%s See: musica plugins show %q.", w, p.Name))
			continue
		}
		x := p.Params[i]
		unit := func(v float64) float64 { return x.Low + v*(x.High-x.Low) }
		s.ID, s.Value = x.ID, unit(s.Value)
		s.Changes = slices.Clone(s.Changes)
		for k := range s.Changes {
			s.Changes[k].Value = unit(s.Changes[k].Value)
		}
		out.Params = append(out.Params, s)
	}
	return out, warnings
}
