// Package lsp is the language server: it helps an editor while someone writes a piece. It
// speaks the Language Server Protocol, so any editor that knows the protocol can use it.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/project"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// pause is how long the server waits after a change before it checks, so that fast typing
// does not check every letter.
const pause = 25 * time.Millisecond

// Options say how the server runs.
type Options struct {
	Version string
	Silent  bool // play without speakers, for tests
	Log     io.Writer
}

type server struct {
	*conn
	Options
	log         *log.Logger
	ready       bool
	ended       bool // the editor said goodbye
	files       map[string]*file
	folders     []string
	playability bool
	playLinks   bool // the editor knows the command musica.playPart
	watch       bool // the editor can tell when files change
	markdown    bool // the editor can show examples in colour
	due         time.Time
	later       chan func() // work from other goroutines, done one at a time
	player      playing
	started     int               // counts the requests of which only the newest matters
	turns       map[string]int    // the newest of them for each file
	parsed      map[string]parsed // files beside the last piece, for their names
	stops       map[string]func() // stop a request that is still working, by id
}

// file is a text that is open in the editor.
type file struct {
	uri     string
	name    string // with slashes
	saved   bool   // it has a place on this computer
	version int
	text    string
	checked *studio.Checked // of this text, or nil
	reads   []reading       // what checked is made of, besides the text
	unsure  bool            // what was read may have changed since
	advice  *advice         // about checked, or nil
	names   *names          // of this text, or nil
	before  *names          // the last ones, for a text that is not clear
	shown   bool            // its mistakes were sent
}

// reading is what the check got when it asked for another file, also if there was none.
type reading struct{ name, text, problem string }

// advice is what musica lint says with the settings of a project.
type advice struct {
	set  *project.Project
	list []diag.Diagnostic
}

