//go:build js

// Musica-web is Musica for the editor on the website. It has the checker, the language server and
// the export, but not the audio engine, which is another program. It runs in a worker of the
// browser. See editors/web.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"syscall/js"

	"musicalang/internal/lsp"
	"musicalang/internal/web"
)

// toEditor gives each message of the language server to the page. The server writes a whole
// message at once.
type toEditor struct{ hear js.Value }

func (e toEditor) Write(b []byte) (int, error) {
	if _, body, ok := bytes.Cut(b, []byte("\r\n\r\n")); ok {
		e.hear.Invoke(string(body))
	}
	return len(b), nil
}

func main() {
	page := js.Global().Get("musica")

	// A function that the page calls must not wait, so all work happens beside it. The queues are
	// much longer than what someone can type before the work is done.
	messages := make(chan string, 1<<16)
	in, write := io.Pipe()
	go func() {
		for m := range messages {
			_, _ = fmt.Fprintf(write, "Content-Length: %d\r\n\r\n%s", len(m), m)
		}
	}()
	page.Set("tell", js.FuncOf(func(_ js.Value, args []js.Value) any {
		messages <- args[0].String()
		return nil
	}))

	type question struct {
		id         int
		kind, text string
	}
	questions := make(chan question, 1<<16)
	page.Set("ask", js.FuncOf(func(_ js.Value, args []js.Value) any {
		questions <- question{args[0].Int(), args[1].String(), args[2].String()}
		return nil
	}))
	go func() {
		a := &answers{}
		for q := range questions {
			result, err := a.safely(q.kind, q.text)
			if err != nil {
				page.Call("answer", q.id, nil, err.Error())
				continue
			}
			page.Call("answer", q.id, result, nil)
		}
	}()

	page.Call("ready")
	if err := lsp.Serve(in, toEditor{page.Get("hear")}, lsp.Options{Version: "web", Silent: true, Log: os.Stderr}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// answers keeps the last piece, because its paper comes back after the browser has drawn it.
type answers struct{ piece *web.Piece }

// safely keeps the editor alive after a mistake in Musica itself.
func (a *answers) safely(kind, text string) (result any, err error) {
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, "internal mistake:", e)
			err = fmt.Errorf("Musica made a mistake here") //nolint:staticcheck // a sentence for the user
		}
	}()
	return a.answer(kind, text)
}

func (a *answers) answer(kind, text string) (any, error) {
	switch kind {
	case "words":
		return pack(web.Words(text))
	case "sounding":
		if a.piece == nil {
			return "[]", nil
		}
		return pack(a.piece.Sounding(text))
	}
	var w web.Wish
	if err := json.Unmarshal([]byte(text), &w); err != nil {
		return nil, err
	}
	if kind == "piece" {
		a.piece = web.New(w)
		return pack(a.piece)
	}
	b, err := web.Export(w, kind)
	if err != nil {
		return nil, err
	}
	out := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(out, b)
	return out, nil
}

func pack(v any) (any, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
