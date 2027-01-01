package packages

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A project on GitHub is written like a library in Go: github.com/anna/oud for its newest
// version, or github.com/anna/oud@v1.2.0. Musica turns that into the address of the zip file of
// the version, so muse.toml and muse.lock always name one fixed file.

const gitHub = "https://github.com/"

// maxTags is the most bytes that the list of versions may have.
const maxTags = 16 << 20

var (
	ownerName   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	projectName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	tagName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,99}$`)
	release     = regexp.MustCompile(`^v?([0-9]{1,6})\.([0-9]{1,6})\.([0-9]{1,6})$`)
	archive     = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/archive/refs/tags/([^/]+)\.zip$`)
)

// onGitHub reads the address of a project: owner/name, and the version that is asked for, or "".
// Addresses of a file there are not for it.
func onGitHub(address string) (project, version string, ok bool) {
	rest := strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "www.")
	rest, ok = strings.CutPrefix(rest, "github.com/")
	if !ok {
		return "", "", false
	}
	rest, version, _ = strings.Cut(strings.TrimSuffix(rest, "/"), "@")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return rest, version, true // it is refused later, with help
	}
	project = parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
	switch page := strings.Join(parts[2:], "/"); { // people copy what they see in the browser
	case page == "" || page == "tags" || page == "releases" || page == "releases/latest":
		return project, version, true
	case len(parts) == 4 && parts[2] == "tree":
		return project, parts[3], true
	case len(parts) == 5 && parts[2] == "releases" && parts[3] == "tag":
		return project, parts[4], true
	}
	return "", "", false
}

// Project is the short address of a package that came from a version on GitHub, or "".
func (l Locked) Project() string {
	if m := archive.FindStringSubmatch(l.From); m != nil {
		return "github.com/" + m[1]
	}
	return ""
}

// Place is where a package came from, without the version if that is clear.
func (l Locked) Place() string { return cmp.Or(l.Project(), l.From) }

// resolve turns a project on GitHub into the address of the zip file of one version. Other
// addresses stay as they are.
func (p *Piece) resolve(ctx context.Context, address string) (string, error) {
	project, want, ok := onGitHub(address)
	if !ok {
		return address, nil
	}
	owner, name, _ := strings.Cut(project, "/")
	if !ownerName.MatchString(owner) || !projectName.MatchString(name) || strings.Trim(name, ".") == "" {
		return "", errors.New("a project on GitHub is written like this: github.com/anna/oud, or github.com/anna/oud@v1.2.0")
	}
	zip := func(tag string) string {
		return p.github + project + "/archive/refs/tags/" + url.PathEscape(tag) + ".zip"
	}
	for _, tag := range []string{want, "v" + want} {
		if release.MatchString(tag) && len(p.store.find(zip(tag))) > 0 {
			return zip(tag), nil // it is here already, so nobody has to be asked
		}
	}
	tags, err := p.tags(ctx, project)
	if err != nil {
		return "", err
	}
	tag := newest(tags)
	if want != "" && want != "latest" {
		i := slices.IndexFunc(tags, func(t string) bool { return t == want || t == "v"+want })
		if i < 0 {
			return "", fmt.Errorf("there is no version %.100s. %s", want, have(tag))
		}
		tag = tags[i]
	}
	if tag == "" {
		return "", errors.New("this project has no version yet. Its author must add a tag such as v1.0.0, because without one it can change every day")
	}
	return zip(tag), nil
}

// fixed reports whether an address is that of one version on GitHub, which does not change.
func (p *Piece) fixed(address string) bool {
	rest, ok := strings.CutPrefix(address, p.github)
	return ok && archive.MatchString(gitHub+rest)
}

func have(newest string) string {
	if newest == "" {
		return "This project has no versions yet"
	}
	return "The newest one is " + newest
}

// newest is the tag with the highest version. Tags that are no version, or only a try such as
// v2.0.0-beta, do not count.
func newest(tags []string) string {
	best, high := "", []int(nil)
	for _, t := range tags {
		m := release.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		var v []int
		for _, x := range m[1:] {
			n, _ := strconv.Atoi(x) // at most six digits
			v = append(v, n)
		}
		if c := slices.Compare(v, high); c > 0 || c == 0 && cmp.Less(best, t) {
			best, high = t, v
		}
	}
	return best
}

// tags lists the versions of a project, as git itself asks for them. No account is needed.
func (p *Piece) tags(ctx context.Context, project string) (out []string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.github+project+".git/info/refs?service=git-upload-pack", nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub does not answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("there is no such project on GitHub that everyone can read")
	default:
		return nil, fmt.Errorf("GitHub answers: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	text, err := io.ReadAll(io.LimitReader(resp.Body, maxTags))
	if err != nil {
		return nil, fmt.Errorf("GitHub does not answer: %w", err)
	}
	// Each line: its length, a sum, a space and a name such as refs/tags/v1.0.0. The first one
	// also has the abilities of the server after a zero.
	for line := range strings.Lines(string(text)) {
		line, _, _ = strings.Cut(strings.TrimSuffix(line, "\n"), "\x00")
		if _, tag, ok := strings.Cut(line, " refs/tags/"); ok && tagName.MatchString(tag) {
			out = append(out, tag)
		}
	}
	return out, nil
}
