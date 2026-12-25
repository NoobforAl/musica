package sound

import (
	"fmt"
	"strings"

	"musicalang/internal/syntax"
)

// maxSettings is the most that a piece can set in one plugin. The engine checks it too.
const maxSettings = 64

// Plugin is a program from someone else that makes or changes sound. Whether it is on this
// computer, and allowed there, is not known here. See package plugins.
type Plugin struct {
	Name     string    `json:"name"`
	Settings []Setting `json:"settings,omitempty"`
}

// Setting is one knob of a plugin.
type Setting struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"` // 0 is all the way to the left, 1 to the right
}

// ReadPlugin reads plugin "Surge XT" { "Filter 1 Cutoff" 40% }. It returns nil after a mistake.
func ReadPlugin(p syntax.Property, fail Fail) *Plugin {
	r := read(p, fail)
	out := r.plugin()
	r.end()
	if r.bad {
		return nil
	}
	return out
}

func (r *reader) plugin() *Plugin {
	if len(r.rest) == 0 || r.rest[0].Kind != syntax.String || strings.TrimSpace(r.rest[0].Text) == "" {
		r.needs("a name in quotes")
		return nil
	}
	out := &Plugin{Name: r.rest[0].Text}
	r.rest = r.rest[1:]
	if len(r.p.Block) > maxSettings {
		r.wrong(r.p.Name.Span, fmt.Sprintf("This plugin has %d settings here, but Musica uses %d at most.", len(r.p.Block), maxSettings), "Remove some of them.")
		return nil
	}
	seen := map[string]bool{}
	for _, p := range r.p.Block {
		if seen[p.Name.Text] {
			r.wrong(p.Name.Span, fmt.Sprintf("%q is here twice.", p.Name.Text), "Remove one of them.")
		}
		seen[p.Name.Text] = true
		one := &reader{p: p, rest: p.Values, fail: r.fail, bad: r.bad, kind: "plugin", what: fmt.Sprintf("%q", p.Name.Text)}
		out.Settings = append(out.Settings, Setting{p.Name.Text, one.amount(percent, 0, 100) / 100})
		one.end()
		r.bad = r.bad || one.bad
	}
	return out
}

// Set names a setting of a plugin in a change, counted from 0.
func Set(setting int) string { return fmt.Sprintf("setting %d", setting+1) }

// ReadSetting reads what a setting of a plugin changes to, such as "Cutoff" 20% to 80%. value is
// its name as Set gives it.
func ReadSetting(p syntax.Property, plugin *Plugin, fail Fail) (value string, from, to float64, ok bool) {
	r := read(p, fail)
	r.kind = "plugin change"
	if len(r.rest) == 0 || r.rest[0].Kind != syntax.String {
		r.needs("the name of a setting in quotes")
		return "", 0, 0, false
	}
	t := r.rest[0]
	names := map[string]bool{}
	for i, s := range plugin.Settings {
		names[s.Name] = true
		if s.Name != t.Text {
			continue
		}
		r.rest, r.what = r.rest[1:], fmt.Sprintf("%q", t.Text)
		from = r.amount(percent, 0, 100) / 100
		if to = from; r.more() && r.option("to") != "" {
			to = r.amount(percent, 0, 100) / 100
		}
		r.end()
		return Set(i), from, to, !r.bad
	}
	help := fmt.Sprintf("Write what it is at the start: plugin %q { %q 40%% }", plugin.Name, t.Text)
	if c := syntax.Closest(t.Text, names); c != "" {
		help = fmt.Sprintf("Did you mean %q?", c)
	}
	r.wrong(t.Span, fmt.Sprintf("%q is not in the { } of this plugin.", t.Text), help)
	return "", 0, 0, false
}
