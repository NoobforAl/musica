package musicxml

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

const song = `<score-partwise version="4.0"><part id="P1"><note><pitch><step>C</step><octave>4</octave></pitch><lyric> Żó </lyric></note></part></score-partwise>`

func utf16Bytes(order binary.AppendByteOrder, text string) []byte {
	var b []byte
	for _, u := range append([]uint16{0xFEFF}, utf16.Encode([]rune(text))...) {
		b = order.AppendUint16(b, u)
	}
	return b
}

func packed(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := z.Create(files[i])
		if err == nil {
			_, err = w.Write([]byte(files[i+1]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const list = `<container><rootfiles><rootfile full-path="music/song.xml"/></rootfiles></container>`

func TestRead(t *testing.T) {
	for name, data := range map[string][]byte{
		"plain":         []byte(song),
		"UTF-8 mark":    []byte("\uFEFF" + song),
		"UTF-16 little": utf16Bytes(binary.LittleEndian, `<?xml version="1.0" encoding="UTF-16"?>`+song),
		"UTF-16 big":    utf16Bytes(binary.BigEndian, `<?xml version="1.0" encoding="UTF-16"?>`+song),
		"packed":        packed(t, "META-INF/container.xml", list, "other.xml", "<other/>", "music/song.xml", song),
		"no list":       packed(t, "song.musicxml", song),
	} {
		n, err := Read(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		note := n.Get("part/note")
		if n.Is("version") != "4.0" || note.Say("pitch/step") != "C" || note.Int("pitch/octave", 0) != 4 || note.Say("lyric") != "Żó" {
			t.Errorf("%s: wrong contents", name)
		}
	}
	n, err := Read([]byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a>\xe9</a>"))
	if err != nil || n.Text != "é" {
		t.Errorf("Latin-1: %v", err)
	}
}

// Files from strangers give a message. They never read other files or fill the memory.
func TestReadRefuses(t *testing.T) {
	for name, data := range map[string][]byte{
		"nothing":       nil,
		"not closed":    []byte("<a><b></a>"),
		"two roots":     []byte("<a/><b/>"),
		"too deep":      []byte(strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)),
		"other file":    []byte(`<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]><a>&x;</a>`),
		"growing text":  []byte(`<!DOCTYPE a [<!ENTITY x "lol"><!ENTITY y "&x;&x;">]><a>&y;</a>`),
		"alphabet":      []byte(`<?xml version="1.0" encoding="EBCDIC"?><a/>`),
		"damaged zip":   packed(t, "song.xml", song)[:60],
		"empty zip":     packed(t),
		"missing music": packed(t, "META-INF/container.xml", list),
		"large zip":     packed(t, "song.xml", strings.Repeat(" ", maxBytes+1)),
	} {
		if _, err := Read(data); err == nil {
			t.Errorf("%s: no message", name)
		}
	}
}

func TestWrite(t *testing.T) {
	var b bytes.Buffer
	text := `Tom & "Ann" <3`
	if err := Write(&b, El("a", Attr{"name", text}, El("b", text), El("c", 5), nil, El("d"))); err != nil {
		t.Fatal(err)
	}
	n, err := Read(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if n.Is("name") != text || n.Say("b") != text || n.Int("c", 0) != 5 || !n.Has("d") || n.Has("e") {
		t.Errorf("came back different:\n%s", b.String())
	}
}
