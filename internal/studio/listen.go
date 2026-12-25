package studio

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/perform"
	"musicalang/internal/plan"
	"musicalang/internal/plugins"
	"musicalang/internal/sounds"
)

// Plan makes what is heard: main if the file has one, unless a piece was chosen. name is the
// name of the file.
func Plan(music *ir.Music, name, piece string) (*plan.Plan, error) {
	if music.Main != nil && piece == "" {
		return perform.Main(music.Main, strings.TrimSuffix(filepath.Base(name), ".muse"))
	}
	p, err := choose(music, piece)
	if err != nil {
		return nil, err
	}
	return perform.Piece(p)
}

func choose(music *ir.Music, name string) (*ir.Piece, error) {
	var names []string
	for _, p := range music.Pieces {
		title := strings.Trim(p.Name, `"`)
		if title == strings.Trim(name, `"`) || name == "" && len(music.Pieces) == 1 {
			return p, nil
		}
		names = append(names, title)
	}
	switch {
	case len(names) == 0:
		return nil, errors.New("there is no composition in this file")
	case name == "":
		return nil, fmt.Errorf("this file has several pieces. Choose one of them: --piece \"%s\"", strings.Join(names, `" or --piece "`))
	}
	return nil, fmt.Errorf("there is no piece called %s. This file has: %s", name, strings.Join(names, ", "))
}

// Missing is what must be downloaded to hear recorded sounds.
type Missing struct {
	Files map[string][]sounds.File // by instrument
	Size  int64
}

// Instruments are the names of the instruments without their recordings.
func (m Missing) Instruments() string {
	return strings.Join(slices.Sorted(maps.Keys(m.Files)), ", ")
}

// Add joins what several pieces need. A recording that two of them need counts once.
func (m *Missing) Add(other Missing) {
	for name, files := range other.Files {
		if m.Files == nil {
			m.Files = map[string][]sounds.File{}
		}
		for _, f := range files {
			if !slices.ContainsFunc(m.Files[name], func(g sounds.File) bool { return g.Path == f.Path }) {
				m.Files[name] = append(m.Files[name], f)
				m.Size += sounds.Size([]sounds.File{f})
			}
		}
	}
}

// Megabytes writes a size for people.
func Megabytes(size int64) string {
	if size > 0 && size < 1_000_000 {
		return "less than 1 MB"
	}
	return fmt.Sprintf("%.0f MB", float64(size)/1e6)
}

// Sounds gives each track its sound: the piece's own sound files, counted from its folder,
// and the recordings that are on this computer. A piece that was never saved has no folder. Warnings are added to the plan.
func Sounds(p *plan.Plan, folder string) (Missing, error) {
	if err := Clips(p, folder); err != nil {
		return Missing{}, err
	}
	if err := ownSounds(p, folder); err != nil {
		return Missing{}, err
	}
	plugins.Use(p)
	return Recorded(p), nil
}

// Recorded chooses the recorded sounds that are on this computer, and says which are not.
func Recorded(p *plan.Plan) Missing {
	folder, err := sounds.Folder()
	if err != nil {
		return Missing{}
	}
	m := Missing{Files: sounds.Load().Use(p, folder)}
	for _, files := range m.Files {
		m.Size += sounds.Size(files)
	}
	return m
}

// Needed lists the recordings that the pieces of a file use and that are not on this computer.
// An instrument that is ready has an empty list.
func Needed(music *ir.Music, folder string) (map[string][]sounds.File, error) {
	catalog := sounds.Load()
	found := map[string]map[string]sounds.File{} // by instrument and path
	for _, piece := range music.Pieces {
		p, err := perform.Piece(piece)
		if err != nil {
			return nil, err
		}
		for _, t := range p.Tracks {
			if _, ok := catalog.Instruments[t.Instrument]; ok && t.Design == nil && found[t.Instrument] == nil {
				found[t.Instrument] = map[string]sounds.File{}
			}
		}
		for name, files := range catalog.Use(p, folder) {
			if found[name] == nil {
				found[name] = map[string]sounds.File{}
			}
			for _, f := range files {
				found[name][f.Path] = f
			}
		}
	}
	out := map[string][]sounds.File{}
	for name, files := range found {
		out[name] = slices.Collect(maps.Values(files))
	}
	return out, nil
}

// SetFeel plays every piece of a file with another feel: exact, natural or swing.
func SetFeel(music *ir.Music, name string) {
	set := func(p *ir.Piece) { p.Natural, p.Swing = name == "natural", name == "swing" }
	for _, p := range music.Pieces {
		set(p)
	}
	if music.Main != nil {
		for _, p := range music.Main.Plays {
			set(p.Piece)
		}
	}
}

// SetRoom chooses the room by name. Without a name it is the one that the composer wrote, or
// it fits the number of players. A player with a room of their own keeps it, but none means
// that nobody has a room.
func SetRoom(p *plan.Plan, name string) {
	nobody := name == "none"
	if name == "" {
		name = p.RoomName
	}
	if name == "" {
		name = plan.RoomFor(p)
	}
	p.Room = plan.Rooms[name]
	for _, list := range [][]plan.Track{p.Tracks, p.Buses} {
		for i := range list {
			t := &list[i]
			t.Room = nil
			switch {
			case nobody || t.RoomName == "none":
				t.Room = &plan.Room{}
			case t.RoomName != "":
				t.Room = plan.Rooms[t.RoomName]
			}
		}
	}
}

// ownSounds reads the sound files that the piece brings itself. See sounds.ReadSFZ.
func ownSounds(p *plan.Plan, folder string) error {
	texts := map[string]string{}
	names := map[string]string{} // in texts, by file
	find := func(file string, t *plan.Track) (string, error) {
		if folder == "" {
			return "", errors.New("save the piece first, because it has its own sound files")
		}
		font := !strings.EqualFold(filepath.Ext(file), ".sfz")
		as := file
		if font { // one file has many instruments
			as = fmt.Sprint(file, " ", t.Program, t.Drums)
		}
		if name := names[as]; name != "" {
			return name, nil
		}
		// The engine never opens this name. It counts the recordings from its folder.
		name, err := filepath.Abs(filepath.Join(folder, "sound-"+strconv.Itoa(len(names)+1)+".sfz"))
		if err != nil {
			return "", err
		}
		inside, err := filepath.Rel(folder, filepath.FromSlash(file))
		if err != nil {
			return "", err
		}
		root, err := os.OpenRoot(folder)
		if err != nil {
			return "", err
		}
		defer func() { _ = root.Close() }()
		var text string
		if font {
			name, text, err = sounds.ReadFont(root, inside, t.Program, t.Drums)
		} else {
			text, err = sounds.ReadSFZ(root, inside)
		}
		texts[name], names[as] = text, name
		return name, err
	}
	for i := range p.Tracks {
		t := &p.Tracks[i]
		var err error
		if t.Own != "" {
			if t.Own, err = find(t.Own, t); err != nil {
				return err
			}
		}
		for style, file := range t.Techniques {
			if t.Techniques[style], err = find(file, t); err != nil {
				return err
			}
		}
	}
	p.Texts = texts
	return nil
}
