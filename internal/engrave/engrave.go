// Package engrave draws sheet music. Verovio does the drawing. It is a separate program, so
// its licence (LGPL) stays apart from ours.
package engrave

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"musicalang/internal/engine"
	"musicalang/internal/export/musicxml"
	"musicalang/internal/ir"
)

// limit is how long a drawing may take. A page needs less than a second.
const limit = 2 * time.Minute

// Options says how to draw.
type Options struct {
	musicxml.Options
	Hand bool // as if someone wrote it on paper with a pen
	// For a website: one picture this wide, in tenths of a millimetre, without the title and as
	// high as the music. 0 is a page to print, and OneLine as wide as the music needs.
	Web int
}

// OneLine draws everything on one line, for a short example on a website.
const OneLine = -1

// Score is a drawn piece.
type Score struct {
	Title string
	Pages []string // SVG pictures
	Notes []string // what sheet music shows in another way
	Hand  bool
}

// Sheet is a piece that is ready to be drawn. Drawing it can happen beside other work.
type Sheet struct {
	Score
	o       Options
	players int
	xml     []byte
}

// Draw draws a piece.
func Draw(ctx context.Context, p *ir.Piece, o Options) (*Score, error) {
	s, err := Prepare(p, o)
	if err != nil {
		return nil, err
	}
	return s.Draw(ctx)
}

// Prepare writes the notation of a piece.
func Prepare(p *ir.Piece, o Options) (*Sheet, error) {
	s := &Sheet{o: o, players: len(p.Players)}
	s.Title, s.Hand = strings.Trim(p.Name, `"`), o.Hand
	var b bytes.Buffer
	var err error
	s.Notes, err = musicxml.Write(&b, p, o.Options)
	s.xml = b.Bytes()
	return s, err
}

// Draw makes the pages.
func (s *Sheet) Draw(ctx context.Context) (*Score, error) {
	program, err := engine.Program("verovio", "MUSICA_VEROVIO", "the program that draws sheet music")
	if err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "musica-score-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(folder) }()
	in := filepath.Join(folder, "score.musicxml")
	if err := os.WriteFile(in, s.xml, 0o600); err != nil {
		return nil, err
	}

	// The page is A4 in tenths of a millimetre. A larger page with the same size on paper makes
	// the music smaller, so that a full score fits.
	size := 1.0
	switch {
	case len(s.o.Only) > 0 && len(s.o.Only) < 5 || s.players < 5:
	case s.players < 9:
		size = 1.25
	default:
		size = 1.5
	}
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()
	data := filepath.Join(filepath.Dir(program), "verovio-data")
	args := []string{
		"--resource-path", data,
		"--input-from", "musicxml", "--all-pages", "--xml-id-seed", "1",
		"--breaks-no-widow", "--footer", "none", "--svg-view-box", "--svg-remove-xlink", "--svg-format-raw",
		"--log-level", "error",
	}
	if s.o.Hands { // tablature belongs close to its notes
		args = append(args, "--justification-brace-group", "0", "--spacing-brace-group", "6")
	}
	if s.o.Web != 0 {
		args = append(args, "--header", "none", "--adjust-page-height", "--page-height", "60000",
			"--page-margin-left", "20", "--page-margin-right", "20", "--page-margin-top", "20", "--page-margin-bottom", "20")
		if s.o.Web == OneLine {
			args = append(args, "--breaks", "none", "--adjust-page-width")
		} else {
			args = append(args, "--page-width", strconv.Itoa(s.o.Web))
		}
		args = append(args, "--outfile", filepath.Join(folder, "page.svg"), in)
		s.Pages, err = run(ctx, program, args, folder)
		return &s.Score, err
	}
	if s.Hand {
		fonts := filepath.Join(data, "hand")
		args = append(args, "--font-add-music", filepath.Join(fonts, "Petaluma.otf"), "--font", "Petaluma",
			"--font-add-text", filepath.Join(fonts, "PetalumaScript.otf"), "--font-text", "Petaluma Script")
		if western(s.xml) { // letters become shapes, so the reader needs no font
			args = append(args, "--svg-text-as-paths")
		}
	}
	// Real scores have several measures on a line and more than one line on a page. If these do
	// not fit, the music is drawn smaller, and the best of a few tries is taken.
	draw := func(size float64, height string) ([]string, error) {
		out, err := os.MkdirTemp(folder, "pages-")
		if err != nil {
			return nil, err
		}
		return run(ctx, program, slices.Concat(args, []string{
			"--page-width", strconv.Itoa(int(2100 * size)), "--page-height", strconv.Itoa(int(2970 * size)),
			height, "--outfile", filepath.Join(out, "page.svg"), in,
		}), out)
	}
	var pages []string
	best, chosen := -1, size
	for range 5 {
		drawn, err := draw(size, "--adjust-page-height")
		if err != nil {
			return nil, err
		}
		if n := lonely(drawn); best < 0 || n < best {
			pages, best, chosen = drawn, n, size
		}
		if size *= 1.12; best == 0 || size > smallest {
			break
		}
	}
	// Then the lines are spread over the whole page. Verovio cannot do this and make a page
	// higher, so pages with more players than fit on a sheet stay as they are.
	if !slices.ContainsFunc(pages, tooHigh) {
		if pages, err = draw(chosen, "--justify-vertically"); err != nil {
			return nil, err
		}
	}
	for _, page := range pages {
		if s.Hand {
			page = byHand(page)
		}
		s.Pages = append(s.Pages, page)
	}
	return &s.Score, nil
}

