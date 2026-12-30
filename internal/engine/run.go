package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// MaxAnswer is the most that a program may say.
const MaxAnswer = 64 << 20

// Run starts a program that answers once, waits for it and returns what it writes.
func Run(ctx context.Context, longest time.Duration, program string, args ...string) ([]byte, error) {
	name := strings.TrimSuffix(filepath.Base(program), ".exe")
	ctx, stop := context.WithTimeout(ctx, longest)
	defer stop()
	c := exec.CommandContext(ctx, program, args...)
	c.WaitDelay = 5 * time.Second
	out, said := &some{most: MaxAnswer}, &some{most: 2000}
	c.Stdout, c.Stderr = out, said
	err := c.Run()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("%s needed too much time", name)
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case out.cut:
		return nil, fmt.Errorf("%s said too much", name)
	case err == nil:
		return out.text, nil
	}
	if text := strings.TrimSpace(string(said.text)); text != "" && c.ProcessState != nil && c.ProcessState.ExitCode() == 1 {
		return nil, errors.New(text)
	}
	return nil, fmt.Errorf("%s stopped unexpectedly: %w", name, err)
}

// some keeps the beginning of what a program writes.
type some struct {
	text []byte
	most int
	cut  bool
}

func (s *some) Write(p []byte) (int, error) {
	room := s.most - len(s.text)
	s.cut = s.cut || len(p) > room
	s.text = append(s.text, p[:min(len(p), room)]...)
	return len(p), nil
}
