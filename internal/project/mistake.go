package project

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	"musicalang/internal/diag"
	"musicalang/internal/source"
)

// Mistake is something wrong in a muse.toml, with its place.
type Mistake struct{ diag.Diagnostic }

func (m *Mistake) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%s, line %d: %s %s", m.File.Name, m.Line(), m.Message, m.Help))
}

// wrong is a mistake at a key, such as lint.limits.piano. If value is true, what is written for
// the key is wrong, not the key.
func wrong(f *source.File, key toml.Key, value bool, message, help string) *Mistake {
	return &Mistake{diag.Diagnostic{Code: "E901", File: f, Span: find(f, key, value), Message: message, Help: help}}
}

// damaged is text that is not TOML.
func damaged(f *source.File, err toml.ParseError) *Mistake {
	at := source.Span{Start: min(err.Position.Start, len(f.Text))}
	at.End = min(at.Start+max(1, err.Position.Len), len(f.Text))
	if start, ok := f.LineStart(err.Position.Line); ok && f.Line(at.Start) != err.Position.Line {
		at = source.Span{Start: start, End: start + len(f.LineText(err.Position.Line))}
	}
	return &Mistake{diag.Diagnostic{Code: "E901", File: f, Span: at, Message: "Musica cannot read this setting: " + err.Message + ".",
		Help: `Write a name, then =, then the value. Texts need quotes: name = "Evening"`}}
}

var (
	table = regexp.MustCompile(`^\s*\[\s*([^\[\]]+?)\s*\]`)
	entry = regexp.MustCompile(`^\s*((?:"[^"]*"|'[^']*'|[\w-]+)(?:\s*\.\s*(?:"[^"]*"|'[^']*'|[\w-]+))*)\s*=\s*([^#]*[^#\s])?`)
)

// find looks for the line of a key. The TOML library does not tell it.
func find(f *source.File, key toml.Key, value bool) source.Span {
	want, here := plain(key.String()), ""
	for n := 1; ; n++ {
		start, ok := f.LineStart(n)
		if !ok {
			return source.Span{End: len(f.LineText(1))}
		}
		line := f.LineText(n)
		if m := table.FindStringSubmatchIndex(line); m != nil {
			here = plain(line[m[2]:m[3]])
			if here == want {
				return source.Span{Start: start + m[2], End: start + m[3]}
			}
			continue
		}
		m := entry.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		name := plain(line[m[2]:m[3]])
		if here != "" {
			name = here + "." + name
		}
		if name == want || strings.HasPrefix(want, name+".") {
			if value && m[4] >= 0 {
				return source.Span{Start: start + m[4], End: start + m[5]}
			}
			return source.Span{Start: start + m[2], End: start + m[3]}
		}
	}
}

func plain(key string) string { return strings.NewReplacer(`"`, "", "'", "", " ", "").Replace(key) }

// Wrong is a mistake at a key of these settings.
func (p *Project) Wrong(key toml.Key, message, help string) *Mistake {
	return wrong(p.source, key, false, message, help)
}
