package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"musicalang/docs"
	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/engrave"
	"musicalang/internal/plan"
	"musicalang/internal/sounds"
	"musicalang/internal/studio"
)

// piece is music that people can hear on the website.
type piece struct {
	ID    string
	Title string
	From  string
	Width int // of the paper, in tenths of a millimetre
}

// wishes is site/pieces.toml.
type wishes struct {
	Piece []piece
	Words struct{ Printed []string }
}

func readWishes(root string) (w wishes, err error) {
	_, err = toml.DecodeFile(filepath.Join(root, "site", "pieces.toml"), &w)
	return w, err
}

// text is the music of a piece. From a document, it is the first piece in it.
func (p piece) text(root string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p.From)))
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	if err != nil || strings.HasSuffix(p.From, ".muse") {
		return text, err
	}
	for block := range strings.SplitSeq(text, "```text\n") {
		if code, _, ok := strings.Cut(block, "```"); ok && strings.Contains(code, "\ncomposition ") {
			return code, nil
		}
	}
	return "", fmt.Errorf("%s has no piece", p.From)
}

// heard is what the website knows about the sound of a piece. Times are in seconds.
type heard struct {
	Text    string     `json:"text"` // the sum of the music that it was made from
	Seconds float64    `json:"seconds"`
	Notes   []sounding `json:"notes"`
	Credits []credit   `json:"credits"`
}

// sounding is one note: when it sounds, its place in the text, and its notes on the paper.
type sounding struct {
	At    float64  `json:"at"`
	Until float64  `json:"until"`
	From  int      `json:"from"`
	To    int      `json:"to"`
	Paper []string `json:"paper,omitempty"`
	Keys  []int    `json:"keys,omitempty"` // of a piano; only on the front page
}

type credit struct {
	Players []string `json:"players"`
	Name    string   `json:"name"`
	Author  string   `json:"author"`
	Licence string   `json:"licence"`
	Page    string   `json:"page"`
	Changes string   `json:"changes,omitempty"`
}

func sumOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// makeMusic makes the sound, the paper and the times of everything in site/pieces.toml. It needs
// the audio engine and the recorded sounds, so it runs on the computer of a person.
func makeMusic(root string) error {
	for variable, name := range map[string]string{"MUSICA_ENGINE": "musica-engine", "MUSICA_VEROVIO": "verovio"} {
		if os.Getenv(variable) == "" {
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			if err := os.Setenv(variable, filepath.Join(root, "engine", "build", "release", name)); err != nil {
				return err
			}
		}
	}
	w, err := readWishes(root)
	if err != nil {
		return err
	}
	for _, p := range w.Piece {
		if err := p.make(root); err != nil {
			return fmt.Errorf("%s: %w", p.ID, err)
		}
		fmt.Println("Made", p.ID)
	}
	return makeWords(root, w.Words.Printed)
}

func (p piece) make(root string) error {
	text, err := p.text(root)
	if err != nil {
		return err
	}
	name := filepath.ToSlash(filepath.Join(root, filepath.FromSlash(p.From)))
	c := studio.Compile(name, text, studio.Loader(name, nil))
	if !c.Fine() {
		return errors.New(c.Diags.Sorted()[0].Message)
	}
	folder := filepath.Join(root, "site", "music", p.ID)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	sheet, err := studio.Score(c.Music, nil, "", nil)
	if err != nil {
		return err
	}
	drawn, err := engrave.Draw(context.Background(), sheet, engrave.Options{Web: p.Width, Places: c.File.Source.Name})
	if err != nil {
		return err
	}
	if len(drawn.Pages) != 1 {
		return fmt.Errorf("%d pages in place of one", len(drawn.Pages))
	}
	paper, err := tidy(drawn.Pages[0], root)
	if err != nil {
		return err
	}

	music, err := studio.Plan(c.Music, name, "")
	if err != nil {
		return err
	}
	missing, err := studio.Sounds(music, filepath.Dir(name))
	if err != nil {
		return err
	}
	if len(missing.Files) > 0 {
		return fmt.Errorf("the recordings of %s are missing. Run: musica sounds get %s", missing.Instruments(), p.From)
	}
	studio.SetRoom(music, "")
	h := heard{Text: sumOf(text), Notes: times(music, c.File.Source.Name, paper), Credits: credits(music)}
	if h.Seconds, err = record(music, filepath.Join(folder, "sound.mp3")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "paper.svg"), []byte(paper), 0o644); err != nil {
		return err
	}
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, "heard.json"), append(b, '\n'), 0o644)
}

