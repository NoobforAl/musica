package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"musicalang/internal/source"
)

// editor stands in for a real one.
type editor struct {
	t      testing.TB
	c      *conn
	log    *safeLog
	id     int
	texts  map[string]string
	kept   []*message // notifications that nobody waited for yet
	closed chan error
	in     chan *message
}

type safeLog struct {
	mu sync.Mutex
	bytes.Buffer
}

func (l *safeLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Buffer.Write(p)
}

func (l *safeLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Buffer.String()
}

func start(t testing.TB, folder string) *editor {
	fromEditor, toServer := io.Pipe()
	fromServer, toEditor := io.Pipe()
	e := &editor{t: t, log: &safeLog{}, texts: map[string]string{}, closed: make(chan error, 1), in: make(chan *message, 1000)}
	e.c = &conn{in: bufio.NewReader(fromServer), out: toServer}
	go func() {
		e.closed <- Serve(fromEditor, toEditor, Options{Version: "test", Silent: true, Log: e.log})
		_ = toEditor.Close()
	}()
	go func() {
		defer close(e.in)
		for {
			m, err := e.c.read()
			if err != nil {
				return
			}
			e.in <- m
		}
	}()
	e.ask("initialize", object{"rootUri": uriOf(folder)}, nil)
	e.c.notify("initialized", object{})
	t.Cleanup(func() {
		e.ask("shutdown", nil, nil)
		e.c.notify("exit", nil)
		if err := <-e.closed; err != nil {
			t.Error("the server ended with", err)
		}
		if text := e.log.String(); text != "" {
			t.Error("the server wrote a log:\n" + text)
		}
	})
	return e
}

func uriOf(name string) string { return (&server{}).address(filepath.ToSlash(name)) }

func (e *editor) next(what string) *message {
	select {
	case m, ok := <-e.in:
		if !ok {
			e.t.Fatal("the server is gone while waiting for ", what, "\n", e.log.String())
		}
		return m
	case <-time.After(30 * time.Second):
		e.t.Fatal("waited too long for ", what, "\n", e.log.String())
	}
	return nil
}

// try sends a request and waits for its answer.
func (e *editor) try(method string, params, result any) *problem {
	e.t.Helper()
	e.id++
	id := json.RawMessage(fmt.Sprint(e.id))
	e.c.write(&message{ID: id, Method: method, Params: encode(params)})
	for {
		m := e.next(method)
		if m.Method != "" {
			e.kept = append(e.kept, m)
			continue
		}
		if string(m.ID) != string(id) {
			e.t.Fatalf("an answer to %s, not %s", m.ID, id)
		}
		if m.Error != nil {
			return m.Error
		}
		if result != nil {
			if err := json.Unmarshal(m.Result, result); err != nil {
				e.t.Fatal(err)
			}
		}
		return nil
	}
}

func (e *editor) ask(method string, params, result any) {
	e.t.Helper()
	if p := e.try(method, params, result); p != nil {
		e.t.Fatalf("%s: %s", method, p.Message)
	}
}

func (e *editor) open(name, text string) string {
	uri := uriOf(name)
	e.texts[uri] = text
	e.c.notify("textDocument/didOpen", object{"textDocument": object{"uri": uri, "languageId": "musica", "version": 1, "text": text}})
	return uri
}

func (e *editor) read(name string) string {
	e.t.Helper()
	text, err := os.ReadFile(name)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.open(name, string(text))
}

// change replaces a part of the text, as when someone types.
func (e *editor) change(uri string, version, from, to int, text string) {
	src := source.New("", e.texts[uri])
	e.texts[uri] = e.texts[uri][:from] + text + e.texts[uri][to:]
	e.c.notify("textDocument/didChange", object{
		"textDocument":   object{"uri": uri, "version": version},
		"contentChanges": []object{{"range": rangeOf(src, source.Span{Start: from, End: to}), "text": text}},
	})
}

// mistakes waits until the server shows the mistakes of a version.
func (e *editor) mistakes(uri string, version int) []diagnostic {
	e.t.Helper()
	for {
		var m *message
		if len(e.kept) > 0 {
			m, e.kept = e.kept[0], e.kept[1:]
		} else {
			m = e.next("the mistakes of " + uri)
		}
		var p struct {
			URI         string
			Version     int
			Diagnostics []diagnostic
		}
		if m.Method != "textDocument/publishDiagnostics" || json.Unmarshal(m.Params, &p) != nil || p.URI != uri || p.Version != version {
			continue
		}
		return p.Diagnostics
	}
}

// spotOf finds the place of a mark: the text before ^ is where the cursor stands.
func (e *editor) spotOf(uri, around string) object {
	e.t.Helper()
	before, after, _ := strings.Cut(around, "^")
	text := e.texts[uri]
	i := strings.Index(text, before+after)
	if i < 0 {
		e.t.Fatalf("%q is not in the text", around)
	}
	return object{"textDocument": object{"uri": uri}, "position": where(source.New("", text), i+len(before))}
}

// apply makes the changes of an edit, last ones first.
func apply(text string, edits []textEdit) string {
	src := source.New("", text)
	edits = slices.Clone(edits)
	slices.SortStableFunc(edits, func(a, b textEdit) int { return offset(src, b.Range.Start) - offset(src, a.Range.Start) })
	for _, x := range edits {
		text = text[:offset(src, x.Range.Start)] + x.NewText + text[offset(src, x.Range.End):]
	}
	return text
}

func jsonInto(raw json.RawMessage, to any) error { return json.Unmarshal(raw, to) }
