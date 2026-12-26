package engine

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

// protocol is the version of the messages, listed in docs/spec/protocol.md.
const protocol = 1

const helloTime = 20 * time.Second

// ErrStopped means that the engine ended without being asked.
var ErrStopped = errors.New("the sound program (musica-engine) stopped unexpectedly")

// Engine is a running musica-engine, the program that makes sound.
type Engine struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	messages chan Message
	errors   tail
	wait     func() error // ends when the engine is gone and everything it wrote is read
}

// Message is what the engine says.
type Message struct {
	Type     string        `json:"type"`
	Protocol int           `json:"protocol"`
	Plan     int           `json:"plan"`
	Text     string        `json:"message"`
	At       timing.Flicks `json:"at"`
	Seconds  float64       `json:"seconds"`
	Peak     float64       `json:"peak"`     // the highest wave; 1 is the most that fits
	Held     float64       `json:"held"`     // decibels that the loudest moment was turned down to fit
	Loudness *float64      `json:"loudness"` // in LUFS; nil for silence
	Loudest  timing.Flicks `json:"loudest"`  // where the loudest 3 seconds begin
	Players  []Alone       `json:"players"`
	Dropouts int64         `json:"dropouts"`
	Troubles []string      `json:"troubles"` // with plugins
}

// Find returns the engine that belongs to this musica program.
func Find() (string, error) {
	return Program("musica-engine", "MUSICA_ENGINE", "the program that makes sound")
}

// Program finds a program that comes with Musica. variable can name another copy. It never looks
// in the current folder, where a file from someone else could wait under the same name.
func Program(name, variable, what string) (string, error) {
	if path := os.Getenv(variable); path != "" {
		return path, nil
	}
	base := name
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return "", err
	}
	folder := filepath.Dir(self)
	places := []string{folder}
	if developer != "" {
		places = append(places, filepath.Join(folder, developer))
	}
	for _, place := range places {
		path := filepath.Join(place, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s, %s, is missing. It belongs in %s", base, what, folder)
}

// Start starts the engine and checks that both programs fit together.
func Start(path string) (*Engine, error) {
	e := &Engine{cmd: exec.Command(path, "serve"), messages: make(chan Message, 64)}
	in, err := e.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := e.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	e.in = in
	e.cmd.Stderr = &e.errors
	e.cmd.WaitDelay = time.Second // a program that the engine left behind may hold Stderr open
	e.wait = sync.OnceValue(e.cmd.Wait)
	if err := e.cmd.Start(); err != nil {
		return nil, fmt.Errorf("musica-engine does not start: %w", err)
	}
	go func() {
		defer close(e.messages)
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			var m Message
			if json.Unmarshal(lines.Bytes(), &m) != nil {
				return
			}
			e.messages <- m
		}
	}()
	e.send(map[string]any{"type": "hello", "protocol": protocol})
	select {
	case m, ok := <-e.messages:
		switch {
		case !ok:
			err = e.stopped()
		case m.Type != "hello":
			err = fmt.Errorf("musica and musica-engine do not fit together: %s", m.Text)
		case m.Protocol != protocol || m.Plan != plan.Version:
			err = errors.New("musica and musica-engine are from different versions. Install both again")
		}
	case <-time.After(helloTime):
		err = errors.New("musica-engine does not answer")
	}
	if err != nil {
		_ = e.cmd.Process.Kill()
		e.Close()
		return nil, err
	}
	return e, nil
}

// send ignores errors: if the engine is gone, Messages ends too, and that is reported.
func (e *Engine) send(message any) {
	data, err := json.Marshal(message)
	if err == nil {
		_, _ = e.in.Write(append(data, '\n'))
	}
}

// Next returns the next message. An error message comes back as an error.
func (e *Engine) Next() (Message, error) {
	m, ok := <-e.messages
	return e.Check(m, ok)
}

// Messages is for waiting for the engine and something else at the same time. Pass what it
// gives to Check.
func (e *Engine) Messages() <-chan Message { return e.messages }