// Serve talks to an editor until it says goodbye or is gone.
func Serve(in io.Reader, out io.Writer, o Options) error {
	if o.Log == nil {
		o.Log = io.Discard
	}
	s := &server{
		conn: &conn{in: bufio.NewReaderSize(in, 1<<16), out: out}, Options: o, log: log.New(o.Log, "", 0),
		files: map[string]*file{}, playability: true, player: playing{volume: 1}, later: make(chan func()), stops: map[string]func(){}, turns: map[string]int{},
	}
	s.player.gone = make(chan struct{})
	defer s.close()
	messages := make(chan *message)
	failed := make(chan error, 1)
	go func() {
		for {
			m, err := s.read()
			if err != nil {
				failed <- err
				return
			}
			select {
			case messages <- m:
			case <-s.player.gone:
				return
			}
		}
	}()
	for {
		var due <-chan time.Time
		if !s.due.IsZero() {
			due = time.After(time.Until(s.due))
		}
		select {
		case m := <-messages:
			if m.Method == "exit" {
				if !s.ended {
					return errors.New("the editor left without saying goodbye")
				}
				return nil
			}
			s.handle(m)
		case do := <-s.later:
			_ = s.safely(do)
		case <-due:
			s.due = time.Time{}
			_ = s.safely(s.showMistakes)
		case err := <-failed:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *server) close() {
	for _, stop := range s.stops {
		stop()
	}
	close(s.player.gone)
	s.player.halt()
}

// do hands work to the main loop. It gives up when the server ends.
func (s *server) do(work func()) {
	select {
	case s.later <- work:
	case <-s.player.gone:
	}
}

// safely keeps the server alive after a mistake in Musica itself. The editor would start it
// again, but the music would stop and the mistake would look like one of the user.
func (s *server) safely(do func()) (err error) {
	defer func() {
		if e := recover(); e != nil {
			s.log.Printf("internal mistake: %v\n%s", e, debug.Stack())
			err = &problem{internal, "Musica made a mistake here. The log has the details."}
		}
	}()
	do()
	return nil
}

func (s *server) handle(m *message) {
	if m.Method == "" {
		return // an answer to a request of ours; none of them matters
	}
	var p params
	if len(m.Params) > 0 && m.Method != "initialize" && m.Method != "workspace/didChangeConfiguration" {
		if err := json.Unmarshal(m.Params, &p); err != nil {
			if m.ID != nil {
				s.answer(m.ID, nil, &problem{badParams, err.Error()})
			}
			return
		}
	}
	if m.ID == nil {
		_ = s.safely(func() { s.notification(m, p) })
		return
	}
	if !s.ready && m.Method != "initialize" {
		s.answer(m.ID, nil, &problem{notReady, "the server has not started"})
		return
	}
	if s.ended {
		s.answer(m.ID, nil, &problem{badRequest, "the server has ended"})
		return
	}
	var result any
	var err error
	waits := false // the answer comes later
	if broken := s.safely(func() { result, waits, err = s.request(m, p) }); broken != nil {
		err = broken
	}
	if !waits || err != nil {
		s.answer(m.ID, result, err)
	}
}

func (s *server) notification(m *message, p params) {
	uri := p.TextDocument.URI
	switch m.Method {
	case "initialized":
		if s.watch {
			s.write(&message{ID: json.RawMessage(`"watch"`), Method: "client/registerCapability", Params: encode(object{
				"registrations": []object{{"id": "files", "method": "workspace/didChangeWatchedFiles", "registerOptions": object{
					"watchers": []object{{"globPattern": "**/*.muse"}, {"globPattern": "**/" + project.Name}},
				}}},
			})})
		}
	case "textDocument/didOpen":
		name, saved := fileName(uri)
		s.files[uri] = &file{uri: uri, name: name, saved: saved, version: p.TextDocument.Version, text: p.TextDocument.Text}
		s.changed(nil)
	case "textDocument/didChange":
		f := s.files[uri]
		if f == nil {
			return
		}
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				f.text = c.Text
				continue
			}
			at := source.New("", f.text)
			from, to := offset(at, c.Range.Start), offset(at, c.Range.End)
			if from > to {
				from, to = to, from
			}
			f.text = f.text[:from] + c.Text + f.text[to:]
		}
		f.version = p.TextDocument.Version
		s.changed(f)
	case "textDocument/didClose":
		delete(s.files, uri)
		s.notify("textDocument/publishDiagnostics", object{"uri": uri, "diagnostics": []diagnostic{}})
		s.changed(nil)
	case "textDocument/didSave", "workspace/didChangeWatchedFiles":
		s.changed(nil)
	case "workspace/didChangeConfiguration":
		var c struct {
			Settings struct {
				Musica options `json:"musica"`
			} `json:"settings"`
		}
		if json.Unmarshal(m.Params, &c) == nil {
			s.set(c.Settings.Musica)
			s.changed(nil)
		}
	case "musica/volume":
		var v struct {
			Volume *float64 `json:"volume"`
		}
		if json.Unmarshal(m.Params, &v) == nil && v.Volume != nil {
			s.setVolume(*v.Volume)
		}
	case "musica/seek":
		var to struct {
			Seconds *float64 `json:"seconds"`
		}
		if json.Unmarshal(m.Params, &to) == nil && to.Seconds != nil {
			s.seek(*to.Seconds)
		}
	case "$/cancelRequest":
		if stop := s.stops[string(encode(p.ID))]; stop != nil {
			stop()
		}
	}
}

type object map[string]any

// options are the settings that the user can change in the editor.
type options struct {
	Playability *bool `json:"playability"`
	PlayLinks   *bool `json:"playLinks"`
}

func (s *server) set(o options) {
	if o.Playability != nil {
		s.playability = *o.Playability
	}
	if o.PlayLinks != nil {
		s.playLinks = *o.PlayLinks
	}
}

// changed is called when one file has a new text, or with nil when any other file may be
// different, also on the disk. What was worked out from other files is then looked at again.
func (s *server) changed(one *file) {
	for _, f := range s.files {
		f.names = nil
		if f == one {
			f.checked = nil
		} else if one != nil && f.checked != nil && len(f.reads) == 0 {
			continue
		}
		f.unsure, f.shown = true, false
	}
	s.due = time.Now().Add(pause)
}

