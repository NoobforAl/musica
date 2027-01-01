package lsp

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

func examples(t testing.TB) (folder string, files []string) {
	folder, err := filepath.Abs("../../examples")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"*.muse", "*/*.muse"} {
		found, _ := filepath.Glob(filepath.Join(folder, p))
		files = append(files, found...)
	}
	if len(files) < 15 {
		t.Fatal("the examples are gone")
	}
	return folder, files
}

// fromCommands are the mistakes that musica check and musica lint print, as code and line.
func fromCommands(name, text string) (out []string) {
	c := studio.Compile(name, text, studio.Loader(name, nil))
	if c.Fine() {
		set, err := project.Find(filepath.Dir(name)) // the muse.toml of a project
		if err != nil {
			set = &project.Project{}
		}
		studio.Lint(c.Music, set, c.Diags)
	}
	for _, d := range c.Diags.Sorted() {
		line := 0
		if d.File == c.File.Source {
			line = d.Line()
		}
		out = append(out, fmt.Sprint(d.Severity, " ", d.Code, " ", line, " ", diag.Clean(d.Message)))
	}
	slices.Sort(out)
	return out
}

func fromEditor(list []diagnostic) (out []string) {
	other := regexp.MustCompile(`^In \S+, line \d+: `)
	for _, d := range list {
		line := d.Range.Start.Line + 1
		text, _, _ := strings.Cut(d.Message, "\n")
		if in := other.FindString(text); in != "" {
			line, text = 0, strings.TrimPrefix(text, in)
		}
		out = append(out, fmt.Sprint([]string{"", "error", "warning", "note"}[d.Severity], " ", d.Code, " ", line, " ", text))
	}
	slices.Sort(out)
	return out
}

func TestSameMistakesAsTheCommands(t *testing.T) {
	folder, files := examples(t)
	e := start(t, folder)
	for _, name := range files {
		uri := e.read(name)
		if got, want := fromEditor(e.mistakes(uri, 1)), fromCommands(name, e.texts[uri]); !slices.Equal(got, want) {
			t.Errorf("%s\n got %q\nwant %q", name, got, want)
		}
	}
}

type badCase struct{ Code, Source string }

func badCases(t testing.TB) []badCase {
	var all struct{ Case []badCase }
	if _, err := toml.DecodeFile("../../docs/spec/mistakes.toml", &all); err != nil || len(all.Case) < 80 {
		t.Fatal(len(all.Case), err)
	}
	return all.Case
}

// Every known mistake looks the same in the editor. Every quick fix for one takes it away.
func TestMistakesAndFixes(t *testing.T) {
	folder := t.TempDir()
	e := start(t, folder)
	fixed := map[string]bool{}
	for i, c := range badCases(t) {
		name := filepath.Join(folder, fmt.Sprintf("case%d.muse", i))
		uri := e.open(name, c.Source)
		found := e.mistakes(uri, 1)
		if got, want := fromEditor(found), fromCommands(name, c.Source); !slices.Equal(got, want) {
			t.Errorf("%s\n got %q\nwant %q", c.Source, got, want)
		}
		var actions []codeAction
		e.ask("textDocument/codeAction", object{"textDocument": object{"uri": uri}, "context": object{"diagnostics": found}}, &actions)
		for _, a := range actions {
			text := apply(c.Source, a.Edit.Changes[uri])
			left := fromCommands(name, text)
			if gone := len(found) - len(left); gone < 1 && !strings.Contains(strings.Join(left, " "), "E") {
				t.Errorf("%q does not help. Before: %q. After: %q\n%s", a.Title, fromEditor(found), left, text)
			} else if slices.Contains(left, fromEditor(a.Diagnostics)[0]) {
				t.Errorf("%q leaves %q\n%s", a.Title, left, text)
			}
			fixed[c.Code] = true
		}
		e.c.notify("textDocument/didClose", object{"textDocument": object{"uri": uri}})
	}
	for _, code := range []string{"E101", "E105", "E107", "E201", "E204", "E207"} {
		if !fixed[code] {
			t.Error("there is no quick fix for", code)
		}
	}
}

