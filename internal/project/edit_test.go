package project

import (
	"strings"
	"testing"
)

func TestSetPackage(t *testing.T) {
	oud := &Package{Version: "1.0.0", From: "https://example.org/oud.zip"}
	const line = `"anna/oud" = { version = "1.0.0", from = "https://example.org/oud.zip" }`
	for _, c := range []struct {
		text string
		x    *Package
		want string // empty if Musica cannot do it
	}{
		{"", oud, "[packages]\n" + line + "\n"},
		{"# mine\n[project]\nname = \"a\" # b", oud, "# mine\n[project]\nname = \"a\" # b\n\n[packages]\n" + line + "\n"},
		{"[packages]\r\n[lint]\r\n", oud, "[packages]\r\n" + line + "\r\n[lint]\r\n"},
		{"[packages]\n\"a/b\" = { version = \"1.0.0\" }\n# end\n\n[lint]\n", oud, "[packages]\n\"a/b\" = { version = \"1.0.0\" }\n" + line + "\n# end\n\n[lint]\n"},
		{"[packages]\n'anna/oud' = { version = \"0.9.0\" }  # the old one\n\"a/b\" = { version = \"1.0.0\" }\n", oud, "[packages]\n" + line + "  # the old one\n\"a/b\" = { version = \"1.0.0\" }\n"},
		{"[packages]\n" + line + "\n[lint]\n", nil, "[packages]\n[lint]\n"},
		{"[lint]\n", nil, "[lint]\n"},
		{"[packages.\"anna/oud\"]\nversion = \"1.0.0\"\n", nil, ""},
		{"[packages.\"anna/oud\"]\nversion = \"0.9.0\"\n", oud, ""},
		{"packages = { \"anna/oud\" = { version = \"0.9.0\" } }\n", oud, ""},
	} {
		got, err := SetPackage(c.text, "anna/oud", c.x)
		if c.want == "" {
			if err == nil || !strings.Contains(err.Error(), "by itself") {
				t.Errorf("%q gave %q, %v", c.text, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%q\ngave %q, %v\nwant %q", c.text, got, err, c.want)
		}
	}
}