func record(music *plan.Plan, target string) (float64, error) {
	path, err := engine.Find()
	if err != nil {
		return 0, err
	}
	e, err := engine.Start(path)
	if err != nil {
		return 0, err
	}
	defer e.Close()
	if err := e.Load(music); err != nil {
		return 0, err
	}
	loud := float64(studio.Streaming)
	m, err := studio.Render(e, engine.Wish{Loudness: &loud, Tags: map[string]string{"title": music.Title}}, target, nil, e.Stop)
	return round(m.Seconds), err
}

func round(s float64) float64 { return math.Round(s*1000) / 1000 }

var printed = regexp.MustCompile(`id="(m(\d+)-(\d+)-(\d+)-\d+)"`)

// times tells when each note sounds, and which printed notes belong to it.
func times(music *plan.Plan, file, paper string) (out []sounding) {
	type place struct{ from, to, measure int }
	onPaper := map[place][]string{}
	for _, m := range printed.FindAllStringSubmatch(paper, -1) {
		from, _ := strconv.Atoi(m[2])
		to, _ := strconv.Atoi(m[3])
		measure, _ := strconv.Atoi(m[4])
		at := place{from, to, measure}
		onPaper[at] = append(onPaper[at], m[1])
	}
	// The same place in the text can sound several times in a measure, as in a pattern. If it is
	// printed as often, the first sound belongs to the first printed note, and so on.
	type visit struct {
		place
		played int // which played measure, because a repeat comes back to the same paper
	}
	starts := map[visit][]float64{}
	visits := make([]visit, len(music.Notes))
	for i, n := range music.Notes {
		v := visit{place: place{n.Span.Start, n.Span.End, 0}, played: -1}
		for k, m := range music.Measures {
			if m.Start <= n.Start {
				v.measure, v.played = m.Number, k
			}
		}
		visits[i] = v
		if at := n.Start.Seconds(); n.File == file && !slices.Contains(starts[v], at) {
			starts[v] = append(starts[v], at)
		}
	}
	for i, n := range music.Notes {
		if n.File != file {
			continue
		}
		at, v := n.Start.Seconds(), visits[i]
		ids := onPaper[v.place]
		if all := starts[v]; len(all) > 1 && len(ids)%len(all) == 0 {
			each, k := len(ids)/len(all), slices.Index(all, at)
			ids = ids[k*each : (k+1)*each]
		}
		s := sounding{At: round(at), Until: round((n.Start + n.Keyed).Seconds()), From: n.Span.Start, To: n.Span.End, Paper: ids}
		if !slices.ContainsFunc(out, func(o sounding) bool { return o.At == s.At && o.From == s.From && o.Until == s.Until }) {
			out = append(out, s)
		}
	}
	return out
}

// credits names who recorded the instruments of a piece.
func credits(music *plan.Plan) (out []credit) {
	catalog := sounds.Load()
	for _, t := range music.Tracks {
		i, ok := catalog.Instruments[t.Instrument]
		if !ok || t.SFZ == "" {
			continue
		}
		s := catalog.Sources[i.Source]
		k := slices.IndexFunc(out, func(c credit) bool { return c.Page == s.Page && c.Name == s.Name })
		if k < 0 {
			k = len(out)
			out = append(out, credit{Name: s.Name, Author: s.Author, Licence: s.Licence, Page: s.Page, Changes: s.Changes})
		}
		if !slices.Contains(out[k].Players, t.Instrument) {
			out[k].Players = append(out[k].Players, t.Instrument)
		}
	}
	return out
}

