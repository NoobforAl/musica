package engrave

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/ir"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

func piece(t *testing.T, text string) *ir.Piece {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("song.muse", text), diags), nil, diags)
	if all := diags.Sorted(); len(all) > 0 {
		t.Fatal(all[0].Message)
	}
	return m.Pieces[0]
}

// needVerovio skips a test on computers where only the Go part was built.
func needVerovio(t *testing.T) {
	t.Helper()
	if os.Getenv("MUSICA_VEROVIO") != "" {
		return
	}
	path := "../../engine/build/release/verovio"
	for _, end := range []string{"", ".exe"} {
		if _, err := os.Stat(path + end); err == nil {
			t.Setenv("MUSICA_VEROVIO", path+end)
			return
		}
	}
	if _, err := engine.Program("verovio", "MUSICA_VEROVIO", ""); err != nil {
		t.Skip("verovio is not built")
	}
}

const song = `use Soprano as so
composition "Tom & <b>Jerry</b>" {
    meter 4/4
    measure 1 {
        so. C5 D5 half  E5
        sings "a<script>alert(1)</script> b c"
    }
    measure 2 { so.C5 whole tie }
    measure 3 { so.C5 whole }
}`

// Each note keeps its place in the text, so that a click can find it.
func TestDraw(t *testing.T) {
	needVerovio(t)
	s, err := Draw(context.Background(), piece(t, song), Options{Places: "song.muse"})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pages) != 1 {
		t.Fatal("pages:", len(s.Pages))
	}
	var found []string
	for _, m := range regexp.MustCompile(`id="m(\d+)-(\d+)-\d+-\d+" class="note"`).FindAllStringSubmatch(s.Pages[0], -1) {
		found = append(found, m[1]+"-"+m[2])
	}
	if len(found) != 5 {
		t.Errorf("notes with a place: %v\n%.3000s", found, s.Pages[0])
	}
	if strings.Contains(s.Pages[0], "<script") || strings.Contains(s.Page(), "<b>") {
		t.Error("text from the piece became part of the page")
	}
	d := xml.NewDecoder(strings.NewReader(s.Pages[0]))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if out := os.Getenv("MUSICA_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(s.Pages[0]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A website gets one picture without the title.
func TestWeb(t *testing.T) {
	needVerovio(t)
	for _, web := range []int{900, OneLine} {
		s, err := Draw(context.Background(), piece(t, song), Options{Web: web})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Pages) != 1 || strings.Contains(s.Pages[0], "Jerry") || strings.Count(s.Pages[0], `class="measure"`) != 3 {
			t.Errorf("%d: %d pages", web, len(s.Pages))
		}
	}
}

func TestStops(t *testing.T) {
	needVerovio(t)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Draw(ctx, piece(t, song), Options{}); err == nil {
		t.Error("a drawing that nobody waits for went on")
	}
}

func TestByHand(t *testing.T) {
	needVerovio(t)
	hand := func(text string) string {
		s, err := Draw(context.Background(), piece(t, text), Options{Places: "song.muse", Hand: true})
		if err != nil {
			t.Fatal(err)
		}
		return s.Pages[0]
	}
	page := hand(song)
	if page != hand(song) {
		t.Error("the page looks different each time")
	}
	if n := len(regexp.MustCompile(`id="m\d+-\d+-\d+-\d+" class="note"`).FindAllString(page, -1)); n != 5 {
		t.Errorf("%d notes with a place", n)
	}
	if strings.Contains(page, "<text") || !strings.Contains(page, " rotate(") || !strings.Contains(page, `d="M`) || strings.Contains(page, `stroke-width="18"`) && !strings.Contains(page, "stroke-linecap") {
		t.Error("the page is not written by hand")
	}
	// The font has no Persian letters, so they stay text.
	if page := hand(strings.Replace(song, "Tom", "شب", 1)); !strings.Contains(page, "شب") {
		t.Error("letters are missing")
	}
}

// A page looks like a printed one: several measures on a line, and nothing is cut off.
func TestPages(t *testing.T) {
	needVerovio(t)
	many := func(players, measures int, notes string) *ir.Piece {
		var b strings.Builder
		for i := range players {
			fmt.Fprintf(&b, "use Violin as v%d\n", i+1)
		}
		b.WriteString("composition Many {\n")
		for m := range measures {
			fmt.Fprintf(&b, "    measure %d {\n", m+1)
			for i := range players {
				fmt.Fprintf(&b, "        v%d. %s\n", i+1, notes)
			}
			b.WriteString("    }\n")
		}
		return piece(t, b.String()+"}\n")
	}
	busy := strings.Repeat("C#5 D#5 E5 F#5 ", 8) + "each thirtysecond"
	for _, c := range []struct {
		name    string
		p       *ir.Piece
		sheets  bool // whole A4 pages
		players int
	}{
		{"small", many(2, 30, "C5 D5 E5 F5"), true, 2},
		{"busy", many(1, 12, busy), true, 1},
		{"large", many(9, 20, "C5 D5 E5 F5"), true, 9},
		{"too large for a sheet", many(30, 4, "C5 D5 E5 F5"), false, 30},
	} {
		s, err := Draw(context.Background(), c.p, Options{})
		if err != nil {
			t.Fatal(c.name, err)
		}
		if n := lonely(s.Pages); n > 0 {
			t.Error(c.name, "has", n, "lines with one measure, or pages with one line")
		}
		for _, page := range s.Pages {
			if tooHigh(page) == c.sheets {
				t.Error(c.name, "has a page of", outer.FindString(page))
			}
		}
	}
	if n := lonely([]string{`class="system" class="measure"`}); n != 0 {
		t.Error("a piece of one measure cannot have more on a line")
	}
}
