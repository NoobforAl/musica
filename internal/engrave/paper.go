package engrave

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Colours of a page written by hand. The page to print and the extension use the same.
const (
	handInk   = "#1b2440"
	handPaper = "#fbf5e6"
)

var (
	outer = regexp.MustCompile(`<svg viewBox="0 0 (\d+) (\d+)"`)
	inner = regexp.MustCompile(`(<svg class="definition-scale"[^>]*?)color="black"([^>]*? viewBox="0 0 (\d+) )\d+"`)
)

// Papers are the pages as pictures that need nothing else: whole A4 sheets with their paper
// and ink. A sheet is only higher than A4 if the players do not fit on one.
func (s *Score) Papers() []string {
	ink, paper := "black", "white"
	if s.Hand {
		ink, paper = handInk, handPaper
	}
	var out []string
	for _, p := range s.Pages {
		m := outer.FindStringSubmatch(p)
		if m == nil {
			out = append(out, p) // not a picture from Verovio
			continue
		}
		width, _ := strconv.Atoi(m[1])
		height, _ := strconv.Atoi(m[2])
		height = max(height, (width*297+105)/210)
		tall := (height*210 + width/2) / width
		p = strings.Replace(p, m[0], fmt.Sprintf(`<svg width="210mm" height="%dmm" viewBox="0 0 %d %d"`, tall, width, height), 1)
		// The picture inside counts in tenths of the outer one.
		p = inner.ReplaceAllString(p, fmt.Sprintf(`<rect width="100%%" height="100%%" fill="%s" style="stroke:none"/>${1}color="%s" fill="%s"${2}%d"`, paper, ink, ink, height*10))
		out = append(out, strings.ReplaceAll(p, `color="black"`, `color="`+ink+`"`))
	}
	return out
}
