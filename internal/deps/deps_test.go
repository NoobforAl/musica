package deps

import (
	"bytes"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/google/go-cmp/cmp"
	"gitlab.com/gomidi/midi/v2"
	"gitlab.com/gomidi/midi/v2/smf"
)

// Reading muse.toml (phase 4).
func TestTOMLReadsProjectFile(t *testing.T) {
	type project struct {
		Project struct {
			Name    string
			Authors []string
			License string
		}
	}
	const src = `
[project]
name = "evening"
authors = ["Your Name"]
license = "CC-BY-4.0"
`
	var got, want project
	if _, err := toml.Decode(src, &got); err != nil {
		t.Fatal(err)
	}
	want.Project.Name = "evening"
	want.Project.Authors = []string{"Your Name"}
	want.Project.License = "CC-BY-4.0"
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("project file differs (-want +got):\n%s", diff)
	}

	// Mistakes must report a line, so Musica can show the user where to look.
	_, err := toml.Decode("[project]\nname = \n", &got)
	perr, ok := err.(toml.ParseError)
	if !ok || perr.Position.Line != 2 {
		t.Errorf("want a ParseError on line 2, got %v", err)
	}
}

// Writing MIDI files (phase 3), including sung text and copyright.
func TestMIDIWritesAndReadsBack(t *testing.T) {
	const ticks = 960
	var tr smf.Track
	tr.Add(0, smf.MetaCopyright("CC0-1.0"))
	tr.Add(0, smf.MetaMeter(4, 4))
	tr.Add(0, smf.MetaTempo(90))
	tr.Add(0, smf.MetaLyric("Di-"))
	tr.Add(0, midi.NoteOn(0, 74, 100)) // D5
	tr.Add(2*ticks, midi.NoteOff(0, 74))
	tr.Close(0)

	s := smf.New()
	s.TimeFormat = smf.MetricTicks(ticks)
	if err := s.Add(tr); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := s.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := smf.ReadFrom(&buf)
	if err != nil {
		t.Fatal(err)
	}

	type found struct {
		Key       uint8
		Length    uint32
		Lyric     string
		Copyright string
	}
	var got found
	var now uint32
	for _, ev := range back.Tracks[0] {
		now += ev.Delta
		var ch, key, vel uint8
		switch {
		case ev.Message.GetNoteStart(&ch, &key, &vel):
			got.Key = key
		case ev.Message.GetNoteEnd(&ch, &key):
			got.Length = now
		case ev.Message.GetMetaLyric(&got.Lyric):
		case ev.Message.GetMetaCopyright(&got.Copyright):
		}
	}
	want := found{Key: 74, Length: 2 * ticks, Lyric: "Di-", Copyright: "CC0-1.0"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("MIDI differs (-want +got):\n%s", diff)
	}
}
