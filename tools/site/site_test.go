package main

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"musicalang/docs"
	"musicalang/internal/studio"
	"musicalang/internal/web"
)

const root = "../.."

func whole(t *testing.T) (*site, map[string]string) {
	t.Helper()
	s, err := build(root)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "site")
	if err := s.write(to); err != nil {
		t.Fatal(err)
	}
	if err := s.write(to); err != nil {
		t.Error("the website cannot be made again:", err)
	}
	pages := map[string]string{}
	for _, p := range s.pages {
		b, err := os.ReadFile(filepath.Join(to, filepath.FromSlash(p.URL)))
		if err != nil {
			t.Fatal(err)
		}
		if pages[p.URL] != "" {
			t.Errorf("there are two pages %s", p.URL)
		}
		pages[p.URL] = string(b)
	}
	return s, pages
}

// Every link inside the website leads somewhere, and nothing is loaded from other places.
func TestLinks(t *testing.T) {
	s, pages := whole(t)
	names := regexp.MustCompile(`\sid="([^"]*)"`)
	known := map[string]map[string]bool{}
	for url, text := range pages {
		known[url] = map[string]bool{"": true}
		for _, m := range names.FindAllStringSubmatch(text, -1) {
			if known[url][m[1]] {
				t.Errorf("%s has two places called %s", url, m[1])
			}
			known[url][m[1]] = true
		}
	}
	check := func(url, to string) {
		if strings.HasPrefix(to, "https://") {
			return
		}
		file, anchor, _ := strings.Cut(to, "#")
		target := url
		if file != "" {
			target = path.Join(path.Dir(url), file)
		}
		if after, ok := strings.CutPrefix(file, "/musica/"); ok {
			target = after
		}
		if id, ok := strings.CutPrefix(anchor, "example="); ok && target == "editor.html" {
			if !strings.Contains(pages[target], `{"id":"`+id+`"`) {
				t.Errorf("%s: the editor has no example %s", url, id)
			}
			return
		}
		if _, ok := s.files[target]; !ok && !known[target][anchor] {
			t.Errorf("%s: the link %s leads nowhere", url, to)
		}
	}
	links := regexp.MustCompile(`<(\w+)[^>]*?\s(?:href|src)="([^"]*)"`)
	for url, text := range pages {
		for _, m := range links.FindAllStringSubmatch(text, -1) {
			to := html.UnescapeString(m[2])
			if m[1] != "a" && strings.Contains(to, "//") {
				t.Errorf("%s loads %s", url, to)
			}
			check(url, to)
		}
		if strings.Contains(text, "`") && !strings.Contains(text, "<pre") {
			t.Errorf("%s shows a sign of Markdown", url)
		}
	}
	for _, f := range s.index {
		check("index.html", f.URL)
	}
}

// Each word and each message has its place.
func TestComplete(t *testing.T) {
	_, pages := whole(t)
	for _, e := range docs.Entries() {
		if !strings.Contains(pages["words.html"], `<article class="entry" id="`+wordID(e)+`"`) {
			t.Error("no place for the word", wordID(e))
		}
	}
	for _, c := range docs.Codes() {
		if regexp.MustCompile(`^[A-Z]\d{3}$`).MatchString(c[0]) && !strings.Contains(pages["mistakes.html"], `<article class="entry" id="`+c[0]+`"`) {
			t.Error("no place for the message", c[0])
		}
	}
}

