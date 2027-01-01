package main

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"musicalang/docs"
	"musicalang/internal/lint"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/web"
)

// fill puts a page together from a template in site/.
func (s *site) fill(name string, data any) (template.HTML, error) {
	t, err := template.New(name).Funcs(tools).ParseFiles(filepath.Join(s.root, "site", name))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	err = t.Execute(&b, data)
	return template.HTML(b.String()), err
}

// wide is a chord that no hand on a guitar can hold.
const wide = `composition Impossible {
    instrument Guitar
    measure 1 { chord F2 E5 whole }
}
`

// long is a measure with a beat too many.
const long = `composition Song {
    instrument Piano
    meter 4/4
    measure 1 { C4 half  E4 half  G4 quarter }
}
`

func (s *site) home() error {
	p := &page{URL: "index.html", Title: "Musica: write music as text", Kind: "home",
		About: "Musica is a free text language for writing music. Hear it, check it, and print it as sheet music."}
	live, err := s.live("canon", p)
	if err != nil {
		return err
	}
	mistake, err := says(long, false)
	if err != nil {
		return err
	}
	warning, err := says(wide, true)
	if err != nil {
		return err
	}
	p.Body, err = s.fill("home.html", map[string]any{"Live": live, "Mistake": mistake, "Warning": warning, "Project": home, "Keys": keyboard()})
	s.add(p)
	return err
}

// live is a piece to hear, with its text and its paper.
func (s *site) live(id string, p *page) (template.HTML, error) {
	i := slices.IndexFunc(s.wishes.Piece, func(x piece) bool { return x.ID == id })
	if i < 0 {
		return "", fmt.Errorf("site/pieces.toml has no %s", id)
	}
	text, err := s.wishes.Piece[i].text(s.root)
	if err != nil {
		return "", err
	}
	folder := filepath.Join(s.root, "site", "music", id)
	paper, err := os.ReadFile(filepath.Join(folder, "paper.svg"))
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(folder, "heard.json"))
	if err != nil {
		return "", err
	}
	var h heard
	if err := json.Unmarshal(b, &h); err != nil {
		return "", err
	}
	if h.Text != sumOf(text) {
		return "", fmt.Errorf("%s changed after its sound and paper were made. Run: make site-music", id)
	}
	if p.Kind == "home" {
		if err := s.keyed(text, h.Notes); err != nil {
			return "", err
		}
	}
	notes, err := json.Marshal(h.Notes)
	if err != nil {
		return "", err
	}
	return s.fill("live.html", map[string]any{
		"ID": id, "Base": p.Base(), "Code": template.HTML(block(code(text, nil, true), "music score-text")),
		"Paper": template.HTML(inside(string(paper), id)), "Seconds": h.Seconds, "Credits": h.Credits,
		"Notes": template.JS(notes), "Length": clock(h.Seconds),
	})
}

func clock(seconds float64) string {
	return fmt.Sprintf("%d:%02d", int(seconds)/60, int(seconds)%60)
}

var ids = regexp.MustCompile(` id="([^"]*)"`)

// inside makes a picture ready for a page that has other pictures too: its names become its own.
func inside(svg, name string) string {
	m := ids.FindStringSubmatch(svg)
	if m == nil {
		return svg
	}
	seed := m[1]
	svg = ids.ReplaceAllStringFunc(svg, func(id string) string {
		if strings.Contains(id, seed) || web.Printed.MatchString(strings.TrimSpace(id)) {
			return id
		}
		return ""
	})
	return strings.ReplaceAll(svg, seed, "p-"+name)
}

func (s *site) documents() error {
	for _, d := range []struct{ from, nav, about string }{
		{"docs/install.md", "Install", "How to install Musica on Windows, on Linux or in VS Code, and how to remove it."},
		{"docs/how-it-works.md", "How it works", "From one text file to sound, sheet music, MIDI and MusicXML."},
	} {
		p := &page{URL: documents[d.from], Nav: d.nav, About: d.about, Kind: "document"}
		headings, err := s.document(d.from, p)
		if err != nil {
			return err
		}
		p.Aside = contents(headings)
		s.add(p)
		s.findAll(p, headings, d.nav)
	}
	return nil
}

func (s *site) findAll(p *page, headings []heading, kind string) {
	s.find(p.Title, p.URL, kind, "")
	for _, h := range headings {
		if h.Level == 2 {
			s.find(h.Text, p.URL+"#"+h.ID, p.Title, "")
		}
	}
}

// chapter is one step of the tutorial.
type chapter struct {
	title, anchor, text string
}

