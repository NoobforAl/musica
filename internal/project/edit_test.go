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
		{"[packages]\n'anna/oud' = { version = \"0.9.0\" }  # the old one\n\"a/b\" = { version = \"1.0.0\" }\n", oud, "[packages]\n'anna/oud'" + strings.TrimPrefix(line, `"anna/oud"`) + "  # the old one\n\"a/b\" = { version = \"1.0.0\" }\n"},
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

func TestSet(t *testing.T) {
	for _, c := range []struct {
		text, key string
		value     any
		want      string // empty if Musica cannot do it
	}{
		// New.
		{"", "project.name", "Evening", "[project]\nname = \"Evening\"\n"},
		{"", "lint.severity.P101", "off", "[lint.severity]\nP101 = \"off\"\n"},
		{"[lint]\nprofile = \"beginner\" # my class\n\n[deep]\n", "lint.rules", []string{"theory", "playability"}, "[lint]\nprofile = \"beginner\" # my class\nrules = [\"theory\", \"playability\"]\n\n[deep]\n"},
		{"[lint.limits]\r\npiano = 12\r\n", "lint.limits.breath", 7.5, "[lint.limits]\r\npiano = 12\r\nbreath = 7.5\r\n"},
		{"[project]", "project.version", "1.0", "[project]\nversion = \"1.0\"\n"},
		{"[project]\nauthors = [\n  \"A\", # first\n  \"[B]\",\n]\n# end\n", "project.name", "a \"b\" \\ c", "[project]\nauthors = [\n  \"A\", # first\n  \"[B]\",\n]\nname = \"a \\\"b\\\" \\\\ c\"\n# end\n"},
		// Changed.
		{"[project]\nname = \"a # b\"  # c\n", "project.name", "d", "[project]\nname = \"d\"  # c\n"},
		{"project.name = 'a'\r\n[lint]\r\n", "project.name", "b", "project.name = \"b\"\r\n[lint]\r\n"},
		{"[project]\nauthors = [\n  \"A\",\n  \"B\",\n] # us\nname = \"x\"\n", "project.authors", []string{"C"}, "[project]\nauthors = [\"C\"] # us\nname = \"x\"\n"},
		{"\uFEFF[project]\nname = \"a\"\n", "deep.style", "jazz", "\uFEFF[project]\nname = \"a\"\n\n[deep]\nstyle = \"jazz\"\n"},
		// Taken away.
		{"[lint.limits]\npiano = 12 # small\nbreath = 5\n", "lint.limits.piano", nil, "[lint.limits]\nbreath = 5\n"},
		{"[project]\nname = \"a\"", "project.name", "", "[project]\n"},
		{"[project]\n", "project.name", "", "[project]\n"},
		// Not possible without losing something.
		{"[project]\nauthors = [\n  \"A\", # first\n]\n", "project.authors", []string{"C"}, ""},
		{"project = { name = \"a\" }\n", "project.name", "b", ""},
		{"lint = { profile = \"beginner\" }\n", "lint.profile", "", ""},
	} {
		key, ok := KeyOf(c.key)
		if !ok {
			t.Fatal(c.key)
		}
		got, err := Set(c.text, key, c.value)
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
	// A wrong value, and a file with a mistake in it, are explained.
	for _, c := range []struct{ text, key, value, want string }{
		{"", "lint.profile", "master", "no profile"},
		{"", "lint.severity.X1", "off", "no rule X1"},
		{"[project]\nnam = \"a\"\n", "project.name", "b", "line 2"},
		{"[project\n", "project.name", "b", "cannot read"},
	} {
		key, _ := KeyOf(c.key)
		if _, err := Set(c.text, key, c.value); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q with %s gave %v", c.text, c.value, err)
		}
	}
	if _, ok := KeyOf("packages.anna/oud"); ok {
		t.Error("a package is not a setting")
	}
}
