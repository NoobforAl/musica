package sema

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/syntax"
)

// shortName is what can stand before the dot in basic.Arpeggio(C4).
var shortName = regexp.MustCompile(`^\pL[\pL\pM\p{Nd}_]*$`)

// ShortName reports whether a file can be used by its own name. Others need as.
func ShortName(file string) bool { return shortName.MatchString(file) && syntax.Taken(file) == "" }

// useFolder reads every file of a folder. It reports false if the name does not mean a folder. A
// file of the same name comes first.
func (c *compiler) useFolder(s *scope, u *syntax.Use, own string, file bool) bool {
	folder := strings.TrimSuffix(own, ".muse")
	list, there := c.read(folder + "/")
	names := strings.Split(list, "\n")
	if !there || slices.ContainsFunc(names, func(n string) bool { return !strings.HasSuffix(n, ".muse") || strings.Contains(n, "/") }) {
		return false // there is no folder, or nothing in it
	}
	if file {
		if _, mine := c.read(own); mine {
			c.report(diag.Info, s.file, u.What.Span, "I103", fmt.Sprintf("%q is a file and also a folder, so Musica uses the file.", u.What.Text), fmt.Sprintf("For the folder, name a file in it: use \"%s/%s\"", u.What.Text, strings.TrimSuffix(names[0], ".muse")))
		}
		return false
	}
	delete(s.files, nickname(u))
	first := strings.TrimSuffix(names[0], ".muse")
	if u.As.Text != "" {
		s.files[u.As.Text] = nil
		s.fail(c, u.As.Span, "E230", fmt.Sprintf("%q is a folder, so it cannot have one short name.", u.What.Text), fmt.Sprintf("Leave out as %s. Each file keeps its own name, such as %s.", u.As.Text, first))
		return true
	}
	var found []string
	for _, file := range names {
		name := path.Join(folder, file)
		nick := strings.TrimSuffix(file, ".muse")
		if c.loading[name] {
			continue // a file of the folder may use the folder: it means the others
		}
		if c.loaded[name] == nil {
			if len(c.loaded)+len(c.loading) >= maxFiles {
				if !c.full {
					s.fail(c, u.What.Span, "E802", "This piece uses too many files.", fmt.Sprintf("Musica allows %d. Name only the files that you need.", maxFiles))
				}
				c.full = true
				c.lost(s, u)
				return true
			}
			text, ok := c.read(name)
			if !ok {
				continue
			}
			c.open(name, text)
		}
		other := c.loaded[name]
		if len(u.Names) > 0 {
			if other.has(u.Names[0].Text) {
				found = append(found, nick)
			}
			continue
		}
		if !ShortName(nick) {
			s.nameless = append(s.nameless, path.Join(u.What.Text, nick))
		} else if _, taken := s.files[nick]; !taken {
			s.files[nick] = other
		}
		s.join(other)
	}
	if len(u.Names) > 0 {
		c.lost(s, u)
		help := "Name the file that has it, such as use " + u.Names[0].Text + " from \"" + u.What.Text + "/" + first + "\""
		if len(found) > 0 {
			help = "Write use " + u.Names[0].Text + " from \"" + u.What.Text + "/" + found[0] + "\""
		}
		s.fail(c, u.What.Span, "E230", fmt.Sprintf("%q is a folder, not a file.", u.What.Text), help)
	}
	return true
}

func (s *scope) has(name string) bool {
	return s.patterns[name] != nil || s.values[name] != nil || s.made[name] != nil || s.ensembles[name] != nil
}

// lost keeps the names of a file that could not be read, so that they are not reported too.
func (c *compiler) lost(s *scope, u *syntax.Use) {
	for _, n := range u.Names {
		if !s.has(n.Text) {
			s.patterns[n.Text] = &pattern{Pattern: &syntax.Pattern{Name: n}, scope: s, lost: true, done: map[string]ir.Node{}}
			s.values[n.Text] = &value{Named: &syntax.Named{Name: n, Bad: true}, scope: s, checked: true}
		}
	}
}

// take gives a file single names of another one: use Motif, tap from "patterns/basic".
func (c *compiler) take(s *scope, u *syntax.Use, other *scope) {
	for _, n := range u.Names {
		name := n.Text
		if !other.has(name) {
			known := map[string]bool{}
			for x := range other.patterns {
				known[x] = true
			}
			for x := range other.values {
				known[x] = true
			}
			for x := range other.made {
				known[x] = true
			}
			for x := range other.ensembles {
				known[x] = true
			}
			help := "Check the spelling."
			if x := syntax.Closest(name, known); x != "" {
				help = "Did you mean " + x + "?"
			}
			s.fail(c, n.Span, "E225", fmt.Sprintf("The file %q has nothing called %s.", u.What.Text, name), help)
			c.lost(s, &syntax.Use{Names: []syntax.Name{n}})
			continue
		}
		again := func(old *scope, at syntax.Name) {
			label := "the first"
			if old != s {
				label = "from here"
			}
			s.fail(c, n.Span, "E202", fmt.Sprintf("%s already has another meaning here.", name), "Use the file with a short name: use \""+u.What.Text+"\" as te. Then write te."+name).Mark("the second").See(old.file, at.Span, label)
		}
		if p := other.patterns[name]; p != nil {
			if old := s.patterns[name]; old != nil && old != p {
				again(old.scope, old.Name)
				continue
			}
			s.patterns[name] = p
		}
		if v := other.values[name]; v != nil {
			if old := s.values[name]; old != nil && old != v {
				again(old.scope, old.Name)
				continue
			}
			s.values[name] = v
		}
		if i := other.made[name]; i != nil {
			if block := s.blocks[name]; block != nil {
				again(s, block.Name)
				continue
			}
			s.made[name] = i
		}
		if e := other.ensembles[name]; e != nil && s.ensembles[name] == nil {
			s.ensembles[name] = e
		}
	}
}