func (s *server) request(m *message, p params) (result any, waits bool, err error) {
	switch m.Method {
	case "initialize":
		result, err = s.initialize(m.Params)
		return result, false, err
	case "shutdown":
		s.ended = true
		s.player.halt()
		return nil, false, nil
	case "musica/stop":
		s.stopMusic()
		return nil, false, nil
	case "musica/instruments":
		result, err = s.instruments()
		return result, false, err
	case "musica/getInstruments":
		return nil, true, s.getInstruments(m)
	case "musica/updateInstruments":
		return nil, true, s.updateInstruments(m)
	case "musica/removeInstruments":
		return nil, true, s.removeInstruments(m)
	case "musica/removeUnused":
		return nil, true, s.removeUnused(m)
	case "musica/import":
		return nil, true, s.importMusic(m)
	case "musica/models":
		result, err = listModels()
		return result, false, err
	case "musica/getModel":
		return nil, true, s.getModel(m)
	case "musica/removeModel":
		return nil, true, s.removeModel(m)
	}
	f := s.files[p.TextDocument.URI]
	if f == nil {
		if strings.HasPrefix(m.Method, "textDocument/") || strings.HasPrefix(m.Method, "musica/") {
			return nil, false, &problem{badParams, "this file is not open"}
		}
		return nil, false, &problem{noMethod, "Musica does not know " + m.Method}
	}
	switch m.Method {
	case "textDocument/formatting":
		return s.tidy(f), false, nil
	case "textDocument/completion":
		return s.complete(f, p.Position), false, nil
	case "textDocument/hover":
		if h := s.explain(f, p.Position); h != nil {
			return h, false, nil
		}
		return nil, false, nil
	case "textDocument/definition":
		return s.definition(f, p.Position), false, nil
	case "textDocument/references":
		return s.references(f, p.Position, p.Context.IncludeDeclaration), false, nil
	case "textDocument/documentHighlight":
		return s.highlights(f, p.Position), false, nil
	case "textDocument/prepareRename":
		r, err := s.canRename(f, p.Position)
		return r, false, err
	case "textDocument/rename":
		e, err := s.rename(f, p.Position, p.NewName)
		return e, false, err
	case "textDocument/codeAction":
		return s.fixes(f, p.Context.Diagnostics), false, nil
	case "textDocument/documentSymbol":
		return outline(s.check(f).File), false, nil
	case "textDocument/codeLens":
		return s.links(f), false, nil
	case "musica/beats":
		return s.beats(f, p.Position), false, nil
	case "musica/nextMeasure":
		r, err := s.nextMeasure(f, p.Position)
		return r, false, err
	case "musica/note":
		r, err := s.note(f, m.Params)
		return r, false, err
	case "musica/change":
		r, err := s.change(f, m.Params)
		return r, false, err
	case "musica/music":
		c := s.check(f)
		if !c.Fine() {
			return object{"music": nil}, false, nil
		}
		return object{"music": c.Music}, false, nil
	case "musica/score":
		return nil, true, s.score(f, m)
	case "musica/styles":
		r, err := s.styles(f)
		return r, false, err
	case "musica/deep":
		return nil, true, s.deep(f, m)
	case "musica/play":
		return nil, true, s.play(f, m)
	case "musica/soundReady":
		return nil, true, s.soundReady(f, m)
	case "musica/saveSound":
		return nil, true, s.saveSound(f, m)
	case "musica/packages":
		return nil, true, s.packages(f, m)
	case "musica/addPackage":
		return nil, true, s.addPackage(f, m)
	case "musica/fetchPackages":
		return nil, true, s.fetchPackages(f, m)
	case "musica/removePackage":
		return nil, true, s.removePackage(f, m)
	case "musica/usePackage":
		r, err := s.usePackage(f, m)
		return r, false, err
	case "musica/settings":
		r, err := s.settings(f)
		return r, false, err
	case "musica/set":
		r, err := s.setOne(f, m.Params)
		return r, false, err
	case "musica/getSounds":
		return nil, true, s.getSounds(f, m)
	}
	return nil, false, &problem{noMethod, "Musica does not know " + m.Method}
}