// The music in the new documents has no mistakes. Tests in docs read the others.
func TestPieces(t *testing.T) {
	for _, name := range []string{"install.md", "how-it-works.md"} {
		b, err := os.ReadFile(filepath.Join(root, "docs", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "```musica\n")[1:] {
			text, _, _ := strings.Cut(x, "```")
			if c := studio.Compile("song.muse", text, nil); len(c.Diags.Sorted()) > 0 {
				t.Errorf("%s: %s", name, c.Diags.Sorted()[0].Message)
			}
		}
	}
}

// Every example also works in the browser, where there is no disk.
func TestEditor(t *testing.T) {
	_, pages := whole(t)
	m := regexp.MustCompile(`(?s)id="examples">(.*?)</script>`).FindStringSubmatch(pages["editor.html"])
	var all []starter
	if m == nil || json.Unmarshal([]byte(m[1]), &all) != nil || len(all) < 21 {
		t.Fatal("the editor has no examples")
	}
	for _, e := range all {
		p := web.New(web.Wish{Files: e.Files, Name: e.ID + ".muse"})
		if p.Mistakes || p.Problem != "" || len(p.Sheets) == 0 || len(p.Notes) == 0 {
			t.Errorf("%s does not work in the browser: %s", e.ID, p.Problem)
		}
	}
}

// What is marked while it sounds is there: in the text and on the paper.
func TestSounding(t *testing.T) {
	s, pages := whole(t)
	data := regexp.MustCompile(`(?s)<script type="application/json">(.*?)</script>`)
	for _, p := range s.wishes.Piece {
		url := "examples/" + p.ID + ".html"
		if p.ID == "canon" {
			url = "index.html"
		}
		m := data.FindStringSubmatch(pages[url])
		if m == nil {
			t.Errorf("%s has no music", url)
			continue
		}
		for _, n := range regexp.MustCompile(`"from":(\d+),"to":\d+(?:,"paper":\["([^"]*)")?`).FindAllStringSubmatch(m[1], -1) {
			if !strings.Contains(pages[url], `data-at="`+n[1]+`"`) {
				t.Errorf("%s: nothing stands at %s", url, n[1])
			}
			if n[2] == "" || !strings.Contains(pages[url], ` id="`+n[2]+`"`) {
				t.Errorf("%s: the note at %s is not on the paper", url, n[1])
			}
		}
	}
}

// On the front page, each note also presses keys of the piano.
func TestKeys(t *testing.T) {
	_, pages := whole(t)
	text := pages["index.html"]
	notes := strings.Count(text, `"from":`)
	keys := regexp.MustCompile(`"keys":\[([\d,]+)\]`).FindAllStringSubmatch(text, -1)
	if notes == 0 || len(keys) != notes {
		t.Errorf("%d notes, and %d of them press keys", notes, len(keys))
	}
	for _, m := range keys {
		for key := range strings.SplitSeq(m[1], ",") {
			if !strings.Contains(text, `data-key="`+key+`"`) {
				t.Errorf("the piano has no key %s", key)
			}
		}
	}
	if n := strings.Count(text, `class="white"`); n != 52 || strings.Count(text, `class="black"`) != 36 {
		t.Errorf("%d white keys", n)
	}
}

// Every part of a page with a list, and every row of a list, has an icon.
func TestIcons(t *testing.T) {
	_, pages := whole(t)
	titles := regexp.MustCompile(`<h2 id="group-[^"]*">(.{4})|(?s)<ol class="rows.*?</ol>|<ul class="rows.*?</ul>`)
	for _, url := range []string{"words.html", "mistakes.html", "learn.html", "examples.html", "guides.html"} {
		found := titles.FindAllStringSubmatch(pages[url], -1)
		if len(found) == 0 {
			t.Errorf("%s has no list", url)
		}
		for _, m := range found {
			if m[1] != "" && m[1] != "<svg" || strings.Count(m[0], "<li>") != strings.Count(m[0], "<li><svg") {
				t.Errorf("%s: something has no icon in iconOf: %.80s", url, m[0])
			}
		}
	}
}

func TestOtherFolder(t *testing.T) {
	to := t.TempDir()
	mine := filepath.Join(to, "my-song.muse")
	if err := os.WriteFile(mine, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &site{root: root}
	if s.write(to) == nil {
		t.Error("it wrote into a folder of someone else")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("a file of someone else is gone")
	}
}

func TestCode(t *testing.T) {
	got := code("use Violin as vi\nvi. p <b> C4 half // a & b\n", nil, false)
	for _, want := range []string{`<span class="note">C4</span>`, `<span class="length">half</span>`, `<span class="loud">p</span>`, `&lt;b&gt;`, `<span class="comment">// a &amp; b</span>`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	tags := regexp.MustCompile(`<[^>]*>`)
	if text := html.UnescapeString(tags.ReplaceAllString(got, "")); text != "use Violin as vi\nvi. p <b> C4 half // a & b" {
		t.Errorf("the text changed: %q", text)
	}
}

// Text stands out 7 to 1, as the strictest rule for readable pages (WCAG AAA) asks, and not so
// much that it is hard on the eyes.
func TestContrast(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, "site", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	light := func(hex string) float64 {
		sum := 0.0
		for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
			n, err := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			c := float64(n) / 255
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			sum += weight * c
		}
		return sum
	}
	blocks := regexp.MustCompile(`(?s)color-scheme: (?:light|dark);(.*?)\}`).FindAllStringSubmatch(string(b), -1)
	if len(blocks) != 3 {
		t.Fatal(len(blocks), "sets of colours")
	}
	values := regexp.MustCompile(`--(\w+): #([0-9a-f]{6})`)
	var sets []map[string]string
	for _, block := range blocks {
		set := map[string]string{}
		for _, v := range values.FindAllStringSubmatch(block[1], -1) {
			set[v[1]] = v[2]
		}
		sets = append(sets, set)
	}
	if fmt.Sprint(sets[1]) != fmt.Sprint(sets[2]) {
		t.Error("the two dark sets are different")
	}
	lid := map[string]string{}
	for _, v := range values.FindAllStringSubmatch(string(b), 5) {
		lid[v[1]] = v[2]
	}
	for i, set := range sets {
		maps.Copy(set, lid)
		for _, pair := range []string{
			"text page", "quiet page", "link page", "text paper", "quiet paper", "link paper", "text shade", "link shade",
			"note paper", "length paper", "loud paper", "mark paper", "block paper", "set paper", "wrong paper", "sounds paper", "sounds glow",
			"lidtext lid", "lidgold lid", "gold page",
		} {
			ink, ground, _ := strings.Cut(pair, " ")
			a, b := light(set[ink]), light(set[ground])
			ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05)
			least := 7.0
			switch pair {
			case "sounds glow", "link shade":
				least = 4.5
			case "gold page": // only icons, and the words beside them say the same
				least = 3
			}
			if ratio < least || ratio > 15 {
				t.Errorf("set %d: %s stands out %.1f to 1", i, pair, ratio)
			}
		}
	}
}