func (c chapter) url() string { return "learn/" + slug(c.title) + ".html" }

const tutorial = "docs/tutorial.md"

var numbered = regexp.MustCompile(`^\d+\. `)

func (s *site) readChapters() error {
	text, err := s.read(tutorial)
	if err != nil {
		return err
	}
	for _, x := range strings.Split(text, "\n## ")[1:] {
		title, body, _ := strings.Cut(x, "\n")
		s.chapters = append(s.chapters, chapter{numbered.ReplaceAllString(title, ""), slug(title), strings.TrimSpace(body)})
	}
	return nil
}

func (s *site) learn() error {
	text, err := s.read(tutorial)
	if err != nil {
		return err
	}
	p := &page{URL: documents[tutorial], Nav: "Learn", Kind: "document wide", About: "Learn to write music as text in ten short chapters. You do not need to know how to program."}
	before, _, _ := strings.Cut(text, "\n## ")
	title, intro, _ := strings.Cut(strings.TrimSpace(before), "\n")
	p.Title = strings.TrimPrefix(title, "# ")
	body, _, err := s.render(tutorial, intro, p)
	if err != nil {
		return err
	}
	var list strings.Builder
	for _, c := range s.chapters {
		fmt.Fprintf(&list, "<li>%s<a href=\"%s\">%s</a></li>\n", iconFor(c.title), c.url(), html.EscapeString(c.title))
	}
	p.Body = template.HTML("<h1>" + html.EscapeString(p.Title) + "</h1>\n" + s.staff(-1, p) + body + "<ol class=\"rows chapters\">\n" + list.String() + "</ol>\n")
	s.add(p)
	s.find(p.Title, p.URL, "Learn", "")
	for i, c := range s.chapters {
		p := &page{URL: c.url(), Title: c.title, Nav: "Learn", Kind: "document", About: "Learn Musica: " + c.title + "."}
		body, _, err := s.render(tutorial, c.text, p)
		if err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString(s.staff(i, p))
		b.WriteString("<h1>" + html.EscapeString(c.title) + "</h1>\n" + body + "<nav class=\"turn\" aria-label=\"Chapters\">")
		if i > 0 {
			fmt.Fprintf(&b, `<a rel="prev" href="%s">%sBack: %s</a>`, p.Base()+s.chapters[i-1].url(), icon("back"), html.EscapeString(s.chapters[i-1].title))
		}
		if i+1 < len(s.chapters) {
			fmt.Fprintf(&b, `<a rel="next" href="%s">Next: %s%s</a>`, p.Base()+s.chapters[i+1].url(), html.EscapeString(s.chapters[i+1].title), icon("next"))
		}
		b.WriteString("</nav>\n")
		p.Body = template.HTML(b.String())
		s.add(p)
		s.find(c.title, p.URL, "Learn", "")
	}
	return nil
}

// staff shows the chapters as a scale. The note of this chapter is filled.
func (s *site) staff(now int, p *page) string {
	var b strings.Builder
	const step, top, gap = 64, 30, 12 // between notes, above the staff, between its lines
	width := 40 + step*len(s.chapters) + 10
	fmt.Fprintf(&b, `<nav class="staff" aria-label="Chapters"><svg viewBox="0 0 %d 112" role="list">`, width)
	for line := range 5 {
		fmt.Fprintf(&b, `<path class="line" d="M0 %d.5H%d"/>`, top+line*gap, width)
	}
	fmt.Fprintf(&b, `<path class="line" d="M%d.5 %dV%d"/><path class="end" d="M%d %dV%d"/>`, width-8, top, top+4*gap, width-2, top, top+4*gap)
	for i, c := range s.chapters {
		x, y := 40+i*step, top+5*gap-i*gap/2 // the first is middle C
		class, current := "", ""
		if i == now {
			class, current = ` class="now"`, ` aria-current="page"`
		}
		stem := fmt.Sprintf("M%d %dv-36", x+8, y-2)
		if i > 5 { // from B on, the stem goes down
			stem = fmt.Sprintf("M%d %dv36", x-8, y+2)
		}
		ledger := ""
		if i == 0 {
			ledger = fmt.Sprintf(`<path class="line" d="M%d %d.5h32"/>`, x-16, y)
		}
		fmt.Fprintf(&b, `<a%s href="%s"%s role="listitem" aria-label="%s"><title>%s</title><rect x="%d" y="0" width="%d" height="112"/>%s<path class="stem" d="%s"/><ellipse cx="%d" cy="%d" rx="8.5" ry="6" transform="rotate(-20 %d %d)"/></a>`,
			class, p.Base()+c.url(), current, html.EscapeString(c.title), html.EscapeString(c.title), x-step/2, step, ledger, stem, x, y, x, y)
	}
	b.WriteString("</svg></nav>\n")
	return b.String()
}

