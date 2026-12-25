package project

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"musicalang/internal/source"
)

// line is how a package is written in a muse.toml.
func (x Package) line(name string) string {
	parts := []string{"version = " + strconv.Quote(x.Version)}
	if x.From != "" {
		parts = append(parts, "from = "+strconv.Quote(x.From))
	}
	if x.Folder != "" {
		parts = append(parts, "folder = "+strconv.Quote(x.Folder))
	}
	return fmt.Sprintf("%q = { %s }", name, strings.Join(parts, ", "))
}

var comment = regexp.MustCompile(`\}(\s*#.*)$`)

// SetPackage writes a package into the text of a muse.toml, or takes it away if x is nil. The
// rest stays as it is, with its comments. If that is not possible, it says what to write.
func SetPackage(text, name string, x *Package) (string, error) {
	end := "\n"
	if strings.Contains(text, "\r\n") {
		end = "\r\n"
	}
	before, err := read(Name, text)
	if err != nil {
		return "", err
	}
	if _, there := before.Packages[name]; x == nil && !there {
		return text, nil
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	if text == "" {
		lines = nil
	}
	f := source.New(Name, strings.Join(lines, "\n"))
	head, last, old := -1, -1, -1 // counted from 0
	here := ""
	for i, l := range lines {
		if m := table.FindStringSubmatch(l); m != nil {
			if here = plain(m[1]); here == "packages" {
				head, last = i, i
			}
			continue
		}
		if m := entry.FindStringSubmatch(l); m != nil && here == "packages" {
			last = i
			if plain(m[1]) == name {
				old = i
			}
		}
	}
	switch {
	case x == nil && old >= 0:
		lines = append(lines[:old:old], lines[old+1:]...)
	case x == nil:
	case old >= 0:
		note := ""
		if m := comment.FindStringSubmatch(lines[old]); m != nil {
			note = m[1]
		}
		lines[old] = x.line(name) + note
	case head >= 0:
		lines = append(lines[:last+1:last+1], append([]string{x.line(name)}, lines[last+1:]...)...)
	default:
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, "[packages]", x.line(name))
	}
	out := strings.Join(lines, end) + end
	// TOML can be written in many ways. Look whether this change did what it should.
	after, err := read(Name, out)
	if err == nil {
		got, there := after.Packages[name]
		if there == (x != nil) && (x == nil || got == *x) && len(after.Packages) == count(before.Packages, name, x) {
			return out, nil
		}
	}
	if x == nil {
		return "", fmt.Errorf("Musica cannot change %s, line %d by itself. Please take %s away there", Name, f.Line(find(f, toml.Key{"packages", name}, false).Start), name) //nolint:staticcheck // a name
	}
	return "", fmt.Errorf("Musica cannot change %s by itself. Please write this below [packages]: %s", Name, x.line(name)) //nolint:staticcheck // a name
}

func count(all map[string]Package, name string, x *Package) int {
	n := len(all)
	if _, there := all[name]; there {
		n--
	}
	if x != nil {
		n++
	}
	return n
}