func TestFixesForPlayability(t *testing.T) {
	folder := t.TempDir()
	e := start(t, folder)
	for _, c := range []struct{ line, title, want string }{
		{"vi. F3 half  G4 half", "Move the note up an octave", "vi. F4 half  G4 half"},
		{"vi. F3 half  G half", "Move the note up an octave", "vi. F4 half  G3 half"},
		{"vi. C8 half  G half", "Move the note down an octave", "vi. C7 half  G8 half"},
	} {
		text := "use Violin as vi\ncomposition A {\n    measure 1 { " + c.line + " }\n}\n"
		uri := e.open(filepath.Join(folder, "a.muse"), text)
		var actions []codeAction
		e.ask("textDocument/codeAction", object{"textDocument": object{"uri": uri}, "context": object{"diagnostics": e.mistakes(uri, 1)}}, &actions)
		done := false
		for _, a := range actions {
			got := apply(text, a.Edit.Changes[uri])
			switch a.Title {
			case c.title:
				done = done || strings.Contains(got, c.want)
			case "Accept this in the measure":
				if left := fromCommands("a.muse", got); strings.Contains(strings.Join(left, " "), "P101 3 F3") {
					t.Error("not accepted:", left, got)
				}
			}
		}
		if !done {
			t.Errorf("%s: no change to %q in %+v", c.line, c.want, actions)
		}
		e.c.notify("textDocument/didClose", object{"textDocument": object{"uri": uri}})
	}
}

// However someone types, the result is that of a fresh check, and nothing breaks.
func TestRandomEditing(t *testing.T) {
	folder, files := examples(t)
	bits := []string{"{", "}", "\n", " ", "\"", "//", "measure 9 {", "vi.", "C4 quarter", "use Violin as vi\n", "pattern X(a) {", "(", ")", "é", "🎵", "each eighth", "x3", ".", "+ 7", "|"}
	seed, _ := strconv.ParseUint(os.Getenv("MUSICA_SEED"), 10, 64) // for longer searches
	rounds := 60
	if testing.Short() {
		rounds = 10
	}
	for part := range 4 {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, uint64(part)))
			t.Parallel()
			e := start(t, folder)
			for i, name := range files {
				if i%4 != part || strings.Contains(name, "requiem") {
					continue
				}
				uri := e.read(name)
				version := 1
				for range rounds {
					for range 1 + random.IntN(4) {
						text := e.texts[uri]
						from := boundary(text, random.IntN(len(text)+1))
						to := boundary(text, min(from+random.IntN(12)*random.IntN(2), len(text)))
						version++
						e.change(uri, version, from, max(from, to), bits[random.IntN(len(bits))])
					}
					at := object{"textDocument": object{"uri": uri}, "position": where(source.New("", e.texts[uri]), boundary(e.texts[uri], random.IntN(len(e.texts[uri])))), "newName": "Other"}
					for _, method := range []string{"completion", "hover", "definition", "references", "documentHighlight", "documentSymbol", "formatting"} {
						e.ask("textDocument/"+method, at, nil)
					}
					if p := e.try("textDocument/rename", at, nil); p != nil && p.Code != requestFails {
						t.Fatal(p)
					}
				}
				if got, want := fromEditor(e.mistakes(uri, version)), fromCommands(name, e.texts[uri]); !slices.Equal(got, want) {
					t.Fatalf("%s\n got %q\nwant %q\n%s", name, got, want, e.texts[uri])
				}
			}
		})
	}
}

func boundary(text string, i int) int {
	for i > 0 && i < len(text) && text[i]&0xC0 == 0x80 {
		i--
	}
	return i
}

// Every name in every example can be changed, and changed back.
func TestRenameEverything(t *testing.T) {
	folder, files := examples(t)
	e := start(t, folder)
	kinds := map[kind]int{}
	for _, name := range files {
		if strings.Contains(name, "mistakes") {
			continue
		}
		uri := e.read(name)
		e.mistakes(uri, 1)
		text := e.texts[uri]
		n := newWorld(mostUsed, (&server{}).tree).names(filepath.ToSlash(name))
		for _, m := range n.mentions {
			if !m.made() || m.kind == aFile || m.kind == aPlayer && n.isInstrument(m) {
				continue
			}
			kinds[m.kind]++
			to := "Zebra"
			if m.kind == anInput || m.kind == aValue {
				to = "zebra"
			}
			at := object{"textDocument": object{"uri": uri}, "position": where(n.tree.Source, m.span.Start+1), "newName": to}
			var edit workspaceEdit
			if p := e.try("textDocument/rename", at, &edit); p != nil {
				t.Errorf("%s: %s %s: %s", name, m.kind, m.name, p.Message)
				continue
			}
			got := apply(text, edit.Changes[uri])
			if got == text || strings.Count(got, to) != len(edit.Changes[uri]) {
				t.Errorf("%s: %s was not renamed", name, m.name)
			}
			if left := fromCommands(name, got); m.kind != aPattern && slices.ContainsFunc(left, func(s string) bool { return strings.HasPrefix(s, "error") }) {
				t.Errorf("%s: %s: %q", name, m.name, left)
			}
		}
	}
	for _, k := range []kind{aPlayer, aPattern, anInput, aPiece, anInstrument, anEnsemble} {
		if kinds[k] == 0 {
			t.Error("no example has a", k)
		}
	}
}

