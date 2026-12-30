package recording

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"musicalang/internal/engine"
	"musicalang/internal/theory"
)

// Essentia finds the tempo and the key of a recording from its sound, not from the notes, so it
// is a second opinion. On guitars it was right less often than Musica. Its licence is the AGPL, so
// Musica does not contain it and never loads it. If someone has installed it, Musica starts it as a
// program of its own and reads the file that it writes.

// essentia returns the program that this person installed, or "". MUSICA_ESSENTIA can name it.
func essentia() string {
	if path := os.Getenv("MUSICA_ESSENTIA"); path != "" {
		return path
	}
	path, err := exec.LookPath("essentia_streaming_extractor_music")
	if err != nil { // also if it lies in the current folder, where anybody could have put it
		return ""
	}
	return path
}

// opinion is what Essentia thinks.
type opinion struct {
	tempo float64     // beats a minute, or 0
	key   *theory.Key // or nil
}

// differs says what Essentia thinks if Musica thinks something else. Twice the tempo is only
// another way to count.
func (o *opinion) differs(tempo float64, k *theory.Key) string {
	var parts []string
	same := false
	for _, times := range []float64{0.5, 1, 2} {
		same = same || math.Abs(o.tempo/(tempo*times)-1) < 0.04
	}
	if o.tempo > 0 && !same {
		parts = append(parts, fmt.Sprintf("%.0f quarter notes a minute", o.tempo))
	}
	if o.key != nil && (k == nil || *o.key != *k) {
		parts = append(parts, o.key.String())
	}
	if parts == nil {
		return ""
	}
	return "Essentia hears something else: " + strings.Join(parts, " and ")
}

// ask lets Essentia listen to a file that musica-listen wrote. It must never get the file of the
// person: Essentia has an old reader of its own, which could take a tricky file for a playlist
// and open other files or internet addresses. The answer goes beside the file.
func ask(ctx context.Context, program, file string) (*opinion, error) {
	answer := filepath.Join(filepath.Dir(file), "answer.json")
	if _, err := engine.Run(ctx, 5*time.Minute, program, file, answer); err != nil {
		return nil, err
	}
	f, err := os.Open(answer)
	if err != nil {
		return nil, errors.New("it wrote no answer")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, engine.MaxAnswer))
	if err != nil {
		return nil, err
	}
	return understand(data)
}

// guess is the key as Essentia writes it.
type guess struct {
	Key   string `json:"key"`
	Scale string `json:"scale"`
}

// understand reads the answer. Version 2.1 beta 3 and later give the key three times, by
// different methods; older versions give it once.
func understand(data []byte) (*opinion, error) {
	var a struct {
		Rhythm struct {
			Tempo float64 `json:"bpm"`
		} `json:"rhythm"`
		Tonal struct {
			EDMA      guess  `json:"key_edma"`
			Krumhansl guess  `json:"key_krumhansl"`
			Temperley guess  `json:"key_temperley"`
			Key       string `json:"key_key"`
			Scale     string `json:"key_scale"`
		} `json:"tonal"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, errors.New("its answer is not the JSON that Musica knows")
	}
	o := &opinion{}
	if t := a.Rhythm.Tempo; t >= 20 && t <= 400 {
		o.tempo = t
	}
	best := guess{Key: a.Tonal.Key, Scale: a.Tonal.Scale}
	// The first is made for dance music, so it only decides if the others are missing.
	for _, g := range []guess{a.Tonal.Krumhansl, a.Tonal.Temperley, a.Tonal.EDMA} {
		if best.Key == "" && g.Key != "" {
			best = g
		}
	}
	o.key = named(best.Key, best.Scale)
	if o.tempo == 0 && o.key == nil {
		return nil, errors.New("it found no tempo and no key")
	}
	return o, nil
}

// named finds a key. Essentia writes some with many signs, such as D# major for Eb major.
func named(tonic, scale string) *theory.Key {
	p, octave, ok := theory.ParsePitch(tonic)
	if !ok || octave != "" || scale != "major" && scale != "minor" {
		return nil
	}
	p.Octave = 4
	for _, k := range theory.Keys {
		if k.Minor == (scale == "minor") && k.Lowest() == p.MIDI()%12 {
			return &k
		}
	}
	return nil
}
