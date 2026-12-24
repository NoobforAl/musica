package sounds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func own(t testing.TB, files map[string]string) (*os.Root, string) {
	folder := t.TempDir()
	for name, text := range files {
		p := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root, folder
}

func TestReadSFZ(t *testing.T) {
	root, _ := own(t, map[string]string{
		"s/x.sfz": "// mine\n#define $N 60\n<control> default_path=wav\\ // folder\n<group> group_label=a/b volume=-3\n" +
			"#include \"more.sfz\"\n<region> sample=A#3 one.wav key=$N /* no */ ampeg_release=0.5\n<region> sample=*sine lokey=61",
		"s/more.sfz": "<region>sample=b.wav<region>sample=b.wav key=$N", "s/wav/A#3 one.wav": "", "s/wav/b.wav": "",
	})
	got, err := ReadSFZ(root, "s/x.sfz")
	want := "<control>\n<group>\nvolume=-3\n<region>\nsample=s/wav/b.wav\n<region>\nsample=s/wav/b.wav\nkey=60\n" +
		"<region>\nsample=s/wav/A#3 one.wav\nkey=60\nampeg_release=0.5\n<region>\nsample=*sine\nlokey=61\n"
	if err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
}

func TestReadSFZStaysInside(t *testing.T) {
	bad := map[string]string{
		"server":        `<region> sample=\\server\x.wav`,
		"server 2":      `<region> sample=//server/x.wav`,
		"comment trick": "<region> sample=/*a*//server/x.wav",
		"generator":     `<region> sample=*//server/x.wav`,
		"drive":         `<region> sample=C:\x.wav`,
		"absolute":      `<region> sample=/etc/x.wav`,
		"up":            `<region> sample=../../x.wav`,
		"up in parts":   "<control> default_path=.\n<region> sample=./../x.wav",
		"path":          "<control> default_path=\\\\server\\\n<region> sample=x.wav",
		"path in parts": "<control> default_path=\\\n<region> sample=\\server\\x.wav",
		"defined":       "#define $A \\\\ser\n<region> sample=$Aver\\x.wav",
		"defined name":  "#define $A samp\n<region> $Ale=\\\\server\\x.wav",
		"include":       `#include "\\server\x.sfz"`,
		"include up":    `#include "../x.sfz"`,
		"itself":        `#include "x.sfz"`,
		"other opcode":  `<region> effect=\\server\x`,
		"missing":       `<region> sample=none.wav`,
		"no recordings": `<control>`,
		"data":          "<sample> name=a base64data=//server",
		"alphabet":      "<region> sample=\xe9.wav",
		"quiet bomb":    "#define $a " + strings.Repeat("x", 4000) + "\n" + strings.Repeat("<region> group_label="+strings.Repeat("$a", 100)+"\n", 20),
		"bomb": "#define $a " + strings.Repeat("x", 1000) + "\n#define $b " + strings.Repeat("$a", 1000) + "\n#define $c " +
			strings.Repeat("$b", 1000) + "\n<region> x=$c",
	}
	for name, text := range bad {
		root, _ := own(t, map[string]string{"s/x.sfz": text, "x.wav": "", "s/x.wav": ""})
		if got, err := ReadSFZ(root, "s/x.sfz"); err == nil {
			t.Errorf("%s was accepted:\n%s", name, got)
		}
	}
}

func TestReadSFZLinks(t *testing.T) {
	root, folder := own(t, map[string]string{"x.sfz": "<region> sample=a.wav"})
	_, outside := own(t, map[string]string{"a.wav": ""})
	if err := os.Symlink(filepath.Join(outside, "a.wav"), filepath.Join(folder, "a.wav")); err != nil {
		t.Skip("this computer makes no links")
	}
	if _, err := ReadSFZ(root, "x.sfz"); err == nil {
		t.Error("followed a link out of the folder")
	}
}

// The sampler drops spaces at both ends of a name.
func TestReadSFZSpaces(t *testing.T) {
	for _, folder := range []string{" ", " .."} {
		root, place := own(t, nil)
		if err := os.MkdirAll(filepath.Join(place, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(place, folder, "x.wav"), nil, 0o644); err != nil {
			t.Skip("this computer makes no such folders")
		}
		if err := os.WriteFile(filepath.Join(place, "x.sfz"), []byte("<control> default_path=./"+folder+"/\n<region> sample=x.wav"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadSFZ(root, "x.sfz"); err == nil {
			t.Errorf("folder %q was accepted:\n%s", folder, got)
		}
	}
}

// Whatever is accepted names only recordings inside, in a form the sampler reads the same way.
func FuzzReadSFZ(f *testing.F) {
	f.Add("<region> sample=a.wav")
	f.Add("#define $A \\\n<control> default_path=$A <region> sample=$A..\\a.wav")
	f.Add("<region> sample=/**//a.wav key=60 // x")
	f.Fuzz(func(t *testing.T, text string) {
		root, _ := own(t, map[string]string{"x.sfz": text, "a.wav": ""})
		out, err := ReadSFZ(root, "x.sfz")
		if err != nil {
			return
		}
		for line := range strings.Lines(out) {
			name, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
			if ok && name == "sample" && value != "a.wav" && !strings.HasPrefix(value, "*") ||
				ok && name != "sample" && strings.ContainsAny(value, `/\:`) || value != strings.TrimSpace(value) || strings.ContainsAny(line, "$\r") || strings.Contains(line, "//") || strings.Contains(line, "/*") {
				t.Errorf("%q gives %q", text, line)
			}
		}
	})
}
