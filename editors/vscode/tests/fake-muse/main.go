// Command fake-muse stands in for a muse that has a language server, to test the extension
// before the real one exists. A text with WRONG has a mistake; a text with CRASH stops it.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		TextDocument struct {
			URI  string `json:"uri"`
			Text string `json:"text"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Text string `json:"text"`
		} `json:"contentChanges"`
	} `json:"params"`
}

type object map[string]any

func main() {
	switch strings.Join(os.Args[1:], " ") {
	case "version":
		fmt.Println("muse 9.9.9-fake")
	case "help":
		fmt.Println("Usage:\n  muse lsp              Help an editor")
	case "lsp":
		serve(bufio.NewReader(os.Stdin))
	default:
		os.Exit(2)
	}
}

func send(v object) {
	v["jsonrpc"] = "2.0"
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	fmt.Printf("Content-Length: %d\r\n\r\n%s", len(b), b)
}

func read(in *bufio.Reader) (m message, ok bool) {
	size := 0
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return m, false
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if n, found := strings.CutPrefix(line, "Content-Length: "); found {
			size, _ = strconv.Atoi(n)
		}
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(in, body); err != nil {
		return m, false
	}
	return m, json.Unmarshal(body, &m) == nil
}

func serve(in *bufio.Reader) {
	texts := map[string]string{}
	for {
		m, ok := read(in)
		if !ok {
			return
		}
		uri := m.Params.TextDocument.URI
		var result any
		switch m.Method {
		case "initialize":
			result = object{"capabilities": object{
				"textDocumentSync": 1, "documentFormattingProvider": true,
				"experimental": object{"museMusic": true},
			}}
		case "textDocument/didOpen":
			check(texts, uri, m.Params.TextDocument.Text)
		case "textDocument/didChange":
			check(texts, uri, m.Params.ContentChanges[0].Text)
		case "textDocument/formatting":
			start := object{"line": 0, "character": 0}
			result = []object{{"range": object{"start": start, "end": start}, "newText": "// tidy\n"}}
		case "muse/music":
			music := object{"pieces": []object{{
				"name": fmt.Sprintf("Fake %d", len(texts[uri])), "timeline": object{"measures": nil}, "players": nil, "cells": nil,
			}}}
			result = object{"music": music}
			if strings.Contains(texts[uri], "WRONG") {
				result = object{"music": nil}
			}
		case "exit":
			return
		}
		if m.ID != nil && m.Method != "" {
			send(object{"id": m.ID, "result": result})
		}
	}
}

func check(texts map[string]string, uri, text string) {
	texts[uri] = text
	if strings.Contains(text, "CRASH") {
		os.Exit(3)
	}
	found := []object{}
	if at := strings.Index(text, "WRONG"); at >= 0 {
		line := strings.Count(text[:at], "\n")
		from := at - strings.LastIndex(text[:at], "\n") - 1
		found = append(found, object{
			"range":   object{"start": object{"line": line, "character": from}, "end": object{"line": line, "character": from + 5}},
			"message": "This is wrong.", "severity": 1, "code": "E999", "source": "muse",
		})
	}
	send(object{"method": "textDocument/publishDiagnostics", "params": object{"uri": uri, "diagnostics": found}})
}
