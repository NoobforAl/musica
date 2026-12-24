package engrave

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCloseDots(t *testing.T) {
	use := func(sign, x string) string {
		return `<use href="#` + sign + `-a" transform="translate(` + x + `, 999) scale(0.72, 0.72)"/>`
	}
	mark := func(parts ...string) string {
		return `<g id="t" class="tempo"><g><g class="text">` + strings.Join(parts, "") + `</g></g></g>`
	}
	after := use("0020", "50") + use("ECB7", "900") // not part of a tempo
	for _, c := range []struct{ name, in, want string }{
		{"one dot", mark(use("text-1", "4000"), use("ECA5", "3000"), use("0020", "3200"), use("ECB7", "3600")),
			mark(use("text-1", "3600"), use("ECA5", "3000"), use("ECB7", "3200"))},
		{"two dots", mark(use("text-1", "4500"), use("ECA5", "3000"), use("0020", "3200"), use("ECB7", "3600"), use("0020", "3700"), use("ECB7", "4100")),
			mark(use("text-1", "3700"), use("ECA5", "3000"), use("ECB7", "3200"), use("ECB7", "3300"))},
		{"no dot", mark(use("text-1", "4000"), use("ECA5", "3000")), mark(use("text-1", "4000"), use("ECA5", "3000"))},
		{"text", "\uECA5 \uECB7 = 50", "\uECA5\uECB7 = 50"},
	} {
		if got := closeDots(c.in + after); got != c.want+after {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want+after)
		}
	}
}

// The same with the real program, whose pictures may change with a new version.
func TestDottedTempo(t *testing.T) {
	needVerovio(t)
	p := piece(t, `use Soprano as so
composition "Calm" {
  tempo quarter. = 50
  meter 6/8
  measure { so. C5 half. }
}`)
	s, err := Draw(context.Background(), p, Options{Hand: true})
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`#ECA5-[^>]*?translate\((\d+),[^>]*><use href="#ECB7-[^>]*?translate\((\d+),`).FindStringSubmatch(s.Pages[0])
	if m == nil {
		t.Fatal("no dot directly after the note of the tempo")
	}
	note, _ := strconv.Atoi(m[1])
	if dot, _ := strconv.Atoi(m[2]); dot-note > 320 {
		t.Errorf("the dot is %d units from its note", dot-note)
	}
}
