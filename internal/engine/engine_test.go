package engine

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

const childTime = 5 * time.Second

// The test program can play the part of an engine that misbehaves.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_ENGINE") {
	case "":
		os.Exit(m.Run())
	case "old":
		fmt.Println(`{"type":"hello","protocol":0,"plan":1}`)
	case "refuses":
		fmt.Println(`{"type":"error","message":"this engine speaks protocol 2","fatal":true}`)
	case "crash":
		fmt.Fprintln(os.Stderr, "out of luck")
		os.Exit(3)
	case "garbage":
		fmt.Println("Hello!")
	case "parent": // leaves a program behind that holds Stderr open
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "FAKE_ENGINE=child")
		child.Stderr = os.Stderr
		fmt.Fprintln(os.Stderr, "out of luck", child.Start())
		os.Exit(3)
	case "child":
		time.Sleep(childTime)
		os.Exit(0)
	}
	bufio.NewScanner(os.Stdin).Scan()
}

func TestWrongEngines(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]string{
		"old": "different versions", "refuses": "protocol 2", "crash": "out of luck", "garbage": "stopped unexpectedly",
	} {
		t.Setenv("FAKE_ENGINE", kind)
		if e, err := Start(self); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v %v", kind, e, err)
		}
	}
	if _, err := Start(filepath.Join(t.TempDir(), "nothing")); err == nil {
		t.Error("started nothing")
	}
}

// The editor must not wait for a program that a broken engine left behind.
func TestLeftBehind(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ENGINE", "parent")
	start := time.Now()
	_, err = Start(self)
	took := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "out of luck <nil>") {
		t.Error(err)
	}
	if took > childTime-time.Second {
		t.Errorf("waited %v", took)
	}
	time.Sleep(childTime + time.Second - took) // the test program can only be removed when nobody runs it
}

// real starts the C++ engine if it has been built.
func real(t *testing.T) *Engine {
	t.Helper()
	path := os.Getenv("MUSICA_ENGINE")
	if path == "" {
		path = filepath.Join("..", "..", "engine", "build", "release", "musica-engine")
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("musica-engine is not built")
	}
	e, err := Start(path)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func song(seconds int) *plan.Plan {
	p := &plan.Plan{Version: plan.Version, Gain: 1, Length: timing.Flicks(seconds) * timing.PerSecond, Tracks: []plan.Track{{Synth: "struck", Gain: 1}}}
	for i := range seconds * 4 {
		p.Notes = append(p.Notes, plan.Note{Start: timing.Flicks(i) * timing.PerSecond / 4, Length: timing.PerSecond / 4, Key: 60 + i%12, Velocity: 80})
	}
	return p
}

func TestRender(t *testing.T) {
	e := real(t)
	defer e.Close()
	if err := e.Load(&plan.Plan{Version: plan.Version + 1}); err == nil || !strings.Contains(err.Error(), "plan version") {
		t.Error(err)
	}
	if err := e.Load(song(2)); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "موسیقی")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	var files [2]string
	for i := range files {
		name := filepath.Join(folder, fmt.Sprint(i, ".wav"))
		m, err := e.Render(Wish{File: name})
		if err != nil || m.Seconds < 2 || m.Peak <= 0 {
			t.Fatal(m, err)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[i] = string(data)
	}
	if files[0] != files[1] {
		t.Error("two renders differ")
	}
	if _, err := e.Render(Wish{File: filepath.Join(folder, "none", "x.wav")}); err == nil {
		t.Error("wrote into a missing folder")
	}
}

func TestKilledWhilePlaying(t *testing.T) {
	e := real(t)
	if err := e.Load(song(60)); err != nil {
		t.Fatal(err)
	}
	if err := e.Play(0, false); err != nil {
		t.Fatal(err)
	}
	if m, err := e.Next(); err != nil || m.Type != "position" {
		t.Fatal(m, err)
	}
	if err := e.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); ; {
		if _, err := e.Next(); err != nil {
			if !errors.Is(err, ErrStopped) {
				t.Error(err)
			}
			break
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("not noticed")
		}
	}
	e.Pause() // must not hang or panic
	e.Close()
}