func (s *server) initialize(raw json.RawMessage) (any, error) {
	var p struct {
		RootURI          string `json:"rootUri"`
		WorkspaceFolders []struct {
			URI string `json:"uri"`
		} `json:"workspaceFolders"`
		Options      options `json:"initializationOptions"`
		Capabilities struct {
			Workspace struct {
				Watch struct {
					Dynamic bool `json:"dynamicRegistration"`
				} `json:"didChangeWatchedFiles"`
			} `json:"workspace"`
			Text struct {
				Hover struct {
					Formats []string `json:"contentFormat"`
				} `json:"hover"`
			} `json:"textDocument"`
		} `json:"capabilities"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, &problem{badParams, err.Error()}
		}
	}
	for _, f := range p.WorkspaceFolders {
		if name, ok := fileName(f.URI); ok {
			s.folders = append(s.folders, name)
		}
	}
	if len(s.folders) == 0 {
		if name, ok := fileName(p.RootURI); ok {
			s.folders = append(s.folders, name)
		}
	}
	s.set(p.Options)
	s.markdown = slices.Contains(p.Capabilities.Text.Hover.Formats, "markdown")
	s.watch = p.Capabilities.Workspace.Watch.Dynamic
	s.ready = true
	return object{
		"serverInfo": object{"name": "musica", "version": s.Version},
		"capabilities": object{
			"textDocumentSync":           object{"openClose": true, "change": 2, "save": true},
			"documentFormattingProvider": true,
			"completionProvider":         object{"triggerCharacters": []string{".", `"`}},
			"hoverProvider":              true,
			"definitionProvider":         true,
			"referencesProvider":         true,
			"documentHighlightProvider":  true,
			"documentSymbolProvider":     true,
			"renameProvider":             object{"prepareProvider": true},
			"codeLensProvider":           object{},
			"codeActionProvider":         object{"codeActionKinds": []string{"quickfix"}},
			"experimental":               object{"musicaMusic": true, "musicaPlay": true, "museScore": true, "musicaSave": true, "musicaDeep": true},
		},
	}, nil
}

// ---- Files ----

// fileName turns file:///b%3A/song.muse into B:/song.muse. For a text that was never saved
// it returns its title and false.
func fileName(uri string) (name string, saved bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		_, name, _ := strings.Cut(uri, ":")
		return strings.TrimLeft(name, "/"), false
	}
	name = u.Path
	if u.Host != "" {
		name = "//" + u.Host + name
	}
	if runtime.GOOS == "windows" && len(name) > 2 && name[0] == '/' && name[2] == ':' {
		name = strings.ToUpper(name[1:2]) + name[2:]
	}
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(name))), true
}

// address is the opposite of fileName. An open file keeps the address that the editor gave.
func (s *server) address(name string) string {
	if f := s.open(name); f != nil {
		return f.uri
	}
	u := url.URL{Scheme: "file", Path: name}
	if rest, ok := strings.CutPrefix(name, "//"); ok {
		host, share, _ := strings.Cut(rest, "/")
		u.Host, u.Path = host, "/"+share
	} else if !strings.HasPrefix(name, "/") {
		u.Path = "/" + name
	}
	return u.String()
}

func (s *server) open(name string) *file {
	for _, f := range s.files {
		if f.name == name || f.saved && runtime.GOOS == "windows" && strings.EqualFold(f.name, name) {
			return f
		}
	}
	return nil
}

func (s *server) openText(name string) (string, bool) {
	if f := s.open(name); f != nil && f.saved {
		return f.text, true
	}
	return "", false
}

// load reads the files that a piece uses, first from the editor.
func (s *server) load(f *file, open studio.Open) sema.Load {
	if !f.saved {
		return func(string) (string, error) { return "", errors.New("the piece has no folder yet") }
	}
	return studio.Loader(f.name, open)
}

