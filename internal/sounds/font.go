package sounds

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"musicalang/internal/home"
	"musicalang/internal/soundfont"
)

// ReadFont reads one instrument of an SF2 or SF3 file that came with a piece: the one with
// this General MIDI number, counted from 0. Its recordings are unpacked once into the folder
// for sounds. It returns the place that the recordings are counted from, and the SFZ text.
func ReadFont(root *os.Root, name string, program int, drums bool) (place, text string, err error) {
	fail := func(err error) (string, string, error) {
		return "", "", fmt.Errorf("the sound file %s cannot be used: %w", filepath.ToSlash(name), err)
	}
	f, err := root.Open(name)
	if err != nil {
		return "", "", fmt.Errorf("the sound file %s is missing, or it is not in the folder of the piece", filepath.ToSlash(name))
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("%s is not a file", filepath.ToSlash(name))
	}
	font, err := soundfont.Read(f, info.Size())
	if err != nil {
		return fail(err)
	}
	which, ok := font.Choose(program, drums)
	if !ok {
		return fail(fmt.Errorf("it has no instrument with the MIDI number %d. Write another number, such as midi %d", program+1, font.Presets()[0].Program+1))
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, io.NewSectionReader(f, 0, info.Size())); err != nil {
		return fail(err)
	}
	folder, err := Folder()
	if err != nil {
		return fail(err)
	}
	folder = filepath.Join(folder, "own", hex.EncodeToString(sum.Sum(nil))[:32])
	if err := home.Make(folder); err != nil {
		return fail(err)
	}
	if text, err = font.Write(which, folder); err != nil {
		return fail(err)
	}
	if text, err = plain(File{Path: "font.sfz", Text: text}); err != nil {
		return fail(err)
	}
	return filepath.Join(folder, fmt.Sprintf("%d.sfz", which)), text, nil
}
