// Package musicxml reads and writes MusicXML files as a tree of elements. What the elements
// mean is in internal/export/musicxml and internal/importer.
package musicxml

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Node is an element with its attributes. It has either text or other elements inside.
type Node struct {
	Name string
	Attr []Attr
	Text string
	Kids []*Node
}

// Attr is an attribute, such as number="1".
type Attr struct{ Name, Value string }

// El makes an element. Each of inside is a *Node, an Attr, a string, a number, or nil, which
// is left out.
func El(name string, inside ...any) *Node {
	n := &Node{Name: name}
	return n.Add(inside...)
}

// Add puts more into an element.
func (n *Node) Add(inside ...any) *Node {
	for _, x := range inside {
		switch x := x.(type) {
		case nil:
		case *Node:
			if x != nil {
				n.Kids = append(n.Kids, x)
			}
		case []*Node:
			n.Kids = append(n.Kids, x...)
		case Attr:
			n.Attr = append(n.Attr, x)
		default:
			n.Text += fmt.Sprint(x)
		}
	}
	return n
}

// Get finds the first element at a path such as "pitch/step", or nil.
func (n *Node) Get(where string) *Node {
	for name := range strings.SplitSeq(where, "/") {
		var next *Node
		if n != nil {
			for _, k := range n.Kids {
				if k.Name == name {
					next = k
					break
				}
			}
		}
		n = next
	}
	return n
}

// All lists the elements inside with a name.
func (n *Node) All(name string) (out []*Node) {
	if n != nil {
		for _, k := range n.Kids {
			if k.Name == name {
				out = append(out, k)
			}
		}
	}
	return out
}

// Has reports whether there is an element at a path.
func (n *Node) Has(where string) bool { return n.Get(where) != nil }

// Say is the text at a path, without the space around it.
func (n *Node) Say(where string) string {
	if n = n.Get(where); n == nil {
		return ""
	}
	return strings.TrimSpace(n.Text)
}

// Int is the number at a path, or other if there is none.
func (n *Node) Int(where string, other int) int {
	if v, err := strconv.Atoi(n.Say(where)); err == nil {
		return v
	}
	return other
}

// Is gives an attribute, or "".
func (n *Node) Is(name string) string {
	if n != nil {
		for _, a := range n.Attr {
			if a.Name == name {
				return a.Value
			}
		}
	}
	return ""
}

const head = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE score-partwise PUBLIC "-//Recordare//DTD MusicXML 4.0 Partwise//EN" "http://www.musicxml.org/dtds/partwise.dtd">
`

// Write writes a whole file.
func Write(w io.Writer, n *Node) error {
	b := bufio.NewWriter(w)
	_, _ = b.WriteString(head)
	n.write(b, "")
	return b.Flush()
}

func (n *Node) write(b *bufio.Writer, space string) {
	_, _ = b.WriteString(space + "<" + n.Name)
	for _, a := range n.Attr {
		_, _ = b.WriteString(" " + a.Name + `="`)
		_ = xml.EscapeText(b, []byte(a.Value))
		_ = b.WriteByte('"')
	}
	switch {
	case len(n.Kids) > 0:
		_, _ = b.WriteString(">\n")
		for _, k := range n.Kids {
			k.write(b, space+" ")
		}
		_, _ = b.WriteString(space + "</" + n.Name + ">\n")
	case n.Text != "":
		_ = b.WriteByte('>')
		_ = xml.EscapeText(b, []byte(n.Text))
		_, _ = b.WriteString("</" + n.Name + ">\n")
	default:
		_, _ = b.WriteString("/>\n")
	}
}

// Files come from strangers, so these limits keep a small file from filling the memory.
const (
	maxBytes = 64 << 20
	maxNodes = 5_000_000
	maxDepth = 60
)

var errLarge = errors.New("the file is too large")

// Read reads a file: plain MusicXML, or the compressed kind that ends with .mxl.
func Read(data []byte) (*Node, error) {
	if bytes.HasPrefix(data, []byte("PK")) {
		var err error
		if data, err = unpack(data); err != nil {
			return nil, err
		}
	}
	if len(data) > maxBytes {
		return nil, errLarge
	}
	return parse(data)
}

func parse(data []byte) (*Node, error) {
	d := xml.NewDecoder(bytes.NewReader(plain(data)))
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "utf-8", "utf-16", "us-ascii": // already changed by plain
			return in, nil
		case "iso-8859-1", "latin1", "windows-1252":
			text, err := io.ReadAll(in)
			out := make([]rune, len(text))
			for i, c := range text {
				out[i] = rune(c)
			}
			return strings.NewReader(string(out)), err
		}
		return nil, fmt.Errorf("the file uses the alphabet %q, which Musica does not know", charset)
	}
	// Go's decoder never opens other files, and knows no entities but the five of XML.
	var open []*Node
	var texts []*strings.Builder // of the open elements
	var root *Node
	count := 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("this is not a correct XML file: %w", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			if count++; count > maxNodes || len(open) > maxDepth {
				return nil, errLarge
			}
			n := &Node{Name: t.Name.Local}
			for _, a := range t.Attr {
				n.Attr = append(n.Attr, Attr{a.Name.Local, a.Value})
			}
			if len(open) == 0 {
				if root != nil {
					return nil, errors.New("this is not a correct XML file")
				}
				root = n
			} else {
				up := open[len(open)-1]
				up.Kids = append(up.Kids, n)
			}
			open, texts = append(open, n), append(texts, &strings.Builder{})
		case xml.EndElement:
			last := len(open) - 1
			if len(open[last].Kids) == 0 {
				open[last].Text = texts[last].String()
			}
			open, texts = open[:last], texts[:last]
		case xml.CharData:
			if len(open) > 0 {
				texts[len(open)-1].Write(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("the file is empty")
	}
	return root, nil
}

// plain turns UTF-16, which some programs write, into UTF-8.
func plain(data []byte) []byte {
	big := bytes.HasPrefix(data, []byte{0xFE, 0xFF})
	if !big && !bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
		return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 2; i+1 < len(data); i += 2 {
		if big {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	return []byte(string(utf16.Decode(units)))
}

// unpack finds the music in an .mxl file, which is a zip.
func unpack(data []byte) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("the .mxl file is damaged: %w", err)
	}
	read := func(name string) ([]byte, error) {
		for _, f := range z.File {
			if f.Name != name {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("the .mxl file is damaged: %w", err)
			}
			defer func() { _ = r.Close() }()
			text, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
			if err == nil && len(text) > maxBytes {
				err = errLarge
			}
			return text, err
		}
		return nil, fmt.Errorf("the .mxl file has no %s", name)
	}
	if list, err := read("META-INF/container.xml"); err == nil {
		if tree, err := parse(list); err == nil {
			for _, f := range tree.Get("rootfiles").All("rootfile") {
				kind := f.Is("media-type")
				if kind == "" || strings.Contains(kind, "musicxml") {
					return read(f.Is("full-path"))
				}
			}
		}
	}
	for _, f := range z.File { // some programs forget the list
		if e := path.Ext(f.Name); (e == ".xml" || e == ".musicxml") && !strings.HasPrefix(f.Name, "META-INF/") {
			return read(f.Name)
		}
	}
	return nil, errors.New("the .mxl file has no music in it")
}
