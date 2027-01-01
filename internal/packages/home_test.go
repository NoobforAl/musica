package packages

import (
	"os"
	"testing"
)

// Tests must not put anything into the home folder of the person who runs them.
func TestMain(m *testing.M) {
	folder, err := os.MkdirTemp("", "musica-test-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("MUSICA_PACKAGES", folder); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(folder)
	os.Exit(code)
}