const pieceText = `use Violin as vi
use "lib/basic" as te
use DrumKit as dr

// Goes up.
// And down again.
pattern Wave(root, top = 7) {
    root eighth  root + top eighth
}

composition Song {
    tempo 60
    section One {
        measure 1 { vi. D5 half  Wave(D5) x2 }
    }
    section Two {
        measure 2 { vi. te.Leap(A4)  F5 quarter staccato }
        measure 3 { dr. kick quarter  snare quarter  rest half }
    }
    order One, Two, One
}

main {
    play Song
}
`

func folderWithPiece(t *testing.T) (folder string, e *editor, song, basic string) {
	folder = t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	basic = filepath.Join(folder, "lib", "basic.muse")
	for name, text := range map[string]string{
		basic:                               "pattern Leap(a) {\n    a half.\n}\n",
		filepath.Join(folder, "other.muse"): "use \"lib/basic\"\ncomposition B {\n    instrument Flute\n    measure 1 { basic.Leap(C5) rest quarter }\n}\n",
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e = start(t, folder)
	song = e.open(filepath.Join(folder, "song.muse"), pieceText)
	if found := e.mistakes(song, 1); len(found) > 0 {
		t.Fatal(found)
	}
	return folder, e, song, uriOf(basic)
}

func TestNames(t *testing.T) {
	folder, e, song, basic := folderWithPiece(t)
	var at location
	e.ask("textDocument/definition", e.spotOf(song, "te.Le^ap"), &at)
	if at.URI != basic || at.Range != (textRange{position{0, 8}, position{0, 12}}) {
		t.Error(at)
	}
	e.ask("textDocument/definition", e.spotOf(song, "order One, T^wo"), &at)
	if at.URI != song || at.Range.Start != (position{15, 12}) {
		t.Error(at)
	}
	var list []location
	spot := e.spotOf(song, "te.Le^ap")
	spot["context"] = object{"includeDeclaration": true}
	e.ask("textDocument/references", spot, &list)
	if len(list) != 3 {
		t.Error(list)
	}
	// A pattern in another file, which a third file uses too.
	spot["newName"] = "Jump"
	var edit workspaceEdit
	e.ask("textDocument/rename", spot, &edit)
	if len(edit.Changes) != 3 || len(edit.Changes[basic]) != 1 || len(edit.Changes[uriOf(filepath.Join(folder, "other.muse"))]) != 1 {
		t.Error(edit)
	}
	for _, c := range []struct{ at, to, want string }{
		{"vi. ^D5", "x", "no name here"},
		{"v^i. D5", "q", "it means quarter"},
		{"v^i. D5", "dr", "cannot be used here"},
		{"v^i. D5", "two words", "one word"},
		{"use Vio^lin", "Fiddle", "comes with Musica"},
		{"Wa^ve(D5)", "wave", "capital letter"},
		{"use \"lib/ba^sic\"", "x", "name of a file"},
	} {
		spot := e.spotOf(song, c.at)
		spot["newName"] = c.to
		if p := e.try("textDocument/rename", spot, nil); p == nil || !strings.Contains(p.Message, c.want) {
			t.Errorf("%s to %s: %v", c.at, c.to, p)
		}
	}
	var tree []symbolInfo
	e.ask("textDocument/documentSymbol", object{"textDocument": object{"uri": song}}, &tree)
	if len(tree) != 3 || tree[1].Name != "Song" || len(tree[1].Children) != 2 || len(tree[1].Children[1].Children) != 2 || tree[1].Range.End.Line != 20 {
		t.Errorf("%+v", tree)
	}
}

// Files of a package stay as they are, or Musica would say that someone changed them.
func TestRenameInPackage(t *testing.T) {
	folder, e, _, _ := folderWithPiece(t)
	inside := filepath.Join(folder, "packages", "anna", "oud")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"package.toml": "", "oud.muse": "pattern Run() { D3 }\n"} {
		if err := os.WriteFile(filepath.Join(inside, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"packages/anna/oud/oud", "anna/oud"} {
		song := e.open(filepath.Join(folder, fmt.Sprintf("new%d.muse", i)), "use \""+name+"\"\ncomposition Song {\n    instrument Violin\n    measure 1 { oud.Run() }\n}\n")
		spot := e.spotOf(song, "oud.Ru^n()")
		spot["newName"] = "Walk"
		if p := e.try("textDocument/rename", spot, nil); p == nil || !strings.Contains(p.Message, "belongs to a package") {
			t.Error(name, p)
		}
	}
}

func TestHover(t *testing.T) {
	_, e, song, _ := folderWithPiece(t)
	for _, c := range []struct{ at, want string }{
		{"vi. D^5 half", "D5\nMeasure 1, beat 1, vi (Violin)\nLength: 2 quarter notes, loudness mf"},
		{"dr. kick quarter  sna^re", "snare\nMeasure 3, beat 2"},
		{"v^i. D5", "vi: Violin\nRange: G3 to A7\nStrings: G3 D4 A4 E5"},
		{"use Vio^lin", "Violin\nRange"},
		{"Wa^ve(D5)", "pattern Wave(root, top = 7)\nGoes up.\nAnd down again."},
		{"te.Le^ap", "pattern Leap(a)\nMade in basic.muse\n\nIt plays:\npattern Leap(a) {\n    a half."},
		{"roo^t eighth", "input"},
		{"quart^er stacc", "quarter: 1 quarter note"},
		{"stacc^ato", "Short"},
		{"tem^po 60", "in quarter notes per minute. You can also name another length.\n\nExample:\ntempo 90\nmeasure 1"},
	} {
		var h *hover
		e.ask("textDocument/hover", e.spotOf(song, c.at), &h)
		if h == nil || !strings.Contains(h.Contents.Value, c.want) || h.Contents.Kind != "plaintext" {
			t.Errorf("%s: %+v", c.at, h)
		}
	}
	// The saxophone is printed higher than it sounds.
	sax := e.open("/x/sax.muse", "composition A {\n    instrument SopranoSax\n    measure 1 { C5 whole }\n}\n")
	var h *hover
	e.ask("textDocument/hover", e.spotOf(sax, "C^5 whole"), &h)
	if h == nil || !strings.Contains(h.Contents.Value, "Printed as D5") {
		t.Errorf("%+v", h)
	}
}

// The words of a block that belongs to an instrument mean something only there.
func TestHoverInSynth(t *testing.T) {
	e := start(t, t.TempDir())
	song := e.open("/x/pad.muse", "instrument Pad {\n    octave 1\n    synth { wave saw octave -1  sustain 70% }\n}\n")
	for at, want := range map[string]string{
		"su^stain 70%": "How loud a held note stays", "oct^ave -1": "Moves this wave", "oct^ave 1\n": "octave", "sy^nth": "design yourself",
	} {
		if got := e.hover(song, at); !strings.Contains(got, want) {
			t.Errorf("%s: %s", at, got)
		}
	}
}

func TestCompletion(t *testing.T) {
	_, e, song, _ := folderWithPiece(t)
	for _, c := range []struct{ before, want, never string }{
		{"", "composition pattern use main", "staccato"},
		{"use Vi", "Violin DrumKit", "measure"},
		{"use \"", "lib/basic other", "Violin"},
		{"composition X {\n", "measure tempo part instrument", "staccato quarter"},
		{"composition X {\n key D ", "major minor", "measure"},
		{"composition X {\n measure 1 {\n", "vi. dr. rest chord also Wave", "tempo"},
		{"composition X {\n measure 1 { vi. D5 ", "quarter staccato each", "tempo kick"},
		{"composition X {\n measure 1 { dr. ", "kick snare hihat", "tempo"},
		{"composition X {\n measure 1 { vi. te.", "Leap", "Wave quarter"},
		{"composition X {\n part ", "vi dr", "Violin measure"},
		{"pattern Y(low) {\n lo", "low", "tempo"},
		{"pattern Y(low) {\n low + ", "perfectFifth", "tempo"},
		{"main {\n play ", "Song Wave", "quarter"},
		{"main {\n play Song {\n", "start after volume", "quarter"},
		{"instrument My like ", "Violin", "range"},
		{"instrument My {\n", "range layer tone", "quarter"},
		{"instrument My {\n synth {\n", "wave lowpass attack", "range layer"},
		{"instrument My {\n synth { wave ", "saw noise", "lowpass"},
		{"instrument My {\n synth { wave saw ", "octave detune lowpass", "saw"},
		{"instrument My {\n synth { lowpass 200 ", "Hz ms", "lowpass"},
		{"instrument My {\n synth { wave saw }\n", "range layer", "wave"},
		{"use Violin as vi { effects {\n", "lowpass delay compressor", "label ratio"},
		{"use Violin as vi { effects { compressor -18 dB ", "ratio attack lowpass", "feedback"},
		{"use Violin as vi { effects { delay ", "eighth quarter", "lowpass"},
		{"main {\n effects { lowpass 200 ", "Hz dB", "ratio"},
		{"use Violin as vi { effects { lowpass 300 Hz as sweep  delay eighth 30% } }\ncomposition S {\nat measure 1 vi. ", "sweep delay bass", "chorus lowpass"},
		{"use Violin as vi { effects { delay eighth 30% } }\ncomposition S {\nat measure 1 vi. delay ", "feedback", "ratio"},
		{"// use ", "", "Violin"},
	} {
		text := pieceText + c.before
		e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": text}}})
		var items []completionItem
		e.ask("textDocument/completion", object{"textDocument": object{"uri": song}, "position": where(source.New("", text), len(text))}, &items)
		has := map[string]bool{}
		for _, i := range items {
			has[i.Label] = true
		}
		for w := range strings.FieldsSeq(c.want) {
			if !has[w] {
				t.Errorf("after %q: no %s", c.before, w)
			}
		}
		for w := range strings.FieldsSeq(c.never) {
			if has[w] {
				t.Errorf("after %q: %s", c.before, w)
			}
		}
		e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 3}, "contentChanges": []object{{"text": pieceText}}})
		e.ask("textDocument/completion", object{"textDocument": object{"uri": song}, "position": position{}}, nil)
	}
}

