package main

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"

	"musicalang/internal/studio"
	"musicalang/internal/web"
)

// iconOf gives a title its icon from site/icons.svg.
var iconOf = map[string]string{
	// The menu
	"Try it": "pencil", "Install": "install", "How it works": "how", "Learn": "learn", "Words": "words",
	"Examples": "hear", "Mistakes": "mistake", "Guides": "guide",
	// Install
	"VS Code": "editor", "Windows": "window", "Linux": "terminal", "macOS": "laptop", "Your first sound": "play",
	"Better sounds": "hear", "Where your files are": "folder", "Check a download": "shield", "Remove it": "trash",
	// How it works
	"1. You write": "pencil", "2. Musica checks": "check", "3. You hear it, see it, and share it": "hear", "Good to know": "mistake",
	// Learn
	"Hear something": "hear", "Lengths": "metronome", "When something is wrong": "mistake", "Chords, loudness and how to play": "loud",
	"Two instruments": "violin", "Two hands, or two voices": "piano", "Say it once": "repeat", "Can a person play this?": "hand",
	"Pieces together": "notes", "Share it": "share", "Now your own piece": "pencil",
	// Words
	"Blocks": "braces", "Short names": "tag", "Values with a name": "equals", "About the piece": "page", "Lines in a measure": "staff",
	"Notes": "note", "Singing": "voice", "Loudness": "loud", "Pedal": "pedal", "How to play a note": "accent", "Patterns": "repeat",
	"Inside play": "play", "Credits": "person", "Making instruments": "violin", "Effects": "sliders", "Accepting a warning": "shield",
	// Mistakes
	"Reading the text": "text", "Names": "tag", "Values": "equals", "Measures and lengths": "metronome", "Players and lines": "people",
	"Guitar chords": "guitar", "Settings and repeats": "sliders", "Warnings about playing": "hand",
	// Examples
	"First song": "note", "Nocturne": "violin", "Main": "notes", "Parts": "people", "Own instruments": "violin", "Requiem": "people",
	"Guitar fingers": "guitar", "Bach invention": "piano", "Evening": "moon", "String quartet": "violin", "Blues band": "drum",
	"Rain": "rain", "Expert sound": "wave", "The stubborn E": "piano", "Own words": "words", "Hard nocturne": "piano",
	"Hard meters": "metronome", "Hard voices": "staff",
	// Guides
	"Musica in VS Code": "editor", "How Musica plays": "hear", "Make your own instrument": "violin", "Packages": "package",
	"Sound for experts": "wave", "The deep check": "search",
}

// icon draws a picture that only repeats what the words beside it say.
func icon(name string) template.HTML {
	return template.HTML(`<svg class="icon" aria-hidden="true"><use href="#i-` + name + `"/></svg>`)
}

// iconFor is the icon of a title, or nothing.
func iconFor(title string) template.HTML {
	if name, ok := iconOf[title]; ok {
		return icon(name)
	}
	return ""
}

var tools = template.FuncMap{"icon": icon, "iconFor": iconFor}

var (
	usedIcon = regexp.MustCompile(`href="#i-([a-z]+)"`)
	symbol   = regexp.MustCompile(`<symbol id="i-([a-z]+)".*?</symbol>`)
	clef     = regexp.MustCompile(`(?s)viewBox="([^"]+)">.*?<path id="clef"( [^>]*/>)`)
	paint    = regexp.MustCompile(`#[0-9a-f]{6}`)
)

// readIcons reads all icons. The clef is the logo, in the colour of the words beside it.
func (s *site) readIcons() error {
	text, err := s.read("site/icons.svg")
	if err != nil {
		return err
	}
	s.icons = map[string]string{}
	for _, m := range symbol.FindAllStringSubmatch(text, -1) {
		s.icons[m[1]] = m[0]
	}
	logo, err := s.read("docs/images/musica-small.svg")
	if err != nil {
		return err
	}
	m := clef.FindStringSubmatch(logo)
	if m == nil {
		return fmt.Errorf("docs/images/musica-small.svg has no clef")
	}
	s.icons["clef"] = `<symbol id="i-clef" viewBox="` + m[1] + `">` + "<path" + paint.ReplaceAllString(m[2], "currentColor") + `</symbol>`
	return nil
}

// sprite holds the icons that a page uses. The script needs some more.
func (s *site) sprite(page string) (template.HTML, error) {
	var b strings.Builder
	done := map[string]bool{}
	add := func(name string) error {
		if done[name] {
			return nil
		}
		done[name] = true
		if s.icons[name] == "" {
			return fmt.Errorf("site/icons.svg has no icon %s", name)
		}
		b.WriteString(s.icons[name])
		return nil
	}
	for _, name := range []string{"clef", "pencil", "search", "sun", "moon", "copy", "check", "install", "how", "learn", "words", "hear", "mistake", "guide"} {
		if err := add(name); err != nil {
			return "", err
		}
	}
	if strings.Contains(page, `class="play"`) {
		page += `href="#i-play" href="#i-pause"`
	}
	for _, m := range usedIcon.FindAllStringSubmatch(page, -1) {
		if err := add(m[1]); err != nil {
			return "", err
		}
	}
	return template.HTML(`<svg class="sprite" aria-hidden="true">` + b.String() + `</svg>`), nil
}

// headings puts icons beside the titles of a document.
var headingTwo = regexp.MustCompile(`<h2 id="([^"]*)">([^<]*)</h2>`)

func withIcons(body string) string {
	return headingTwo.ReplaceAllStringFunc(body, func(h string) string {
		m := headingTwo.FindStringSubmatch(h)
		return `<h2 id="` + m[1] + `">` + string(iconFor(m[2])) + m[2] + "</h2>"
	})
}

// keyed adds to each note the keys of a piano that it presses, so that the keys on the front page
// can go down.
func (s *site) keyed(text string, notes []web.Sounding) error {
	c := studio.Compile("song.muse", text, nil)
	if !c.Fine() {
		return fmt.Errorf("%s", c.Diags.Sorted()[0].Message)
	}
	music, err := studio.Plan(c.Music, "song.muse", "")
	if err != nil {
		return err
	}
	for i := range notes {
		n := &notes[i]
		for _, p := range music.Notes {
			if d := p.Start.Seconds() - n.At; p.Span.Start == n.From && p.Span.End == n.To && d < 0.01 && d > -0.01 {
				n.Keys = append(n.Keys, p.Key)
			}
		}
		if len(n.Keys) == 0 {
			return fmt.Errorf("the note at %d presses no key", n.From)
		}
	}
	return nil
}

// keyboard draws the 88 keys of a piano. Keys have the numbers of MIDI: 60 is middle C.
func keyboard() template.HTML {
	const white, high, narrow, short = 24, 120, 14, 76
	var below, above strings.Builder
	x := 0
	for key := 21; key <= 108; key++ {
		if strings.ContainsRune("\x01\x03\x06\x08\x0a", rune(key%12)) {
			fmt.Fprintf(&above, `<path class="black" data-key="%d" d="M%d 0h%dv%dq0 3-3 3h-%dq-3 0-3-3z"/>`, key, x-narrow/2, narrow, short-3, narrow-6)
			continue
		}
		fmt.Fprintf(&below, `<path class="white" data-key="%d" d="M%d 0h%dv%dq0 4-4 4h-%dq-4 0-4-4z"/>`, key, x, white-1, high-4, white-9)
		x += white
	}
	return template.HTML(fmt.Sprintf(`<svg class="keys" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid slice" aria-hidden="true">%s%s</svg>`, x, high, below.String(), above.String()))
}