var ownFont = regexp.MustCompile(`@font-face \{font-family: 'Leipzig'; src: url\(data:font/woff2;base64,([^)]+)\)[^}]*\}`)

// tidy takes away what a picture inside a page does not need. The font of the small notes, as in
// a tempo, is in each picture that has one. The website needs it only once.
func tidy(svg, root string) (string, error) {
	if m := ownFont.FindStringSubmatch(svg); m != nil {
		font, err := base64.StdEncoding.DecodeString(m[1])
		if err == nil {
			err = os.WriteFile(filepath.Join(root, "site", "fonts", "leipzig.woff2"), font, 0o644)
		}
		if err != nil {
			return "", err
		}
		svg = strings.ReplaceAll(svg, m[0], "")
	}
	if i := strings.Index(svg, "<svg"); i > 0 {
		svg = svg[i:]
	}
	svg = regexp.MustCompile(`<desc>.*?</desc>`).ReplaceAllString(svg, "")
	svg = strings.ReplaceAll(svg, ` version="1.1" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"`, ` xmlns="http://www.w3.org/2000/svg"`)
	return strings.TrimSpace(svg) + "\n", nil
}

// around are the places where the example of a word can stand. The first that works is drawn.
var around = []string{
	"%s",
	"composition Example {\n    instrument Piano\n    measure 1 {\n%s\n    }\n}\n",
	"composition Example {\n    instrument Piano\n%s\n}\n",
	"composition Example {\n    instrument Piano\n%s\n    measure 1 { C4 D4 E4 F4 }\n}\n",
	"use Violin as vi\nuse Piano as pf\nuse Guitar as gt\nuse Soprano as so\ncomposition Example {\n    measure 1 {\n%s\n    }\n}\n",
	"use Violin as vi\nuse Piano as pf\nuse Guitar as gt\nuse Soprano as so\ncomposition Example {\n%s\n}\n",
	"pattern Motif { C4 quarter  E4 quarter }\ncomposition Example {\n    instrument Piano\n    measure 1 {\n%s\n    }\n}\n",
	"pattern Motif { C4 quarter  E4 quarter }\ncomposition Example {\n    instrument Piano\n%s\n}\n",
}

// example finds a place where the example of a word can be read, and has music to draw.
func example(text string) (string, *studio.Checked) {
	for _, a := range around {
		whole := fmt.Sprintf(a, text)
		if c := studio.Compile("example.muse", whole, nil); c.Fine() && len(c.Music.Pieces) > 0 {
			return whole, c
		}
	}
	return "", nil
}

// wordsFile names the sums of the examples that were drawn.
const wordsFile = "words.json"

func makeWords(root string, names []string) error {
	folder := filepath.Join(root, "site", "music", "words")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	sums := map[string]string{}
	for _, name := range names {
		e, ok := entryOf(name)
		if !ok {
			return fmt.Errorf("docs/spec/help.md has no %s", name)
		}
		_, c := example(e.Example)
		if c == nil {
			return fmt.Errorf("the example for %s cannot be drawn", name)
		}
		sheet, err := studio.Score(c.Music, nil, c.Music.Pieces[0].Name, nil)
		if err != nil {
			return fmt.Errorf("%s: %s", name, diag.Clean(err.Error()))
		}
		drawn, err := engrave.Draw(context.Background(), sheet, engrave.Options{Web: engrave.OneLine})
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		svg, err := tidy(drawn.Pages[0], root)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, name+".svg"), []byte(svg), 0o644); err != nil {
			return err
		}
		sums[name] = sumOf(e.Example)
	}
	fmt.Println("Made", len(names), "words")
	b, err := json.MarshalIndent(sums, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, wordsFile), append(b, '\n'), 0o644)
}

func entryOf(name string) (docs.Entry, bool) {
	for _, e := range docs.Entries() {
		if e.Block == "" && slices.Contains(e.Names, name) {
			return e, true
		}
	}
	return docs.Entry{}, false
}