// smallest is how many times smaller than normal the music may become. A staff is then 4.2 mm
// high, as in small printed scores.
const smallest = 1.7

// tooHigh reports whether a page is higher than A4.
func tooHigh(page string) bool {
	m := outer.FindStringSubmatch(page)
	if m == nil {
		return false
	}
	width, _ := strconv.Atoi(m[1])
	height, _ := strconv.Atoi(m[2])
	return height*210 > width*297+width
}

// lonely counts lines with only one measure, and full pages with only one line.
func lonely(pages []string) (n int) {
	measures := 0
	for i, page := range pages {
		lines := strings.Split(page, `class="system"`)[1:]
		if len(lines) == 1 && i < len(pages)-1 {
			n++
		}
		for _, line := range lines {
			in := strings.Count(line, `class="measure"`)
			if measures += in; in == 1 {
				n++
			}
		}
	}
	if measures == 1 {
		return 0
	}
	return n
}

// run draws once and returns the pictures.
func run(ctx context.Context, program string, args []string, folder string) (pages []string, err error) {
	cmd := exec.CommandContext(ctx, program, args...)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("drawing the sheet music took too long, so it was stopped")
		}
		return nil, fmt.Errorf("the sheet music cannot be drawn: %w. %s", err, strings.TrimSpace(said.String()))
	}
	files, err := filepath.Glob(filepath.Join(folder, "page*.svg"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("the sheet music cannot be drawn. %s", strings.TrimSpace(said.String()))
	}
	sort.Strings(files) // page_001.svg, page_002.svg
	for _, f := range files {
		page, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		pages = append(pages, string(page))
	}
	return pages, nil
}

// western reports whether the handwritten font has every letter of a text. Others, such as
// Persian, would be missing from the page.
func western(text []byte) bool {
	for _, r := range string(text) {
		if r > 0xff && !strings.ContainsRune("–—‘’“”…‑‿", r) {
			return false
		}
	}
	return true
}

// Page is all pages in one file for a browser, which can also print it.
func (s *Score) Page() string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:">
<title>%s</title>
<style>
@page { size: A4; margin: 0 }
body { margin: 0; background: #ddd }
.page { width: 210mm; min-height: 296mm; margin: 8mm auto; background: white; box-shadow: 0 1mm 3mm #999 }
.page > svg { display: block; width: 100%%; height: auto }
.hand { background: %s; color: %s }
.hand svg { color: inherit; fill: currentColor }
.hand svg [color="black"] { color: inherit }
@media print {
	body { background: none }
	.page { margin: 0; box-shadow: none; break-after: page }
	.page:last-child { break-after: auto }
}
</style>
</head>
<body>
`, html.EscapeString(s.Title), handPaper, handInk)
	kind := "page"
	if s.Hand {
		kind += " hand"
	}
	for _, p := range s.Pages {
		if i := strings.Index(p, "<svg"); i > 0 {
			p = p[i:]
		}
		b.WriteString("<div class=\"" + kind + "\">" + strings.TrimSpace(p) + "</div>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}
