package sounds

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Part is where the beginning of a large file waits until the rest is there.
func Part(to string) string { return to + ".part" }

// Large downloads one large file. What came before a break is kept, also when the program ends,
// so the next call goes on from there. It may take as long as it needs, while something still
// arrives. told is called with how many bytes are there.
func Large(ctx context.Context, base string, f File, to string, told func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	size := func() int64 {
		info, err := os.Stat(Part(to))
		if err != nil {
			return 0
		}
		return info.Size()
	}
	var err error
	for {
		before := size()
		err = again(ctx, func() error { return more(ctx, base, f, Part(to), told) })
		// A bad connection may break often, as long as something arrives in between.
		if ctx.Err() != nil || !errors.Is(err, errBusy) || size() <= before {
			break
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		if err = os.Rename(Part(to), to); err == nil {
			return nil
		}
		if whole, _ := Intact(to, f); whole { // another call was faster
			return nil
		}
	}
	if errors.Is(err, errWrong) { // going on from here would only fail again
		_ = os.Remove(Part(to))
	}
	return err
}

// more adds to the part of a file until all of it is there, and checks it.
func more(ctx context.Context, base string, f File, name string, told func(int64)) (err error) {
	part, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, part.Close()) }()
	sum := sha256.New()
	have, err := io.Copy(sum, part)
	if err != nil {
		return err
	}
	told(have)
	if have < f.Size {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		silent := time.AfterFunc(quiet, cancel)
		defer silent.Stop()
		resp, err := ask(ctx, base, f, have)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusOK && have > 0 { // it begins anew
			if _, err := part.Seek(0, io.SeekStart); err != nil {
				return err
			}
			if err := part.Truncate(0); err != nil {
				return err
			}
			sum.Reset()
			have = 0
		}
		in := io.LimitReader(listener{resp.Body, silent}, f.Size-have+1)
		n, err := io.Copy(io.MultiWriter(part, sum, &counter{have, told}), in)
		have += n
		var disk *fs.PathError
		if errors.As(err, &disk) { // the disk is full, and trying again does not help
			return err
		}
		if err == nil && have < f.Size {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errBusy, err)
		}
	}
	return f.is(have, sum)
}

// counter tells how much is there.
type counter struct {
	have int64
	told func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.have += int64(len(p))
	c.told(c.have)
	return len(p), nil
}
