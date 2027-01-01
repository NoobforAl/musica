package packages

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnGitHub(t *testing.T) {
	for address, want := range map[string]string{
		"github.com/anna/oud":                                  "anna/oud@",
		"github.com/anna/oud@v1.2.0":                           "anna/oud@v1.2.0",
		"https://github.com/anna/oud":                          "anna/oud@",
		"https://github.com/anna/oud/":                         "anna/oud@",
		"https://www.github.com/anna/oud.git":                  "anna/oud@",
		"https://github.com/anna/oud/releases/latest":          "anna/oud@",
		"https://github.com/anna/oud/releases/tag/v2.0.0":      "anna/oud@v2.0.0",
		"https://github.com/anna/oud/tree/v2.0.0":              "anna/oud@v2.0.0",
		"https://github.com/anna/oud/archive/refs/tags/v1.zip": "",
		"https://example.org/github.com/anna/oud":              "",
		"github.community/anna/oud":                            "",
		"../oud":                                               "",
	} {
		project, version, ok := onGitHub(address)
		if got := project + "@" + version; ok != (want != "") || ok && got != want {
			t.Errorf("%s: %s %v", address, got, ok)
		}
	}
}

func TestNewest(t *testing.T) {
	for want, tags := range map[string][]string{
		"v1.10.0": {"v1.9.0", "v1.10.0", "v1.2.0", "v2.0.0-beta", "nightly", "v3"},
		"2.0.0":   {"v1.0.0", "2.0.0"},
		"":        {"latest", "v1"},
	} {
		if got := newest(tags); got != want {
			t.Errorf("%v: %q", tags, got)
		}
	}
}

// Git itself lists the versions like this, and a zip file has one folder around everything.
func TestAddFromGitHub(t *testing.T) {
	version := func(v string) []byte {
		return zipped(t, entry{name: "oud-" + v + "/" + AboutName, text: strings.Replace(about, "1.0.0", v, 1)}, entry{name: "oud-" + v + "/oud.muse", text: "version " + v})
	}
	zips := map[string][]byte{"v1.0.0": version("1.0.0"), "v1.10.0": version("1.10.0")}
	line := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	sum := strings.Repeat("a", 40)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/anna/oud.git/info/refs":
			_, _ = w.Write([]byte(line("# service=git-upload-pack\n") + "0000" + line(sum+" HEAD\x00agent=git\n") + line(sum+" refs/heads/main\n") +
				line(sum+" refs/tags/v1.0.0\n") + line(sum+" refs/tags/v1.10.0\n") + line(sum+" refs/tags/v1.10.0^{}\n") + line(sum+" refs/tags/v2.0.0-beta\n") + "0000"))
		case "/anna/new.git/info/refs":
			_, _ = w.Write([]byte(line(sum+" refs/heads/main\n") + "0000"))
		default:
			tag, ok := strings.CutPrefix(r.URL.Path, "/anna/oud/archive/refs/tags/")
			if zip := zips[strings.TrimSuffix(tag, ".zip")]; ok && zip != nil {
				_, _ = w.Write(zip)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "muse.toml"), []byte("[project]\nname = \"Song\" # mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := piece(t, folder)
	p.client.Transport = server.Client().Transport
	p.github = server.URL + "/"
	add := func(what string) (*Added, error) { return p.Add(context.Background(), what, func(int64) {}) }

	for what, want := range map[string]string{
		"github.com/anna/oud@v3.0.0": "The newest one is v1.10.0",
		"github.com/anna/new":        "no version yet",
		"github.com/anna/new@v1.0.0": "no versions yet",
		"github.com/anna/none":       "no such project",
		"github.com/anna":            "github.com/anna/oud",
		"github.com/../..":           "github.com/anna/oud",
		"github.com/anna/..":         "github.com/anna/oud",
		"http://example.org/oud.zip": "https",
		"nowhere":                    "no such file",
	} {
		if _, err := add(what); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if len(p.Packages) != 0 {
		t.Fatal("something was added", p.Packages)
	}
	old, err := add("github.com/anna/oud@1.0.0")
	if err != nil || old.Before != nil || old.Now.Version != "1.0.0" || old.Now.From != server.URL+"/anna/oud/archive/refs/tags/v1.0.0.zip" {
		t.Fatalf("%+v %v", old, err)
	}
	now, err := add("https://github.com/anna/oud")
	if err != nil || now.Before == nil || now.Before.Version != "1.0.0" || now.Now.Version != "1.10.0" || len(now.Use) != 1 {
		t.Fatalf("%+v %v", now, err)
	}
	text, _ := os.ReadFile(filepath.Join(folder, "muse.toml"))
	if !strings.Contains(string(text), "v1.10.0.zip") || !strings.Contains(string(text), "# mine") {
		t.Errorf("%s", text)
	}
}

func TestProject(t *testing.T) {
	for from, want := range map[string]string{
		"https://github.com/anna/oud/archive/refs/tags/v1.0.0.zip": "github.com/anna/oud",
		"https://example.org/oud.zip":                              "",
		"":                                                         "",
	} {
		if got := (Locked{From: from}).Project(); got != want {
			t.Errorf("%s: %q", from, got)
		}
	}
}
