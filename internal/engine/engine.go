package engine

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"muselang/internal/plan"
	"muselang/internal/timing"
)

// protocol is the version of the messages, listed in docs/spec/protocol.md.
const protocol = 1

const helloTime = 20 * time.Second

// ErrStopped means that the engine ended without being asked.
var ErrStopped = errors.New("the sound program (muse-engine) stopped unexpectedly")

// Engine is a running muse-engine, the program that makes sound.
type Engine struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	messages chan Message
	errors   tail
}

// Message is what the engine says.
type Message struct {
	Type     string        `json:"type"`
	Protocol int           `json:"protocol"`
	Plan     int           `json:"plan"`
	Text     string        `json:"message"`
	At       timing.Flicks `json:"at"`
	Seconds  float64       `json:"seconds"`
	Peak     float64       `json:"peak"` // above 1, the loudest moments were cut off
	Dropouts int64         `json:"dropouts"`
}

// Find returns the engine that belongs to this muse program.
func Find() (string, error) {
	return Program("muse-engine", "MUSE_ENGINE", "the program that makes sound")
}

// Program finds a program that comes with Muse. variable can name another copy. It never looks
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
	if err := e.cmd.Start(); err != nil {
		return nil, fmt.Errorf("muse-engine does not start: %w", err)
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
			err = fmt.Errorf("muse and muse-engine do not fit together: %s", m.Text)
		case m.Protocol != protocol || m.Plan != plan.Version:
			err = errors.New("muse and muse-engine are from different versions. Install both again")
		}
	case <-time.After(helloTime):
		err = errors.New("muse-engine does not answer")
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

// Render writes the loaded piece to a sound file.
func (e *Engine) Render(file string, from timing.Flicks, tags map[string]string) (Message, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return Message{}, err
	}
	if tags == nil {
		tags = map[string]string{}
	}
	e.send(map[string]any{"type": "render", "file": file, "from": from, "tags": tags})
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
	_ = e.cmd.Wait()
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
