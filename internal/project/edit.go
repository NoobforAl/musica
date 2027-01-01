package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// SetPackage writes a package into the text of a muse.toml, or takes it away if x is nil.
func SetPackage(text, name string, x *Package) (string, error) {
	if x == nil {
		return set(text, toml.Key{"packages", name}, "")
	}
	parts := []string{"version = " + quoted(x.Version)}
	if x.From != "" {
		parts = append(parts, "from = "+quoted(x.From))
	}
	if x.Folder != "" {
		parts = append(parts, "folder = "+quoted(x.Folder))
	}
	return set(text, toml.Key{"packages", name}, "{ "+strings.Join(parts, ", ")+" }")
}

// Set writes one setting, such as lint.limits.breath, into the text of a muse.toml. The value is
// a string, a list of them or a number; an empty one takes the setting away.
func Set(text string, key toml.Key, value any) (string, error) {
	written := ""
	switch v := value.(type) {
	case string:
		if v != "" {
			written = quoted(v)
		}
	case []string:
		list := make([]string, len(v))
		for i, x := range v {
			list[i] = quoted(x)
		}
		if len(v) > 0 {
			written = "[" + strings.Join(list, ", ") + "]"
		}
	case float64:
		if v != 0 {
			written = strconv.FormatFloat(v, 'f', -1, 64)
		}
	case nil:
	default:
		return "", fmt.Errorf("%s cannot be %v", key, value)
	}
	return set(text, key, written)
}

// quoted writes a text for TOML, which has the same signs for special letters as JSON.
func quoted(text string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(text) // a text always works
	return strings.TrimSpace(b.String())
}

// set puts a value, written as TOML, at a key, or takes the key away if the value is empty. The
// rest stays as it is, with its comments. If that is not possible, it says what to write.
func set(text string, key toml.Key, value string) (string, error) {
	before, err := read(Name, text)
	if err != nil {
		return "", err
	}
	want, err := tree(text)
	if err != nil {
		return "", err
	}
	if !put(want, key, value) {
		return text, nil // it is not there already
	}
	out, ok := written(text, key, value)
	// TOML can be written in many ways. Look whether this change did what it should.
	if ok {
		got, err := tree(out)
		ok = err == nil && reflect.DeepEqual(pruned(got), pruned(want))
	}
	if !ok && value == "" {
		return "", fmt.Errorf("Musica cannot change %s, line %d by itself. Please take %s away there", Name, before.source.Line(find(before.source, key, false).Start), last(key)) //nolint:staticcheck // a name
	}
	if !ok {
		return "", fmt.Errorf("Musica cannot change %s by itself. Please write this below [%s]: %s = %s", Name, key[:len(key)-1], toml.Key{last(key)}, value) //nolint:staticcheck // a name
	}
	if _, err := read(Name, out); err != nil {
		return "", err
	}
	return out, nil
}

func last(key toml.Key) string { return key[len(key)-1] }

func tree(text string) (map[string]any, error) {
	all := map[string]any{}
	_, err := toml.Decode(strings.TrimPrefix(text, "\uFEFF"), &all)
	return all, err
}

// put changes a setting in a tree. It reports false if there was nothing to take away.
func put(all map[string]any, key toml.Key, value string) bool {
	for _, name := range key[:len(key)-1] {
		next, ok := all[name].(map[string]any)
		if !ok {
			next = map[string]any{}
			all[name] = next
		}
		all = next
	}
	if value == "" {
		_, there := all[last(key)]
		delete(all, last(key))
		return there
	}
	one, err := tree("x = " + value)
	all[last(key)] = one["x"]
	return err == nil
}

// pruned leaves out tables with nothing in them, which mean nothing.
func pruned(all map[string]any) map[string]any {
	for name, x := range all {
		if t, ok := x.(map[string]any); ok && len(pruned(t)) == 0 {
			delete(all, name)
		}
	}
	return all
}

// written changes the lines of one setting. It reports false if it would lose a comment.
func written(text string, key toml.Key, value string) (string, bool) {
	end := "\n"
	if strings.Contains(text, "\r\n") {
		end = "\r\n"
	}
	above := plain(key[:len(key)-1].String())
	line := toml.Key{last(key)}.String() + " = " + value
	here, goes := "", -1 // the table of this line, and where a new setting goes
	for at := 0; at < len(text); {
		next := lineEnd(text, at)
		if m := table.FindStringSubmatch(text[at:next]); m != nil {
			if here = plain(m[1]); here == above {
				goes = next
			}
		} else if m := entry.FindStringSubmatchIndex(text[at:next]); m != nil && m[4] >= 0 {
			name, from := plain(text[at+m[2]:at+m[3]]), at+m[4]
			to, comment := valueEnd(text, from)
			next = lineEnd(text, to)
			if here != "" {
				name = here + "." + name
			}
			switch {
			case name == plain(key.String()) && value == "":
				return text[:at] + text[next:], !comment
			case name == plain(key.String()):
				return text[:from] + value + text[to:], !comment
			case here == above:
				goes = next
			}
		}
		at = next
	}
	switch {
	case value == "":
		return "", false
	case goes >= 0:
		if !strings.HasSuffix(text[:goes], "\n") {
			line = end + line
		}
		return text[:goes] + line + end + text[goes:], true
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += end
	}
	if lines := strings.Split(text, "\n"); len(lines) > 1 && strings.TrimSpace(lines[len(lines)-2]) != "" {
		text += end
	}
	return text + "[" + key[:len(key)-1].String() + "]" + end + line + end, true
}

// lineEnd is the start of the next line.
func lineEnd(text string, at int) int {
	if i := strings.IndexByte(text[at:], '\n'); i >= 0 {
		return at + i + 1
	}
	return len(text)
}

// valueEnd finds where a value ends, which can be some lines later. It also reports whether
// there is a comment in it.
func valueEnd(text string, at int) (end int, comment bool) {
	start, depth := at, 0
	for at < len(text) {
		switch c := text[at]; {
		case c == '"' || c == '\'':
			at = stringEnd(text, at)
			continue
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == '#' && depth > 0:
			comment = true
			at = lineEnd(text, at)
			continue
		case (c == '#' || c == '\n') && depth <= 0:
			return start + len(strings.TrimRight(text[start:at], " \t\r")), comment
		}
		at++
	}
	return start + len(strings.TrimRight(text[start:], " \t\r\n")), comment
}

func stringEnd(text string, at int) int {
	quote := text[at : at+1]
	if three := strings.Repeat(quote, 3); strings.HasPrefix(text[at:], three) {
		quote = three
	}
	for i := at + len(quote); i < len(text); i++ {
		switch {
		case text[i] == '\\' && quote[0] == '"':
			i++
		case strings.HasPrefix(text[i:], quote):
			return i + len(quote)
		case text[i] == '\n' && len(quote) == 1:
			return i
		}
	}
	return len(text)
}

// Keys are the settings that a program may change for the user.
var Keys = []string{"project.name", "project.version", "project.authors", "project.license", "lint.profile", "lint.rules", "lint.limits.piano", "lint.limits.frets", "lint.limits.breath", "deep.style"}

// KeyOf reads the name of a setting, such as lint.severity.P101.
func KeyOf(name string) (toml.Key, bool) {
	key := toml.Key(strings.Split(name, "."))
	return key, slices.Contains(Keys, name) || len(key) == 3 && key[0] == "lint" && key[1] == "severity"
}

// Text is what the muse.toml says now. It is empty if there is none.
func (p *Project) Text() string {
	if p.source == nil {
		return ""
	}
	return p.source.Text
}