func (e *editor) hover(uri, at string) string {
	e.t.Helper()
	var h *hover
	e.ask("textDocument/hover", e.spotOf(uri, at), &h)
	if h == nil {
		return ""
	}
	return h.Contents.Value
}

func TestHelpUnderTheMouse(t *testing.T) {
	folder := t.TempDir()
	e := start(t, folder)
	text := `use "tools" as tools
use StringQuartet
use Violin as vi { volume 80% }

instrument Soft like Piano {
    volume 60%
    layer Violins { volume 40% }
}

composition Song {
    instrument Piano
    measure 1 { C4 half.  C4 }
    broken
}

main {
    play Song { repeat 2  volume 50% }
}
`
	lib := "// Things to use again.\n\n// ![x](http://example.com/a.png)\npattern Leap(a) {\n    a half.\n}\n"
	if err := os.WriteFile(filepath.Join(folder, "tools.muse"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := e.open(filepath.Join(folder, "a.muse"), text)
	for _, c := range []struct{ at, want string }{
		{"vol^ume 80%", "How loud a player or a piece is"},
		{"vol^ume 60%", "How loud this instrument or layer is"},
		{"vol^ume 40%", "How loud this instrument or layer is"},
		{"vol^ume 50%", "How loud a player or a piece is"},
		{"rep^eat 2", "Play this piece several times"},
		{"inst^rument Soft", "Makes an instrument of your own"},
		{"inst^rument Piano\n", "Who plays, if there is only one player"},
		{"like Pi^ano", "Example:\nuse Piano as piano1\n\ncomposition Song {\n    measure 1 { piano1. C4 half"},
		{"hal^f.", "half.: 3 quarter notes"},
		{"^C4 half.", "The note C in octave 4"}, // the piece has a mistake
		{"Soft^", "Made like this:\ninstrument Soft like Piano {"},
		{"use \"too^ls", "The file tools.muse\nThings to use again.\npattern Leap(a)"},
	} {
		if got := e.hover(uri, c.at); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.at, got)
		}
	}
}

