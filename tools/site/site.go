package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const home = "https://github.com/NoobforAl/musica"

// address is where the website is. Only the page for a wrong address and the preview that other
// websites show need it; all links count from their own page.
const address = "https://noobforal.github.io/musica/"

// documents are the documents that are pages of the website, by their place in the project.
// Links to all others lead to GitHub.
var documents = map[string]string{
	"README.md":                  "index.html",
	"docs/install.md":            "install.html",
	"docs/how-it-works.md":       "how-it-works.html",
	"docs/tutorial.md":           "learn.html",
	"docs/spec/keywords.md":      "words/list.html",
	"docs/spec/help.md":          "words.html",
	"docs/spec/messages.md":      "mistakes.html",
	"docs/spec/playing.md":       "guides/playing.html",
	"docs/making-instruments.md": "guides/making-instruments.html",
	"docs/packages.md":           "guides/packages.html",
	"docs/expert-sound.md":       "guides/expert-sound.html",
	"docs/deep-check.md":         "guides/deep-check.html",
	"editors/vscode/README.md":   "guides/vs-code.html",
	"examples/README.md":         "examples.html",
}

// page is one page of the website.
type page struct {
	URL   string // from the folder of the website
	Title string
	About string // one sentence, for search engines
	Nav   string // the part of the website that it belongs to
	Kind  string // a class for its layout
	Body  template.HTML
	Aside template.HTML // beside the text
}

// Base leads from this page to the folder of the website.
func (p *page) Base() string {
	if p.URL == "404.html" {
		return "/musica/"
	}
	return strings.Repeat("../", strings.Count(p.URL, "/"))
}

// found is something that people can search for.
type found struct {
	Title string `json:"t"`
	URL   string `json:"u"`
	Kind  string `json:"k"`
	More  string `json:"m,omitempty"`
}

type site struct {
	root     string
	pages    []*page
	files    map[string][]byte // all other files
	index    []found
	wishes   wishes
	chapters []chapter
	icons    map[string]string
}

func build(root string) (*site, error) {
	s := &site{root: root, files: map[string][]byte{}}
	var err error
	if s.wishes, err = readWishes(root); err != nil {
		return nil, err
	}
	for _, step := range []func() error{s.readIcons, s.readChapters, s.home, s.documents, s.learn, s.words, s.examples, s.mistakes, s.guides, s.editor, s.lost, s.assets} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	b, err := json.Marshal(s.index)
	if err != nil {
		return nil, err
	}
	s.files["search.js"] = []byte("window.musicaIndex = " + string(b) + ";\n")
	return s, nil
}

func (s *site) read(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(name)))
	return strings.ReplaceAll(string(b), "\r\n", "\n"), err
}

func (s *site) add(p *page) { s.pages = append(s.pages, p) }

func (s *site) find(title, url, kind, more string) {
	more, _, _ = strings.Cut(strings.ReplaceAll(more, "`", ""), ". ") // the first sentence is enough
	s.index = append(s.index, found{title, url, kind, strings.TrimSuffix(more, ".")})
}

// resolve turns a link in a document into a link on a page.
func (s *site) resolve(from, to string, p *page) (string, error) {
	if after, ok := strings.CutPrefix(to, home+"/blob/main/"); ok {
		from, to = "README.md", after
	}
	if strings.Contains(to, ":") {
		return to, nil
	}
	file, anchor, _ := strings.Cut(to, "#")
	target := from
	if file != "" {
		target = path.Join(path.Dir(from), file)
	}
	if target == "docs/tutorial.md" && anchor != "" {
		for _, c := range s.chapters {
			if c.anchor == anchor {
				return p.Base() + c.url(), nil
			}
		}
	}
	url := documents[target]
	if name, ok := strings.CutPrefix(target, "examples/"); ok && strings.HasSuffix(name, ".muse") && !strings.Contains(name, "/") {
		url = "examples/" + strings.TrimSuffix(name, ".muse") + ".html"
	}
	if target == "README.md" && anchor != "" {
		url = "" // the front page is not the README
	}
	if url == "" {
		info, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(target)))
		if err != nil {
			return "", fmt.Errorf("the link %s leads nowhere", to)
		}
		url = home + "/blob/main/" + target
		if info.IsDir() {
			url = home + "/tree/main/" + target
		}
	} else {
		url = p.Base() + url
	}
	if anchor != "" {
		url += "#" + anchor
	}
	return url, nil
}