// group is a part of the page with all words, or with all mistakes.
type group struct {
	ID, Title string
	Entries   []entry
}

type entry struct {
	ID      string
	Names   []string
	Where   string
	Meaning template.HTML
	Code    template.HTML
	Paper   template.HTML
}

// blockNames says for a word with a meaning of its own in some place, where that is.
var blockNames = map[string][2]string{
	"play": {"Inside play", "inside play"}, "make": {"Making instruments", "where an instrument is made"},
	"synth": {"Making instruments", "inside synth"}, "effects": {"Effects", "inside effects"},
	"top": {"Values with a name", "at the top of a file"}, "credits": {"Credits", "inside credits"},
}

// wordID is the address of a word on its page.
func wordID(e docs.Entry) string {
	id := strings.Join(e.Names, "-")
	if e.Block != "" {
		id += "-in-" + e.Block
	}
	return id
}

// groupWords sorts the words into the sections of docs/spec/keywords.md.
func (s *site) groupWords() ([]group, error) {
	text, err := s.read("docs/spec/keywords.md")
	if err != nil {
		return nil, err
	}
	var groups []group
	sections := map[string]string{}
	for _, x := range regexp.MustCompile(`(?m)^###? `).Split(text, -1)[1:] {
		title, body, _ := strings.Cut(x, "\n")
		title = strings.ReplaceAll(strings.TrimPrefix(title, "Between the braces of "), "`", "")
		if title == "synth" {
			title = "Making instruments"
		}
		if title == "effects" {
			title = "Effects"
		}
		if _, ok := sections[title]; !ok {
			groups = append(groups, group{ID: "group-" + slug(title), Title: title})
		}
		sections[title] += body
	}
	for _, e := range docs.Entries() {
		k := -1
		if e.Block != "" {
			k = slices.IndexFunc(groups, func(g group) bool { return g.Title == blockNames[e.Block][0] })
		} else {
			word := regexp.MustCompile("`[^`|]*\\b" + regexp.QuoteMeta(e.Names[0]) + "\\b[^`|]*`")
			first := regexp.MustCompile("(?m)^\\|[^|]*`" + regexp.QuoteMeta(e.Names[0]) + "`")
			for _, find := range []*regexp.Regexp{first, word} {
				if k < 0 {
					k = slices.IndexFunc(groups, func(g group) bool { return find.MatchString(sections[g.Title]) })
				}
			}
		}
		if k < 0 {
			return nil, fmt.Errorf("docs/spec/keywords.md does not have the word %s", e.Names[0])
		}
		x := entry{ID: wordID(e), Names: e.Names, Meaning: template.HTML(html.EscapeString(e.Meaning)), Code: template.HTML(block(code(e.Example, nil, false), "music"))}
		if e.Block != "" {
			x.Where = blockNames[e.Block][1]
		}
		groups[k].Entries = append(groups[k].Entries, x)
	}
	return slices.DeleteFunc(groups, func(g group) bool { return len(g.Entries) == 0 }), nil
}

func (s *site) words() error {
	p := &page{URL: documents["docs/spec/help.md"], Title: "Words", Nav: "Words", Kind: "entries", About: "Every word of Musica, with its meaning and an example."}
	groups, err := s.groupWords()
	if err != nil {
		return err
	}
	b, err := s.read("site/music/words/" + wordsFile)
	if err != nil {
		return err
	}
	sums := map[string]string{}
	if err := json.Unmarshal([]byte(b), &sums); err != nil {
		return err
	}
	for _, name := range s.wishes.Words.Printed {
		e, ok := entryOf(name)
		if !ok || sums[name] != sumOf(e.Example) {
			return fmt.Errorf("the example for %s changed after its paper was made. Run: make site-music", name)
		}
		svg, err := s.read("site/music/words/" + name + ".svg")
		if err != nil {
			return err
		}
		for g := range groups {
			for k := range groups[g].Entries {
				if x := &groups[g].Entries[k]; x.ID == wordID(e) {
					x.Paper = template.HTML(inside(svg, name))
				}
			}
		}
	}
	for _, g := range groups {
		for _, x := range g.Entries {
			s.find(strings.Join(x.Names, ", "), p.URL+"#"+x.ID, "Word", strings.TrimSpace(x.Where+" "+html.UnescapeString(string(x.Meaning))))
		}
	}
	if p.Body, err = s.fill("words.html", groups); err != nil {
		return err
	}
	s.add(p)

	list := &page{URL: documents["docs/spec/keywords.md"], Nav: "Words", Kind: "document", About: "All words of Musica in short tables, to print or to keep beside you."}
	headings, err := s.document("docs/spec/keywords.md", list)
	if err != nil {
		return err
	}
	list.Title, list.Aside = "All words in short tables", contents(headings)
	list.Body = template.HTML(strings.Replace(string(list.Body), ">Keywords</h1>", ">"+list.Title+"</h1>", 1))
	s.add(list)
	s.find(list.Title, list.URL, "Words", "")
	return nil
}

