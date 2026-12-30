package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"musicalang/internal/sounds"
)

func TestTable(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range All {
		if seen[m.Name] || Find(m.Name) != m {
			t.Error("two models have the name", m.Name)
		}
		seen[m.Name] = true
		if m.Use == "" || m.Title == "" || m.Author == "" || m.Licence == "" || m.Page == "" || m.Files[len(m.Files)-1] != '/' || m.File.Size <= 0 || len(m.File.SHA256) != 64 {
			t.Errorf("%s is not complete", m.Name)
		}
	}
	if Find("nobody") != nil {
		t.Error("found nobody")
	}
}

func TestFolder(t *testing.T) {
	t.Setenv("MUSICA_MODELS", "here")
	if f, err := Folder(); err != nil || !filepath.IsAbs(f) || filepath.Base(f) != "here" {
		t.Error(f, err)
	}
	t.Setenv("MUSICA_MODELS", "")
	if f, err := Folder(); err != nil || filepath.Base(f) != "models" || filepath.Base(filepath.Dir(f)) != "musica" {
		t.Error(f, err)
	}
}

func TestStates(t *testing.T) {
	const text = "a small model"
	sum := sha256.Sum256([]byte(text))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(text)) }))
	defer s.Close()
	m := &Model{Name: "small", Files: s.URL + "/", File: sounds.File{Path: "small.onnx", Size: int64(len(text)), SHA256: hex.EncodeToString(sum[:])}}
	folder := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	is := func(want State, left int64) {
		t.Helper()
		if got := m.State(folder); got != want || m.Left(folder) != left {
			t.Errorf("state %d with %d left, not %d with %d", got, m.Left(folder), want, left)
		}
	}
	all := int64(len(text))
	is(Missing, all)
	write(sounds.Part(m.Place(folder)), text[:4])
	is(Begun, all-4)
	if freed, err := m.Remove(folder); err != nil || freed != 4 {
		t.Error(freed, err)
	}
	write(m.Place(folder), "short")
	is(Damaged, all)
	write(m.Place(folder), "a wrong model")
	is(Ready, 0)
	if m.Whole(folder) {
		t.Error("the damage was not seen")
	}
	if err := m.Get(context.Background(), folder, func(int64) {}); err != nil || !m.Whole(folder) {
		t.Error("not repaired", err)
	}
	if freed, err := m.Remove(folder); err != nil || freed != all {
		t.Error(freed, err)
	}
	is(Missing, all)
	if freed, err := m.Remove(folder); err != nil || freed != 0 {
		t.Error(freed, err)
	}
}
