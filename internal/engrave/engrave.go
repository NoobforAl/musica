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
	"sort"
	"strconv"
	"strings"
	"time"

	"muselang/internal/engine"
	"muselang/internal/export/musicxml"
	"muselang/internal/ir"
)

// limit is how long a drawing may take. A page needs less than a second.
const limit = 2 * time.Minute

// Options says how to draw.
type Options struct {
	musicxml.Options
	Narrow bool // short lines, for a panel beside the text
	Sheets bool // with Narrow: the same lines, but on sheets with the shape of A4
	Hand   bool // as if someone wrote it on paper with a pen
}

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
	program, err := engine.Program("verovio", "MUSE_VEROVIO", "the program that draws sheet music")
	if err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "muse-score-")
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
	width, height := 2100*size, 2970*size
	if s.o.Narrow {
		width, height = width*0.62, 60000
		if s.o.Sheets {
			height = width * 297 / 210
		}
	}
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()
	data := filepath.Join(filepath.Dir(program), "verovio-data")
	args := []string{
		"--resource-path", data,
		"--input-from", "musicxml", "--all-pages", "--xml-id-seed", "1",
		"--page-width", strconv.Itoa(int(width)), "--page-height", strconv.Itoa(int(height)),
		"--adjust-page-height", "--footer", "none", "--svg-view-box", "--svg-remove-xlink", "--svg-format-raw",
		"--log-level", "error", "--outfile", filepath.Join(folder, "page.svg"),
	}
	if s.Hand {
		fonts := filepath.Join(data, "hand")
		args = append(args, "--font-add-music", filepath.Join(fonts, "Petaluma.otf"), "--font", "Petaluma",
			"--font-add-text", filepath.Join(fonts, "PetalumaScript.otf"), "--font-text", "Petaluma Script")
		if western(s.xml) { // letters become shapes, so the reader needs no font
			args = append(args, "--svg-text-as-paths")
		}
	}
	cmd := exec.CommandContext(ctx, program, append(args, in)...)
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
		text := string(page)
		if s.Hand {
			text = byHand(text)
		}
		s.Pages = append(s.Pages, text)
	}
	return &s.Score, nil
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