// mistake is one message with a code.
type mistake struct {
	Code, About string
	Says        [][2]template.HTML // the message and what to do
	Wrong       template.HTML
	Right       template.HTML
}

func (s *site) mistakes() error {
	const from = "docs/spec/messages.md"
	p := &page{URL: documents[from], Title: "Mistakes", Nav: "Mistakes", Kind: "entries", About: "Every message of Musica, with a wrong and a corrected example."}
	text, err := s.read(from)
	if err != nil {
		return err
	}
	type part struct {
		ID, Title string
		Mistakes  []*mistake
	}
	var groups []part
	for _, x := range strings.Split(text, "\n## ")[1:] {
		title, body, _ := strings.Cut(x, "\n")
		g := part{ID: "group-" + slug(title), Title: title}
		for row := range strings.Lines(body) {
			cells := strings.Split(strings.ReplaceAll(strings.TrimSpace(row), `\|`, "\x00"), "|")
			if len(cells) < 4 {
				continue
			}
			for i, c := range cells {
				cells[i] = strings.TrimSpace(strings.ReplaceAll(c, "\x00", "|"))
			}
			code := cells[1]
			if !regexp.MustCompile(`^[A-Z]\d{3}$`).MatchString(code) {
				continue
			}
			k := slices.IndexFunc(g.Mistakes, func(m *mistake) bool { return m.Code == code })
			if k < 0 {
				m, err := s.mistake(code)
				if err != nil {
					return err
				}
				k = len(g.Mistakes)
				g.Mistakes = append(g.Mistakes, m)
				s.find(code, p.URL+"#"+code, "Mistake", cells[2])
			}
			m := g.Mistakes[k]
			message, err := s.line(from, cells[2], p)
			if err != nil {
				return err
			}
			if len(cells) == 5 {
				help, err := s.line(from, cells[3], p)
				if err != nil {
					return err
				}
				m.Says = append(m.Says, [2]template.HTML{template.HTML(message), template.HTML(help)})
			} else {
				m.Says = append(m.Says, [2]template.HTML{template.HTML(message)})
			}
		}
		if len(g.Mistakes) > 0 {
			groups = append(groups, g)
		}
	}
	sample, err := says(long, false)
	if err != nil {
		return err
	}
	p.Body, err = s.fill("mistakes.html", map[string]any{"Groups": groups, "Sample": sample})
	s.add(p)
	return err
}

func (s *site) mistake(name string) (*mistake, error) {
	m := &mistake{Code: name}
	for _, r := range lint.Rules {
		if r.Code == name {
			m.About = r.About + " For example: " + r.Example + "."
		}
	}
	x, ok := docs.Example(name)
	if !ok {
		return m, nil
	}
	var wrong []source.Span
	right := x.Right
	for _, d := range studio.Compile("song.muse", x.Source, studio.Loader(filepath.ToSlash(filepath.Join(s.root, "song.muse")), nil)).Diags.Sorted() {
		if d.Code == name {
			wrong = append(wrong, d.Span)
			if d.Fix != nil && right == "" {
				right = x.Source[:d.Fix.Span.Start] + d.Fix.Text + x.Source[d.Fix.Span.End:]
			}
			break
		}
	}
	m.Wrong = template.HTML(block(code(x.Source, wrong, false), "music"))
	if right != "" {
		m.Right = template.HTML(block(code(right, nil, false), "music"))
	}
	return m, nil
}

type exampleRow struct {
	ID, Title string
	Hear      string // how long it is, if people can hear it here
	About     template.HTML
}

var exampleLine = regexp.MustCompile(`(?m)^\| \[\d+ ([^\]]+)\]\(([^)]+)\.muse\) \| (.*) \|$`)