// Text from other people never becomes a link or a picture.
func TestMarkdownIsSafe(t *testing.T) {
	c := card{[]string{"a_b", "![x](http://example.com) <b>"}, "Example", "C4\n```\n![x](y)"}
	got := c.show(true).Value
	want := "**a\\_b**  \n\\!\\[x\\]\\(http\\:\\/\\/example\\.com\\) \\<b\\>\n\nExample:\n\n````musica\nC4\n```\n![x](y)\n````"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// The example of every instrument in the library works and can be played.
func TestInstrumentExamples(t *testing.T) {
	for name, i := range instrument.Built {
		if got := fromCommands("a.muse", exampleFor(i, "")); len(got) > 0 {
			t.Errorf("%s: %q\n%s", name, got, exampleFor(i, ""))
		}
	}
}

func TestOtherFiles(t *testing.T) {
	_, e, song, basic := folderWithPiece(t)
	// A mistake in a file that this one uses shows here, and goes away when it is corrected.
	e.c.notify("textDocument/didOpen", object{"textDocument": object{"uri": basic, "version": 1, "text": "pattern Leap(a) {\n    a haf\n}\n"}})
	found := e.mistakes(song, 1)
	if len(found) != 1 || !strings.HasPrefix(found[0].Message, "In basic.muse, line 2: ") || found[0].Related[0].Location.URI != basic {
		t.Fatalf("%+v", found)
	}
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": basic, "version": 2}, "contentChanges": []object{{"text": "pattern Leap(a) {\n    a half.\n}\n"}}})
	if found := e.mistakes(song, 1); len(found) != 0 {
		t.Fatalf("%+v", found)
	}
}

// A file cannot lead out of its folder, and files that use each other come to an end.
func TestFilesOfStrangers(t *testing.T) {
	folder, away := t.TempDir(), t.TempDir()
	secret := filepath.Join(away, "secret.muse")
	if err := os.WriteFile(secret, []byte("pattern Secret { C4 whole }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	name := filepath.ToSlash(filepath.Join(folder, "a.muse"))
	if err := os.WriteFile(name, []byte("use \"link\"\nuse \"../secret\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(folder, "link.muse")); err != nil {
		t.Log("links cannot be made here:", err)
	}
	w := newWorld(mostUsed, (&server{}).tree)
	n := w.names(name)
	if n == nil {
		t.Fatal("the file was not read")
	}
	for file, other := range w.files {
		if file != name && other != nil {
			t.Error("was read:", file)
		}
	}
	reads := 0
	w = newWorld(mostUsed, func(_, name string) *syntax.File {
		reads++
		return syntax.Parse(source.New(name, fmt.Sprintf("use \"a%d\"\nuse \"b%d\"\n", reads, reads)), &diag.List{})
	})
	w.names("/x/a.muse")
	if reads != mostUsed {
		t.Error("files read:", reads)
	}
}

func TestUnsavedText(t *testing.T) {
	e := start(t, t.TempDir())
	uri := "untitled:Untitled-1"
	e.c.notify("textDocument/didOpen", object{"textDocument": object{"uri": uri, "version": 1, "text": "use \"song\"\ncomposition A { measure 1 { C4 whole } }\n"}})
	if found := e.mistakes(uri, 1); len(found) != 2 || found[0].Code != "E205" {
		t.Errorf("%+v", found)
	}
}

// withEngine makes the tests use the engine that was built here.
func withEngine(t *testing.T) {
	t.Helper()
	path := os.Getenv("MUSICA_ENGINE")
	if path == "" {
		name := "musica-engine"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path, _ = filepath.Abs(filepath.Join("..", "..", "engine", "build", "release", name))
		t.Setenv("MUSICA_ENGINE", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("musica-engine is not built")
	}
}

func TestPlaying(t *testing.T) {
	withEngine(t)
	t.Setenv("MUSICA_SOUNDS", t.TempDir())
	_, e, song, _ := folderWithPiece(t)
	var started struct {
		Title   string
		Length  float64
		Missing struct{ Instruments, Size string }
	}
	spot := e.spotOf(song, "dr. ki^ck")
	spot["fromCursor"] = true
	e.c.notify("musica/volume", object{"volume": 0.25}) // before there is any music
	e.ask("musica/play", spot, &started)
	e.c.notify("musica/volume", object{"volume": -7}) // while it plays, and too low
	e.c.notify("musica/volume", object{"volume": "loud"})
	if started.Title != "Song" || started.Length != 16 || !strings.Contains(started.Missing.Instruments, "Violin") {
		t.Errorf("%+v", started)
	}
	wait := func() (p playback) {
		for {
			var m *message
			if len(e.kept) > 0 {
				m, e.kept = e.kept[0], e.kept[1:]
			} else {
				m = e.next("the music")
			}
			if m.Method == "musica/playback" {
				if err := jsonInto(m.Params, &p); err != nil {
					t.Fatal(err)
				}
				return p
			}
		}
	}
	p := wait()
	for p.State == "playing" && len(p.Notes) == 0 {
		p = wait()
	}
	if p.Measure != 3 || p.In < 0 || p.In > 0.5 || p.Notes[0].URI != song || p.Notes[0].Range != rangeOf(source.New("", pieceText), spanOf("kick quarter")) {
		t.Errorf("%+v", p)
	}
	e.c.notify("musica/seek", object{"seconds": "soon"})
	e.c.notify("musica/seek", object{"seconds": 1.2}) // back, while it plays
	for p = wait(); p.Seconds >= 4; p = wait() {
	}
	if p.Measure != 1 || p.Seconds < 1.1 || p.Seconds > 2.5 {
		t.Errorf("after going back: %+v", p)
	}
	late := e.spotOf(song, "^composition")
	late["seconds"] = 9.5
	e.ask("musica/play", late, &started) // instead of the first
	for p = wait(); p.State != "playing" || p.Seconds < 4; p = wait() {
	}
	if p.Seconds < 9.4 || p.Seconds > 11 {
		t.Errorf("it should begin later: %+v", p)
	}
	e.c.notify("musica/seek", object{"seconds": -3})
	for p = wait(); p.Seconds > 4; p = wait() {
	}
	e.ask("musica/stop", object{}, nil)
	for deadline := time.Now().Add(10 * time.Second); wait().State != "stopped"; {
		if time.Now().After(deadline) {
			t.Fatal("it did not stop")
		}
	}
	e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": "composition"}}})
	if p := e.try("musica/play", spot, nil); p == nil || !strings.Contains(p.Message, "mistakes") {
		t.Error(p)
	}
}

func spanOf(word string) source.Span {
	i := strings.Index(pieceText, word)
	return source.Span{Start: i, End: i + len(word)}
}

// Large pieces are checked before someone notices.
func TestSpeed(t *testing.T) {
	var b strings.Builder
	b.WriteString("use Violin as vi\nuse Cello as vc\nuse Piano as pf\nuse Flute as fl\nuse Horn as hn\ncomposition Large {\n")
	notes := 0
	for m := 1; notes < 10000; m++ {
		fmt.Fprintf(&b, "    measure %d {\n", m)
		for _, who := range []string{"vi", "vc", "pf", "fl", "hn"} {
			fmt.Fprintf(&b, "        %s. C4 D4 E4 F4 G4 A4 G4 F4 each eighth\n", who)
			notes += 8
		}
		b.WriteString("    }\n")
	}
	b.WriteString("}\n")
	e := start(t, t.TempDir())
	uri := e.open("/x/large.muse", b.String())
	e.mistakes(uri, 1)
	at := strings.Index(b.String(), "D4 E4")
	var took []time.Duration
	for v := 2; v < 9; v++ {
		began := time.Now()
		e.change(uri, v, at, at+2, []string{"D4", "E4"}[v%2])
		e.mistakes(uri, v)
		took = append(took, time.Since(began)-pause)
	}
	slices.Sort(took)
	t.Logf("%d notes: %v in the middle, %v at worst", notes, took[3], took[6])
	if took[3] > 5*time.Second { // much more than usual, for slow computers and the race detector
		t.Error("checking is much too slow")
	}
}

// write puts a word from the list into a text, with the lines that it needs.
func write(t *testing.T, text string, items []completionItem, label string) string {
	t.Helper()
	i := slices.IndexFunc(items, func(i completionItem) bool { return i.Label == label })
	if i < 0 {
		t.Errorf("no %s", label)
		return ""
	}
	return changed(text, append(slices.Clone(items[i].More), *items[i].TextEdit))
}

func changed(text string, edits []textEdit) string {
	src := source.New("", text)
	slices.SortFunc(edits, func(a, b textEdit) int { return offset(src, b.Range.Start) - offset(src, a.Range.Start) })
	for _, x := range edits {
		text = text[:offset(src, x.Range.Start)] + x.NewText + text[offset(src, x.Range.End):]
	}
	return text
}

func TestBringFromOtherFiles(t *testing.T) {
	folder := t.TempDir()
	for name, text := range map[string]string{
		"lib/my-sounds.muse":             "instrument Soft like Piano {\n    volume 60%\n}\n\nensemble Duo {\n    Flute as fl\n    Cello as vc\n}\n\npattern Runs(a) {\n    a half  a half\n}\n",
		"lib/basic.muse":                 "pattern Leap(a) {\n    a whole\n}\n",
		"circle.muse":                    "use \"song\"\n\npattern Never(a) {\n    a whole\n}\n",
		"packages/anna/oud/oud.muse":     "instrument Oud like Guitar {\n    volume 60%\n}\n",
		"packages/anna/oud/package.toml": "name = \"anna/oud\"\n",
	} {
		name = filepath.Join(folder, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	e := start(t, folder)
	song := e.open(filepath.Join(folder, "song.muse"), "")
	ask := func(text string) (string, []completionItem) {
		t.Helper()
		before, after, _ := strings.Cut(text, "^")
		e.c.notify("textDocument/didChange", object{"textDocument": object{"uri": song, "version": 2}, "contentChanges": []object{{"text": before + after}}})
		var items []completionItem
		e.ask("textDocument/completion", object{"textDocument": object{"uri": song}, "position": where(source.New("", before+after), len(before))}, &items)
		return before + after, items
	}
	const piece = "composition Song {\n    measure 1 {\n        vi. C5 whole\n        ^\n    }\n}\n"
	for _, c := range []struct{ text, take, want string }{
		{"use So^\n", "Soft", "use \"lib/my-sounds\" as mySounds\nuse Soft\n"},
		{"use O^\n", "Oud", "use \"anna/oud\"\nuse Oud\n"},
		{"// Mine\ninstrument My like O^ {\n}\n", "Oud", "use \"anna/oud\"\n\n// Mine\ninstrument My like Oud {\n}\n"},
		{"use l^\n", "\"lib/basic\"", "use \"lib/basic\"\n"},
		{"use Violin as vi\n\n" + strings.Replace(strings.Replace(piece, "^", "", 1), "whole\n", "whole ^\n", 1), "basic.Leap",
			"use \"lib/basic\"\nuse Violin as vi\n\n" + strings.Replace(strings.Replace(piece, "^", "", 1), "whole\n", "whole basic.Leap\n", 1)},
		{"use \"lib/basic\" // steps\nuse Violin as vi {\n    volume 80%\n}\n\n" + strings.Replace(piece, "^", "vi. mySounds.^", 1), "Runs",
			"use \"lib/basic\" // steps\nuse \"lib/my-sounds\" as mySounds\nuse Violin as vi {\n    volume 80%\n}\n\n" + strings.Replace(piece, "^", "vi. mySounds.Runs", 1)},
		{"use Violin as vi {\n    volume 80%\n}\n\n" + strings.Replace(piece, "^", "fl^", 1), "flute.",
			"use Violin as vi {\n    volume 80%\n}\nuse Flute as flute\n\n" + strings.Replace(piece, "^", "flute.", 1)},
	} {
		text, items := ask(c.text)
		if got := write(t, text, items, c.take); got != c.want {
			t.Errorf("%q in\n%s\ngives\n%s", c.take, c.text, got)
		}
		for _, i := range items {
			if strings.Contains(i.Label, "Never") || i.Label == "violin." {
				t.Errorf("%q offers %s", c.text, i.Label)
			}
		}
	}
	// The same with one click, for a name that is written already.
	for text, want := range map[string]string{
		"use Soft as so\n\ncomposition Song {\n    measure 1 { so. C4 whole }\n}\n":   "use \"lib/my-sounds\" as mySounds\nuse Soft as so\n\ncomposition Song {\n    measure 1 { so. C4 whole }\n}\n",
		"use Violin as vi\n\ncomposition Song {\n    measure 1 { vi. Leap(C4) }\n}\n": "use \"lib/basic\"\nuse Violin as vi\n\ncomposition Song {\n    measure 1 { vi. basic.Leap(C4) }\n}\n",
	} {
		uri := e.open(filepath.Join(folder, "fix"+strconv.Itoa(len(text))+".muse"), text)
		var actions []codeAction
		e.ask("textDocument/codeAction", object{"textDocument": object{"uri": uri}, "context": object{"diagnostics": e.mistakes(uri, 1)}}, &actions)
		found := false
		for _, a := range actions {
			if strings.HasPrefix(a.Title, "Add use ") {
				found = true
				if got := changed(text, a.Edit.Changes[uri]); got != want {
					t.Errorf("the correction gives\n%s", got)
				}
			}
		}
		if !found {
			t.Errorf("no correction for\n%s", text)
		}
	}
}
