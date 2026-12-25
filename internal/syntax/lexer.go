package syntax

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/source"
)

// Kind is the kind of a token.
type Kind int

const (
	EOF     Kind = iota
	NewLine      // the end of a line
	Word         // measure, vi, D5, quarter.
	Prefix       // vi. before notes; the text has no dot
	Number       // 2, 0.5
	Percent      // 80%
	String       // the text has no quotes
	Sign         // { } ( ) , / = + -
	Comment      // from // to the end of the line
	Bad          // reported already
)

// Token is a piece of the text.
type Token struct {
	Kind Kind
	Text string
	Span source.Span
	// Space is true if a space comes before it on the same line.
	Space bool
}

// Is reports whether the token is this word or sign.
func (t Token) Is(text string) bool { return (t.Kind == Word || t.Kind == Sign) && t.Text == text }

var lengthForm = regexp.MustCompile(`^(whole|half|quarter|eighth|sixteenth|thirtysecond|[whqest])(\.*)$`)

// Lex splits a file into tokens, comments included. Mistakes are reported to diags.
func Lex(f *source.File, diags *diag.List) []Token {
	var out []Token
	text, space := f.Text, false
	bad := func(start, end int, code, message, help string) {
		diags.Add(diag.Diagnostic{Code: code, File: f, Span: source.Span{Start: start, End: end}, Message: message, Help: help})
	}
	// Also inside texts and comments, so that nothing in a file can control the terminal.
	if i := source.FirstHidden(text); i >= 0 {
		bad(i, i+1, "E104", "There is a hidden or damaged sign here.", "Write this line again.")
	}
	for i := 0; i < len(text); {
		start := i
		r, size := utf8.DecodeRuneInString(text[i:])
		emit := func(k Kind, end int, s string) {
			out = append(out, Token{k, s, source.Span{Start: start, End: end}, space})
			i, space = end, false
		}
		switch {
		case r == '\n':
			emit(NewLine, i+1, "\n")
		case r == ' ' || r == '\t' || r == '\r' || r == '\u00a0':
			i += size
			space = true
		case strings.HasPrefix(text[i:], "//"):
			end := endOfLine(text, i)
			emit(Comment, end, strings.TrimRight(text[i:end], " \t\r"))
		case r == '"':
			line := endOfLine(text, i)
			if n := strings.IndexByte(text[i+1:line], '"'); n >= 0 {
				emit(String, i+n+2, text[i+1:i+1+n])
				break
			}
			bad(i, line, "E103", "This text has no closing quote.", quoteHelp(text[i+1:line]))
			emit(Bad, line, text[i:line])
		case r >= '0' && r <= '9':
			end := i
			for end < len(text) && text[end] >= '0' && text[end] <= '9' {
				end++
			}
			if end+1 < len(text) && text[end] == '.' && text[end+1] >= '0' && text[end+1] <= '9' {
				for end++; end < len(text) && text[end] >= '0' && text[end] <= '9'; end++ {
				}
			}
			if end < len(text) && text[end] == '%' {
				emit(Percent, end+1, text[i:end])
			} else {
				emit(Number, end, text[i:end])
			}
		case unicode.IsLetter(r):
			end := i
			for end < len(text) {
				c, n := utf8.DecodeRuneInString(text[end:])
				if !unicode.IsLetter(c) && !unicode.IsDigit(c) && !unicode.IsMark(c) && c != '_' && c != '#' {
					break
				}
				end += n
			}
			word := text[i:end]
			dots := end
			for dots < len(text) && text[dots] == '.' {
				dots++
			}
			next, _ := utf8.DecodeRuneInString(text[dots:])
			joined := dots == end+1 && (unicode.IsLetter(next) || next == '"' || next == '{')
			switch {
			case dots > end && lengthForm.MatchString(word) && !joined:
				emit(Word, dots, text[i:dots])
			case dots == end+1:
				emit(Prefix, dots, word)
			default:
				emit(Word, end, word)
			}
		case strings.ContainsRune("{}(),/=+-", r):
			emit(Sign, i+1, string(r))
		case source.Hidden(r) || r == utf8.RuneError && size == 1:
			emit(Bad, i+size, "") // reported above
		default:
			help := map[rune]string{
				'|': "Give each measure its own { }.",
				';': "Leave it out. A space or a new line is enough.",
				':': "Leave it out. A space is enough.",
				'[': "Write chord C4 E4 G4 for notes together.",
				'“': `Use plain quotes: "text"`, '”': `Use plain quotes: "text"`,
				'♯': "Write # for sharp: F#4", '♭': "Write b for flat: Bb4",
			}[r]
			if help == "" {
				help = "Leave it out."
			}
			line := strings.LastIndexByte(text[:i], '\n') + 1
			// The same sign again on this line is the same mistake.
			if strings.HasPrefix(text[i:], ":=") {
				diags.Add(diag.Diagnostic{
					Code: "E104", File: f, Span: source.Span{Start: i, End: i + 2}, Message: "Musica does not use the sign :=.", Help: "Write = alone.",
					Fix: &diag.Fix{Title: "Change to =", Span: source.Span{Start: i, End: i + 2}, Text: "=", Best: true},
				})
			} else if name := out; r == '.' && len(name) > 0 && name[len(name)-1].Kind == Word && space {
				last := name[len(name)-1]
				diags.Add(diag.Diagnostic{
					Code: "E104", File: f, Span: source.Span{Start: i, End: i + 1}, Message: "This dot stands alone.", Help: "Write it right after the word: " + last.Text + ".",
					Fix: &diag.Fix{Title: "Remove the space", Span: source.Span{Start: last.Span.End, End: i}, Best: true},
				})
			} else if r == '”' && signSeen(out, '“', line) {
				// the end of the text that was reported
			} else if !signSeen(out, r, line) {
				d := diag.Diagnostic{Code: "E104", File: f, Span: source.Span{Start: i, End: i + size}, Message: "Musica does not use the sign " + string(r) + ".", Help: help}
				if plain := map[rune]string{'♯': "#", '♭': "b"}[r]; plain != "" {
					d.Fix = &diag.Fix{Title: "Change to " + plain, Span: d.Span, Text: plain, Best: true}
				}
				if n := strings.IndexRune(text[i:endOfLine(text, i)], '”'); r == '“' && n > 0 {
					d.Fix = &diag.Fix{Title: "Use plain quotes", Span: source.Span{Start: i, End: i + n + len("”")}, Text: `"` + text[i+size:i+n] + `"`, Best: true}
				}
				diags.Add(d)
			}
			emit(Bad, i+size, string(r))
		}
	}
	return append(out, Token{Kind: EOF, Span: source.Span{Start: len(text), End: len(text)}})
}

// signSeen reports whether a wrong sign was already found after an offset.
func signSeen(toks []Token, sign rune, after int) bool {
	for i := len(toks) - 1; i >= 0 && toks[i].Span.Start >= after; i-- {
		if toks[i].Kind == Bad && toks[i].Text == string(sign) {
			return true
		}
	}
	return false
}

func endOfLine(text string, i int) int {
	if n := strings.IndexByte(text[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(text)
}

func quoteHelp(rest string) string {
	if f := strings.Fields(rest); len(f) > 0 {
		return `Write "` + f[0] + `".`
	}
	return `Add " at the end of the text.`
}
