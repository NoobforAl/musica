package main

import (
	"bytes"
	"fmt"
	"html"
	"path"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.Table),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(blocks{}, 1))),
)

// heading is a title inside a page.
type heading struct {
	Level    int
	ID, Text string
}

// render makes HTML from a document. from is its place in the project, which its links count from.
func (s *site) render(from, doc string, p *page) (string, []heading, error) {
	src := []byte(strings.ReplaceAll(doc, "\r\n", "\n"))
	root := markdown.Parser().Parse(text.NewReader(src), parser.WithContext(parser.NewContext(parser.WithIDs(&names{used: map[string]bool{}}))))
	var headings []heading
	err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			id, _ := n.AttributeString("id")
			headings = append(headings, heading{n.Level, string(id.([]byte)), plainText(n, src)})
		case *ast.Link:
			to, err := s.resolve(from, string(n.Destination), p)
			if err != nil {
				return ast.WalkStop, err
			}
			n.Destination = []byte(to)
		case *ast.Image:
			to, err := s.picture(path.Join(path.Dir(from), string(n.Destination)), p)
			if err != nil {
				return ast.WalkStop, err
			}
			n.Destination = []byte(to)
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", from, err)
	}
	var b bytes.Buffer
	err = markdown.Renderer().Render(&b, src, root)
	return b.String(), headings, err
}

// line renders a short text without a paragraph around it.
func (s *site) line(from, doc string, p *page) (string, error) {
	out, _, err := s.render(from, doc, p)
	out = strings.TrimSpace(out)
	return strings.TrimSuffix(strings.TrimPrefix(out, "<p>"), "</p>"), err
}

func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*ast.Text); ok && entering {
			b.Write(t.Segment.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// names gives headings the same address as GitHub, so links work in both places.
type names struct{ used map[string]bool }

func (n *names) Generate(value []byte, _ ast.NodeKind) []byte {
	id := slug(string(value))
	for k := 1; n.used[id]; k++ {
		id = fmt.Sprintf("%s-%d", slug(string(value)), k)
	}
	n.used[id] = true
	return []byte(id)
}

func (n *names) Put(value []byte) { n.used[string(value)] = true }

func slug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(title))
}

// blocks draws code with colours, and tables that can be scrolled on a small screen.
type blocks struct{}

func (blocks) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindFencedCodeBlock, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		f := n.(*ast.FencedCodeBlock)
		var b strings.Builder
		for i := range f.Lines().Len() {
			line := f.Lines().At(i)
			b.Write(line.Value(src))
		}
		body, language := b.String(), string(f.Language(src))
		if language == "musica" || language == "text" && isMusic(body) {
			_, _ = w.WriteString(block(code(body, nil, false), "music"))
		} else {
			_, _ = w.WriteString(block(html.EscapeString(strings.TrimRight(body, "\n")), "plain"))
		}
		return ast.WalkSkipChildren, nil
	})
	r.Register(east.KindTable, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<div class=\"table\" tabindex=\"0\">\n<table>\n")
		} else {
			_, _ = w.WriteString("</table>\n</div>\n")
		}
		return ast.WalkContinue, nil
	})
}
