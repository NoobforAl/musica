package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Other formats cannot have effects. Musica says so, and writes the rest.
func TestEffectsInOtherFormats(t *testing.T) {
	t.Chdir(slowFolder(t))
	const piece = "composition Song {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n"
	for name, text := range map[string]string{
		"plain.muse":  piece,
		"effect.muse": strings.Replace("use Piano as pf { effects { chorus 30% } }\n"+piece, "{ C4", "{ pf. C4", 1),
		"synth.muse":  strings.Replace("instrument Pad { synth { wave saw } }\n"+piece, "Piano", "Pad", 1),
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, format := range []string{"midi", "musicxml"} {
			var out bytes.Buffer
			if code := run([]string{"export", format, name}, &out, &out); code != 0 {
				t.Errorf("%s", out.String())
			}
			if said := strings.Count(out.String(), "has no effects"); said != map[bool]int{true: 0, false: 1}[name == "plain.muse"] {
				t.Errorf("%s %s: %s", format, name, out.String())
			}
		}
	}
}