// Check turns the end of the engine and its error messages into errors.
func (e *Engine) Check(m Message, ok bool) (Message, error) {
	if !ok {
		return m, e.stopped()
	}
	if m.Type == "error" {
		return m, errors.New(m.Text)
	}
	return m, nil
}

func (e *Engine) stopped() error {
	// It said nothing more, so it is gone or useless. Its last words may still be on the way.
	timer := time.AfterFunc(time.Second, func() { _ = e.cmd.Process.Kill() })
	defer timer.Stop()
	_ = e.wait()
	if text := e.errors.String(); text != "" {
		return fmt.Errorf("%w. It said: %s", ErrStopped, text)
	}
	return ErrStopped
}

// Load gives the engine a piece.
func (e *Engine) Load(p *plan.Plan) error {
	e.send(map[string]any{"type": "load", "plan": p})
	_, err := e.Next()
	return err
}

// Alone is one player without the others.
type Alone struct {
	Name     string   `json:"name"`
	Loudness *float64 `json:"loudness"` // in LUFS; nil for silence
}

// Level is the loudness as a number that can be compared.
func (a Alone) Level() float64 {
	if a.Loudness == nil {
		return math.Inf(-1)
	}
	return *a.Loudness
}

// Wish says what to do with the loaded piece. Without files, it is only measured.
type Wish struct {
	File     string            `json:"file,omitempty"`
	From     timing.Flicks     `json:"from"`
	Tags     map[string]string `json:"tags,omitempty"`
	Loudness *float64          `json:"loudness,omitempty"` // in LUFS, from -50 to -5
	Players  map[string]string `json:"players,omitempty"`  // WAV files for players alone, by the name of the track
	Apart    bool              `json:"apart,omitempty"`    // measure each player alone too
	Rate     int               `json:"rate,omitempty"`     // samples in a second; 48000 without it
}

// Render writes the loaded piece to sound files, or measures it.
func (e *Engine) Render(w Wish) (Message, error) {
	var err error
	if w.File != "" {
		if w.File, err = filepath.Abs(w.File); err != nil {
			return Message{}, err
		}
	}
	players := map[string]string{}
	for name, file := range w.Players {
		if players[name], err = filepath.Abs(file); err != nil {
			return Message{}, err
		}
	}
	w.Players = players
	e.send(struct {
		Type string `json:"type"`
		Wish
	}{"render", w})
	return e.Next()
}

// Play plays the loaded piece. Messages then brings "position" messages and one "ended".
// Without speakers, everything runs but nothing is heard.
func (e *Engine) Play(from timing.Flicks, speakers bool) error {
	e.send(map[string]any{"type": "play", "from": from, "speakers": speakers})
	for {
		m, err := e.Next()
		if err != nil || m.Type == "playing" {
			return err
		}
	}
}

// Pause holds the music until Resume.
func (e *Engine) Pause() { e.send(map[string]any{"type": "pause"}) }

// Resume goes on after Pause.
func (e *Engine) Resume() { e.send(map[string]any{"type": "resume"}) }

// Volume says how loud the music is heard, from 0 to 1, now and later. It changes no files.
func (e *Engine) Volume(v float64) { e.send(map[string]any{"type": "volume", "volume": v}) }

// Seek goes to another place in the piece.
func (e *Engine) Seek(to timing.Flicks) { e.send(map[string]any{"type": "seek", "to": to}) }

// Close ends the engine and waits until it is gone.
func (e *Engine) Close() {
	e.send(map[string]any{"type": "quit"})
	_ = e.in.Close()
	timer := time.AfterFunc(5*time.Second, func() { _ = e.cmd.Process.Kill() })
	defer timer.Stop()
	for range e.messages { // lets the engine finish what it was saying
	}
	_ = e.wait()
}

// Stop ends the engine at once, also in the middle of its work, and waits until it is gone.
func (e *Engine) Stop() {
	_ = e.cmd.Process.Kill()
	e.Close()
}

// tail keeps the start of what a program writes.
type tail struct {
	mu   sync.Mutex
	text []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.text = append(t.text, p[:min(len(p), max(0, 2000-len(t.text)))]...)
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.text))
}
