package timing

import "strings"

// ParseLength reads the length of a note, such as eighth, q or half with a dot.
func ParseLength(text string) (Rat, bool) {
	word := strings.TrimRight(text, ".")
	dots := len(text) - len(word)
	if dots > 4 || word == "" {
		return Rat{}, false
	}
	base := map[byte]int64{'w': 1, 'h': 2, 'q': 4, 'e': 8, 's': 16, 't': 32}[word[0]]
	return R(int64(2)<<dots-1, base<<dots), base > 0
}
