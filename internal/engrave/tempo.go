package engrave

import (
	"regexp"
	"strconv"
)

// Verovio writes a space between the note of a tempo and its dot. In the handwritten font the
// space is so wide that the dot seems to belong to the number: "♩   .= 50".
var (
	tempo     = regexp.MustCompile(`class="tempo">.*?</g></g></g>`)
	wideSpace = regexp.MustCompile(`<use href="#0020-[^"]*" transform="translate\((-?\d+), [^/]*/>(<use href="#ECB7-[^"]*" transform="translate\()(-?\d+),`)
	moved     = regexp.MustCompile(`translate\((-?\d+),`)
	spaceText = regexp.MustCompile(`([\x{ECA0}-\x{ECB7}]) +(\x{ECB7})`)
)

// closeDots puts the dots of a tempo beside its note, and what follows them too.
func closeDots(svg string) string {
	svg = spaceText.ReplaceAllString(svg, "$1$2") // where letters stayed text
	return replace(tempo, svg, func(m []string) string {
		mark := m[0]
		for {
			at := wideSpace.FindStringSubmatchIndex(mark)
			if at == nil {
				return mark
			}
			space, _ := strconv.Atoi(mark[at[2]:at[3]])
			dot, _ := strconv.Atoi(mark[at[6]:at[7]])
			mark = mark[:at[0]] + mark[at[4]:] // without the space
			mark = replace(moved, mark, func(m []string) string {
				x, _ := strconv.Atoi(m[1])
				if x > space {
					x -= dot - space
				}
				return "translate(" + strconv.Itoa(x) + ","
			})
		}
	})
}