func (s *server) check(f *file) *studio.Checked {
	if f.checked != nil && f.unsure && !s.current(f) {
		f.checked = nil
	}
	f.unsure = false
	if f.checked == nil {
		f.reads, f.advice = nil, nil
		load := s.load(f, s.openText)
		f.checked = studio.Compile(f.name, f.text, func(name string) (string, error) {
			text, err := load(name)
			f.reads = append(f.reads, readingOf(name, text, err))
			return text, err
		})
	}
	return f.checked
}

func readingOf(name, text string, err error) reading {
	if err != nil {
		return reading{name: name, problem: "no file: " + err.Error()}
	}
	return reading{name: name, text: text}
}

// current reports whether a check would read the same as the last time. Reading again is much
// faster than checking, and it also notices what other programs did.
func (s *server) current(f *file) bool {
	load := s.load(f, s.openText)
	return !slices.ContainsFunc(f.reads, func(old reading) bool {
		text, err := load(old.name)
		return readingOf(old.name, text, err) != old
	})
}

// ---- Places ----

// offset is the byte that a position of the editor means. Places outside the text become
// the nearest one inside.
func offset(f *source.File, p position) int {
	if p.Line < 0 {
		return 0
	}
	start, ok := f.LineStart(p.Line + 1)
	if !ok {
		return len(f.Text)
	}
	units := 0
	line := f.LineText(p.Line + 1)
	for i, r := range line {
		if units >= p.Character {
			return start + i
		}
		units += max(utf16.RuneLen(r), 1)
	}
	return start + len(line)
}

func where(f *source.File, at int) position {
	line := f.Line(at)
	start, _ := f.LineStart(line)
	units := 0
	for text := f.Text[start:at]; text != ""; {
		r, size := utf8.DecodeRuneInString(text)
		units += max(utf16.RuneLen(r), 1)
		text = text[size:]
	}
	return position{line - 1, units}
}

func rangeOf(f *source.File, s source.Span) textRange {
	return textRange{where(f, s.Start), where(f, s.End)}
}

// ---- Mistakes ----

func (s *server) showMistakes() {
	for _, uri := range sortedKeys(s.files) {
		f := s.files[uri]
		if f.shown {
			continue
		}
		f.shown = true
		s.notify("textDocument/publishDiagnostics", object{"uri": uri, "version": f.version, "diagnostics": s.mistakes(f)})
	}
}

// mistakes are those that musica check and musica lint find.
func (s *server) mistakes(f *file) []diagnostic {
	c := s.check(f)
	all := &diag.List{}
	for _, d := range c.Diags.Sorted() {
		all.Add(d)
	}
	out := []diagnostic{}
	if f.saved {
		set, err := project.Find(filepath.Dir(f.name))
		if err != nil {
			x := diagnostic{Severity: 1, Source: "musica", Message: diag.Clean(err.Error())}
			if bad, ok := errors.AsType[*project.Mistake](err); ok {
				x.Code = bad.Code
				x.Related = []related{{s.location(bad.File, bad.Span), diag.Clean(bad.Message)}}
			}
			out = append(out, x)
		} else if c.Fine() && s.playability {
			f.lint(set, all)
		}
	} else if c.Fine() && s.playability {
		f.lint(&project.Project{}, all)
	}
	for _, d := range all.Sorted() {
		out = append(out, s.diagnostic(c, d))
	}
	return out
}

// lint adds the advice about a checked file. It is worked out again only for other settings.
func (f *file) lint(set *project.Project, to *diag.List) {
	if f.advice == nil || !reflect.DeepEqual(f.advice.set, set) {
		found := &diag.List{}
		studio.Lint(f.checked.Music, set, found)
		f.advice = &advice{set, found.Sorted()}
	}
	for _, d := range f.advice.list {
		to.Add(d)
	}
}