func (s *site) examples() error {
	const from = "examples/README.md"
	text, err := s.read(from)
	if err != nil {
		return err
	}
	p := &page{URL: documents[from], Title: "Examples", Nav: "Examples", Kind: "document wide", About: "Pieces written in Musica, to hear, to read and to copy."}
	var rows []exampleRow
	for _, m := range exampleLine.FindAllStringSubmatch(text, -1) {
		title, id := m[1], m[2]
		about, err := s.line(from, m[3], p)
		if err != nil {
			return err
		}
		hear := slices.ContainsFunc(s.wishes.Piece, func(x piece) bool { return x.ID == id })
		row := exampleRow{ID: id, Title: title, About: template.HTML(about)}
		if hear {
			b, err := s.read("site/music/" + id + "/heard.json")
			if err != nil {
				return err
			}
			var h heard
			if err := json.Unmarshal([]byte(b), &h); err != nil {
				return err
			}
			row.Hear = clock(h.Seconds)
		}
		rows = append(rows, row)
		one := &page{URL: "examples/" + id + ".html", Title: title, Nav: "Examples", Kind: "example", About: "An example for Musica: " + title + "."}
		if about, err = s.line(from, m[3], one); err != nil {
			return err
		}
		file := "examples/" + id + ".muse"
		piece, err := s.read(file)
		if err != nil {
			return err
		}
		files, err := s.together(file)
		if err != nil {
			return err
		}
		data := map[string]any{"ID": id, "Editor": files != nil, "Title": title, "About": template.HTML(about), "File": file, "Project": home, "Base": one.Base()}
		if hear {
			data["Live"], err = s.live(id, one)
		} else {
			data["Code"] = template.HTML(block(code(piece, nil, false), "music"))
		}
		if err != nil {
			return err
		}
		if one.Body, err = s.fill("example.html", data); err != nil {
			return err
		}
		s.add(one)
		s.find(title, one.URL, "Example", "")
	}
	if len(rows) < 21 {
		return fmt.Errorf("%s has only %d examples", from, len(rows))
	}
	p.Body, err = s.fill("examples.html", map[string]any{"Rows": rows, "Project": home})
	s.add(p)
	s.find(p.Title, p.URL, "Examples", "")
	return err
}

func (s *site) guides() error {
	list := []struct{ from, title, about string }{
		{"editors/vscode/README.md", "Musica in VS Code", "Play, see the notes beside the code, change notes with keys, and export"},
		{"docs/spec/playing.md", "How Musica plays", "What each word does to the sound, mixing, rooms, and where downloads are"},
		{"docs/making-instruments.md", "Make your own instrument", "From another instrument, from sound files, or from layers"},
		{"docs/packages.md", "Packages", "Use instruments and patterns from other people, and share yours"},
		{"docs/expert-sound.md", "Sound for experts", "Your own synth, effects, plugins and sounds that change"},
		{"docs/deep-check.md", "The deep check", "How Musica looks at harmony, melody, rhythm and form"},
	}
	p := &page{URL: "guides.html", Title: "Guides", Nav: "Guides", Kind: "document wide", About: "Guides to VS Code, sound, instruments and packages."}
	var b strings.Builder
	b.WriteString("<h1>Guides</h1>\n<p>Each guide is about one subject. If you are new, <a href=\"learn.html\">learn the basics</a> first.</p>\n<ul class=\"rows\">\n")
	for _, g := range list {
		one := &page{URL: documents[g.from], Nav: "Guides", Kind: "document", About: g.about + "."}
		headings, err := s.document(g.from, one)
		if err != nil {
			return err
		}
		one.Title, one.Aside = g.title, contents(headings)
		s.add(one)
		s.findAll(one, headings, "Guide")
		fmt.Fprintf(&b, "<li>%s<a href=\"%s\">%s</a><p>%s.</p></li>\n", iconFor(g.title), one.URL, g.title, html.EscapeString(g.about))
	}
	b.WriteString("</ul>\n<p>For exact rules, GitHub has the <a href=\"" + home + "/blob/main/docs/spec/grammar.md\">grammar</a>, the <a href=\"" + home + "/blob/main/docs/spec/meaning.md\">meaning of each part</a> and the <a href=\"" + home + "/tree/main/docs/design\">design notes</a>.</p>\n")
	p.Body = template.HTML(b.String())
	s.add(p)
	return nil
}

// lost is the page for an address that does not exist.
func (s *site) lost() error {
	p := &page{URL: "404.html", Title: "This page is not here", Kind: "document", About: "This address does not exist."}
	p.Body = template.HTML(`<h1>This page is not here</h1><p>The address has a mistake, or the page moved. Look for it with the search, or begin at the <a href="/musica/index.html">front page</a>.</p>`)
	s.add(p)
	return nil
}
