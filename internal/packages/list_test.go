package packages

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// link makes a link to a folder, of the kind that needs no special rights.
func link(t *testing.T, to, from string) {
	t.Helper()
	if os.Symlink(to, from) == nil {
		return
	}
	if runtime.GOOS != "windows" {
		t.Skip("no links here")
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", from, to).CombinedOutput(); err != nil {
		t.Skipf("no links here: %s", out)
	}
}

// A piece from someone else must not lead Musica through a link.
func TestLocalFolder(t *testing.T) {
	all := t.TempDir()
	for _, folder := range []string{"song", "lib/oud", "song/inside"} {
		if err := os.MkdirAll(filepath.Join(all, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link(t, filepath.Join(all, "lib"), filepath.Join(all, "song", "far"))
	link(t, filepath.Join(all, "lib", "oud"), filepath.Join(all, "near"))
	p := piece(t, filepath.Join(all, "song"))
	for folder, want := range map[string]string{
		"../lib/oud": "", "inside": "", "./inside/../inside": "", "..": "",
		"far": "a link, far", "far/oud": "a link, far", "../near": "a link, near", "../song/far/oud": "a link, far",
		"../missing": "cannot be read",
	} {
		root, err := p.walk(folder)
		if err == nil {
			_ = root.Close()
		}
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", folder, err)
		}
	}
}