func (s *server) diagnostic(c *studio.Checked, d diag.Diagnostic) diagnostic {
	here := c.File.Source
	x := diagnostic{Severity: map[diag.Severity]int{diag.Error: 1, diag.Warning: 2, diag.Info: 3}[d.Severity], Code: d.Code, Source: "musica"}
	lines := []string{d.Message}
	for _, more := range []string{d.Where, d.Why} {
		if more != "" {
			lines = append(lines, more)
		}
	}
	if d.Help != "" {
		lines = append(lines, "Try: "+d.Help)
	}
	if d.File == here {
		x.Range = rangeOf(here, d.Span)
		if d.Help != "" {
			x.Data = &fixData{Help: d.Help}
			if f := d.Fix; f != nil {
				x.Data.Fix = &fix{f.Title, f.Span.Start - d.Span.Start, here.Text[f.Span.Start:f.Span.End], f.Text, f.Best}
			}
		}
		for _, also := range d.Also {
			x.Related = append(x.Related, related{s.location(also.File, also.Span), diag.Clean(also.Label)})
		}
		if d.From != nil && d.From.File == here && here.Line(d.From.Span.Start) != here.Line(d.Span.Start) {
			x.Related = append(x.Related, related{s.location(here, d.From.Span), "Used here"})
		}
	} else {
		// The mistake is in a file that this one uses. Show it where that file is used.
		x.Range = rangeOf(here, s.wayTo(c, d))
		lines[0] = fmt.Sprintf("In %s, line %d: %s", filepath.Base(d.File.Name), d.Line(), d.Message)
		x.Related = []related{{s.location(d.File, d.Span), d.Message}}
	}
	for i := range lines {
		lines[i] = diag.Clean(lines[i])
	}
	x.Message = strings.Join(lines, "\n")
	return x
}

func (s *server) location(f *source.File, at source.Span) location {
	return location{s.address(f.Name), rangeOf(f, at)}
}

func here(c *studio.Checked) string { return c.File.Source.Name }

// wayTo is the place in a file that leads to a mistake in another one: the pattern that was
// used, or the line that uses the file, perhaps by way of others.
func (s *server) wayTo(c *studio.Checked, d diag.Diagnostic) source.Span {
	if d.From != nil && d.From.File == c.File.Source {
		return d.From.Span
	}
	first := source.Span{}
	for _, x := range c.File.Decls {
		if u, ok := x.(*syntax.Use); ok && u.File {
			if first == (source.Span{}) {
				first = u.What.Span
			}
			inside, short := sema.InPackage(u.What.Text)
			if strings.HasSuffix(d.File.Name, "/"+strings.TrimPrefix(u.What.Text, "./")+".muse") || short && strings.HasSuffix(d.File.Name, "/"+inside) {
				return u.What.Span
			}
			if folder := path.Join(path.Dir(here(c)), u.What.Text) + "/"; strings.HasPrefix(d.File.Name, folder) {
				first = u.What.Span
			}
		}
	}
	return first
}

// tidy is musica fmt. A file with mistakes in its words stays as it is.
func (s *server) tidy(f *file) []textEdit {
	diags := &diag.List{}
	src := source.New(f.name, f.text)
	tree := syntax.Parse(src, diags)
	if diags.Errors() > 0 {
		return []textEdit{}
	}
	text := format.File(tree)
	if text == strings.ReplaceAll(src.Text, "\r\n", "\n") {
		return []textEdit{}
	}
	return []textEdit{{rangeOf(src, source.Span{End: len(src.Text)}), text}}
}

// tree gives the tree of a file for its names: from the editor, or from the disk. A file on
// the disk must be in folder, also after following links.
func (s *server) tree(folder, name string) *syntax.File {
	if f := s.open(name); f != nil {
		return s.check(f).File
	}
	return parse(folder, name)
}

// parse reads a file that is not open. It must stay in the folder.
func parse(folder, name string) *syntax.File {
	inside, err := filepath.Rel(folder, name)
	if err != nil {
		return nil
	}
	text, err := studio.ReadInside(folder, inside)
	if err != nil {
		return nil
	}
	return syntax.Parse(source.New(name, text), &diag.List{})
}
