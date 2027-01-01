package sounds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// big is a server with one file. breaks says after how many bytes each answer ends. If it waits,
// the connection stays open then, until the other side leaves.
type big struct {
	text   string
	breaks []int
	waits  bool
	mu     sync.Mutex
	ranges []string
}

func (b *big) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	n := len(b.ranges)
	b.ranges = append(b.ranges, r.Header.Get("Range"))
	b.mu.Unlock()
	if n < len(b.breaks) {
		s := &short{ResponseWriter: w, left: b.breaks[n]}
		if b.waits {
			s.until = r.Context().Done()
		}
		w = s
	}
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(b.text))
}

// short loses the connection after some bytes.
type short struct {
	http.ResponseWriter
	left  int
	until <-chan struct{}
}

func (s *short) Write(p []byte) (int, error) {
	if len(p) > s.left {
		_, _ = s.ResponseWriter.Write(p[:s.left])
		s.ResponseWriter.(http.Flusher).Flush()
		if s.until != nil {
			<-s.until
		}
		panic(http.ErrAbortHandler)
	}
	s.left -= len(p)
	return s.ResponseWriter.Write(p)
}

func bigFile(text string) File {
	sum := sha256.Sum256([]byte(text))
	return File{Path: "model.onnx", Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:])}
}

func TestLargeGoesOn(t *testing.T) {
	pause = time.Millisecond
	defer func() { pause = time.Second }()
	text := strings.Repeat("0123456789", 20_000)
	to := filepath.Join(folderFor(t), "new", "model.onnx")
	b := &big{text: text, breaks: []int{50_000, 30_000}}
	s := httptest.NewServer(b)
	defer s.Close()
	var told []int64
	if err := Large(context.Background(), s.URL+"/", bigFile(text), to, func(n int64) { told = append(told, n) }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(to); err != nil || string(got) != text {
		t.Error("another file came", err)
	}
	if len(b.ranges) != 3 || b.ranges[0] != "" || b.ranges[1] == "" || b.ranges[2] == b.ranges[1] {
		t.Errorf("it did not go on: %q", b.ranges)
	}
	if told[len(told)-1] != int64(len(text)) {
		t.Error("told", told[len(told)-1])
	}
	if _, err := os.Stat(Part(to)); !errors.Is(err, os.ErrNotExist) {
		t.Error("the part is still there")
	}
}

// A person can stop, and the next call goes on from there.
func TestLargeStopped(t *testing.T) {
	text := strings.Repeat("0123456789", 100_000)
	to := filepath.Join(folderFor(t), "model.onnx")
	b := &big{text: text, breaks: []int{50_000}, waits: true} // the rest cannot be faster than the stop
	s := httptest.NewServer(b)
	defer s.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	err := Large(ctx, s.URL+"/", bigFile(text), to, func(n int64) {
		if n > 0 {
			stop()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if info, err := os.Stat(Part(to)); err != nil || info.Size() == 0 {
		t.Fatal("nothing was kept", err)
	}
	if err := Large(context.Background(), s.URL+"/", bigFile(text), to, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(to); string(got) != text {
		t.Error("another file came")
	}
	if last := b.ranges[len(b.ranges)-1]; !strings.HasPrefix(last, "bytes=") {
		t.Errorf("it began again: %q", b.ranges)
	}
}

// A server that refuses, or that cannot go on, must not cost what is already here.
func TestLargeRefused(t *testing.T) {
	folder := folderFor(t)
	for name, c := range map[string]struct {
		answer http.HandlerFunc
		works  bool
	}{
		"forbidden":    {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, false},
		"a login page": {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Who are you?")) }, false},
		"all again":    {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("abcdef")) }, true},
	} {
		to := filepath.Join(folder, name)
		if err := os.WriteFile(Part(to), []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := httptest.NewServer(c.answer)
		err := Large(context.Background(), s.URL+"/", bigFile("abcdef"), to, func(int64) {})
		s.Close()
		if (err == nil) != c.works {
			t.Errorf("%s: %v", name, err)
		}
		place, text := Part(to), "abc"
		if c.works {
			place, text = to, "abcdef"
		}
		if got, err := os.ReadFile(place); err != nil || string(got) != text {
			t.Errorf("%s: %q is there, %v", name, got, err)
		}
	}
}

func TestLargeWrong(t *testing.T) {
	folder := folderFor(t)
	for name, c := range map[string]struct{ sent, part string }{
		"other bytes": {"abcdeX", ""}, "too long": {"abcdefg", ""}, "a damaged part": {"abcdef", "xxx"}, "a part that is too long": {"abcdef", "abcdefgh"},
	} {
		to := filepath.Join(folder, name)
		if c.part != "" {
			if err := os.WriteFile(Part(to), []byte(c.part), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		s := httptest.NewServer(&big{text: c.sent})
		err := Large(context.Background(), s.URL+"/", bigFile("abcdef"), to, func(int64) {})
		s.Close()
		if err == nil || !strings.Contains(err.Error(), "not the file") {
			t.Errorf("%s: %v", name, err)
		}
		for _, f := range []string{to, Part(to)} { // the next try begins anew
			if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s: %s was kept", name, f)
			}
		}
	}
}