// picture copies a picture of a document. An SVG picture becomes a part of the page, so that it
// follows its colours.
func (s *site) picture(name string, p *page) (string, error) {
	b, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(name, ".svg") {
		return "inside:" + name, nil
	}
	to := "pictures/" + path.Base(name)
	s.files[to] = b
	return p.Base() + to, nil
}

var insidePicture = regexp.MustCompile(`<p><img src="inside:([^"]+)" alt="([^"]*)"></p>`)

// document is a page that is a whole document. It gives its headings.
func (s *site) document(from string, p *page) ([]heading, error) {
	text, err := s.read(from)
	if err != nil {
		return nil, err
	}
	body, headings, err := s.render(from, text, p)
	if err != nil {
		return nil, err
	}
	var problem error
	body = insidePicture.ReplaceAllStringFunc(body, func(img string) string {
		m := insidePicture.FindStringSubmatch(img)
		svg, err := s.read(m[1])
		problem = errors.Join(problem, err)
		return `<figure class="drawing">` + regexp.MustCompile(`(?s)<style>.*?</style>\n?`).ReplaceAllString(svg, "") + "</figure>"
	})
	p.Body = template.HTML(withIcons(body))
	if len(headings) > 0 && headings[0].Level == 1 {
		p.Title = headings[0].Text
	}
	return headings, problem
}

// contents lists the headings of a long page.
func contents(headings []heading) template.HTML {
	var b strings.Builder
	n := 0
	for _, h := range headings {
		if h.Level == 2 {
			n++
			fmt.Fprintf(&b, "<li><a href=\"#%s\">%s</a></li>\n", h.ID, html.EscapeString(h.Text))
		}
	}
	if n < 3 {
		return ""
	}
	return template.HTML("<nav class=\"contents\" aria-label=\"On this page\"><h2>On this page</h2>\n<ul>\n" + b.String() + "</ul></nav>")
}

// assets are the files that stay as they are.
func (s *site) assets() error {
	for _, name := range []string{"musica-small.svg", "evening-song.png"} {
		b, err := os.ReadFile(filepath.Join(s.root, "docs", "images", name))
		if err != nil {
			return err
		}
		s.files["pictures/"+name] = b
	}
	folder := filepath.Join(s.root, "site")
	return filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(folder, name)
		if err != nil {
			return err
		}
		to := filepath.ToSlash(rel)
		if !slices.Contains([]string{".css", ".js", ".woff2", ".mp3", ".txt"}, path.Ext(to)) {
			return nil
		}
		s.files[to], err = os.ReadFile(name)
		return err
	})
}

// write puts the website into a folder. Files of an older website in it are removed first.
func (s *site) write(to string) error {
	const mark = ".musica-site"
	if old, err := os.ReadDir(to); err == nil && len(old) > 0 {
		if _, err := os.Stat(filepath.Join(to, mark)); err != nil {
			return fmt.Errorf("the folder %s has other files in it. Choose another one", to)
		}
		if err := os.RemoveAll(to); err != nil {
			return err
		}
	}
	frame, err := template.New("frame.html").Funcs(tools).ParseFiles(filepath.Join(s.root, "site", "frame.html"))
	if err != nil {
		return err
	}
	save := func(name string, content []byte) error {
		name = filepath.Join(to, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		return os.WriteFile(name, content, 0o644)
	}
	if err := save(mark, nil); err != nil {
		return err
	}
	for name, content := range s.files {
		if err := save(name, content); err != nil {
			return err
		}
	}
	for _, p := range s.pages {
		var b strings.Builder
		sprite, err := s.sprite(string(p.Body))
		if err != nil {
			return fmt.Errorf("%s: %w", p.URL, err)
		}
		if err := frame.Execute(&b, map[string]any{"Page": p, "Sprite": sprite, "Base": p.Base(), "Address": address, "Project": home, "Parts": parts}); err != nil {
			return err
		}
		if err := save(p.URL, []byte(b.String())); err != nil {
			return err
		}
	}
	return nil
}

// parts is the menu.
var parts = []struct{ Name, URL string }{
	{"Try it", "editor.html"}, {"Install", "install.html"}, {"How it works", "how-it-works.html"}, {"Learn", "learn.html"}, {"Words", "words.html"},
	{"Examples", "examples.html"}, {"Mistakes", "mistakes.html"}, {"Guides", "guides.html"},
}
