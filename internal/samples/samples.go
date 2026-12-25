// Package samples reads the example pieces for tests of other packages. The studio reads files
// for people; it cannot be used here, because it needs some of the packages under test.
package samples

import (
	"os"
	"path/filepath"
	"strings"
)

// Load reads the files that a piece uses. Their names are counted from root.
func Load(root string) func(name string) (string, error) {
	return func(name string) (string, error) {
		switch {
		case strings.HasSuffix(name, ".ogg"):
			return "12.000", nil // its length, as the studio says it
		case strings.HasSuffix(name, "/"):
			list, err := filepath.Glob(root + name + "*.muse")
			for i := range list {
				list[i] = filepath.Base(list[i])
			}
			return strings.Join(list, "\n"), err
		}
		b, err := os.ReadFile(root + name)
		return string(b), err
	}
}
