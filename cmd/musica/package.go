package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"musicalang/internal/packages"
	"musicalang/internal/studio"
)

const packageHelp = `Packages bring instruments, sounds and patterns from other people.
Musica copies them into the folder of the piece, and writes them into its muse.toml.

  musica package add github.com/anna/oud
                               Get the newest version of a package from GitHub.
                               For another one: github.com/anna/oud@v1.2.0
  musica package add https://example.org/oud.zip
                               Get a package from another place. A folder or a zip file on
                               this computer works too
  musica package list          Show the packages of this piece
  musica package fetch         Get every package that muse.toml asks for
  musica package remove anna/oud
  musica package credits       Who made them, and under which licence

To make your own:
  musica package new my-scales Start a package, with an example
  musica package check [folder]
                               Look for mistakes in it
  musica package pack [folder] Make the zip file, to share it
`

func packageCommand(args []string, stdout, stderr io.Writer) int {
	word := ""
	if len(args) > 0 {
		word, args = args[0], args[1:]
	}
	need := map[string][2]int{"add": {1, 1}, "list": {0, 0}, "fetch": {0, 0}, "remove": {1, 1}, "credits": {0, 0}, "pack": {0, 1}, "check": {0, 1}, "new": {1, 1}}
	n, ok := need[word]
	if word == "" || word == "help" {
		fmt.Fprint(stdout, packageHelp)
		return 0
	}
	if !ok || len(args) < n[0] || len(args) > n[1] {
		fmt.Fprint(stderr, packageHelp)
		return 2
	}
	var err error
	switch word {
	case "pack":
		err = pack(append(args, ".")[0], stdout)
	case "check":
		err = checkPackage(append(args, ".")[0], stdout)
	case "new":
		err = newPackage(args[0], stdout)
	default:
		err = inPiece(word, args, stdout)
	}
	if err != nil {
		fmt.Fprintln(stderr, "musica:", packages.Plain(err.Error()))
		return 1
	}
	return 0
}

func inPiece(word string, args []string, stdout io.Writer) error {
	p, err := packages.Open(".")
	if err != nil {
		return err
	}
	defer p.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch word {
	case "add":
		return addPackage(ctx, p, args[0], stdout)
	case "remove":
		if err := p.Remove(args[0]); err != nil {
			return err
		}
		if err := p.Record(args[0], nil); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s is removed.\n", args[0])
		return nil
	case "fetch":
		return fetchPackages(ctx, p, stdout)
	}
	if len(p.Packages) == 0 {
		fmt.Fprintln(stdout, "This piece has no packages. To get one, run: musica package add, then its address")
	}
	for _, l := range p.Packages {
		if word == "credits" {
			about, err := p.About(l)
			if err != nil {
				return fmt.Errorf("%s: %w. Run: musica package fetch", l.Name, err)
			}
			printCredits(stdout, about)
			continue
		}
		state, err := p.State(l)
		if err != nil {
			return err
		}
		from := l.From
		if from == "" {
			from = "from this computer"
		}
		fmt.Fprintf(stdout, "%s %s  %s  %s\n", l.Name, l.Version, map[packages.State]string{
			packages.Ready: "ready", packages.Missing: "missing", packages.Changed: "changed on this computer"}[state], from)
	}
	return nil
}

func printCredits(w io.Writer, a packages.About) {
	fmt.Fprintf(w, "%s %s by %s, %s%s\n", a.Name, a.Version, strings.Join(a.Authors, ", "), a.License, after(a.Page))
	for _, r := range a.Recordings {
		fmt.Fprintf(w, "  Recordings in %s by %s, %s%s\n", r.In, r.Author, r.License, after(r.Page))
	}
}

func after(page string) string {
	if page == "" {
		return ""
	}
	return ", " + page
}

func addPackage(ctx context.Context, p *packages.Piece, what string, stdout io.Writer) error {
	added, err := p.Add(ctx, what, func(size int64) { downloading(stdout, size) })
	if packages.InSettings(err) {
		return err
	} else if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	printCredits(stdout, added.About)
	if before, now := added.Before, added.Now; before != nil {
		switch {
		case before.Sum == now.Sum:
		case before.Version == now.Version:
			fmt.Fprintf(stdout, "Take care: it has the same version as before, but other contents.\n")
		default:
			fmt.Fprintf(stdout, "It replaces version %s.\n", before.Version)
		}
		if before.Place() != now.Place() {
			fmt.Fprintf(stdout, "Take care: it comes from another place than before.\n")
		}
	}
	if added.Left > 0 {
		fmt.Fprintf(stdout, "%d files were left out, because they are not music, sound or text.\n", added.Left)
	}
	fmt.Fprintf(stdout, "Ready: %s. Write in your piece:\n", studio.Megabytes(added.Size))
	for i, name := range added.Use {
		if i == 5 {
			fmt.Fprintf(stdout, "  … and more in the folder %s/%s\n", packages.Folder, added.About.Name)
			break
		}
		fmt.Fprintf(stdout, "  use \"%s\"\n", name)
	}
	return nil
}

func downloading(stdout io.Writer, size int64) {
	if size > 0 {
		fmt.Fprintf(stdout, "Downloading %s\n", studio.Megabytes(size))
	}
}

func fetchPackages(ctx context.Context, p *packages.Piece, stdout io.Writer) error {
	some := false
	err := p.Fetch(ctx, func(_ string, size int64) { downloading(stdout, size) },
		func(a packages.About) { printCredits(stdout, a) },
		func(name, version string) {
			some = true
			fmt.Fprintf(stdout, "%s %s: ready\n", name, version)
		})
	if err == nil && !some {
		fmt.Fprintln(stdout, "This piece needs no packages.")
	}
	return err
}

// checked reads the folder of a package, with the checks that everyone who uses it relies on.
func checked(folder string) (*packages.Contents, func(), error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, err
	}
	c, err := packages.ReadFolder(root)
	if err != nil {
		err = fmt.Errorf("%s: %w. To start a package, run: musica package new my-scales", folder, err)
	} else {
		err = c.Check(root)
	}
	if err != nil {
		_ = root.Close()
		return nil, nil, err
	}
	return c, func() { _ = root.Close() }, nil
}

func checkPackage(folder string, stdout io.Writer) error {
	c, done, err := checked(folder)
	if err != nil {
		return err
	}
	defer done()
	printCredits(stdout, c.About)
	for _, left := range c.Left {
		fmt.Fprintln(stdout, "Would be left out:", packages.Plain(filepath.FromSlash(left)))
	}
	hasOwnName(stdout, c)
	fmt.Fprintf(stdout, "No mistakes. To share it, run: musica package pack %s\n", folder)
	return nil
}

func hasOwnName(stdout io.Writer, c *packages.Contents) {
	if strings.HasPrefix(c.About.Name, "me/") {
		fmt.Fprintln(stdout, "Before you share it, write your own name in package.toml, in place of me and Me.")
	}
}

// pack makes a zip file of a folder.
func pack(folder string, stdout io.Writer) (err error) {
	c, done, err := checked(folder)
	if err != nil {
		return err
	}
	defer done()
	name := strings.ReplaceAll(c.About.Name, "/", "-") + "-" + c.About.Version + ".zip"
	out, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is already there. If you shared it, give the new one a higher version in package.toml. If not, delete it first", name)
	} else if err != nil {
		return err
	}
	err = errors.Join(c.Pack(out), out.Close())
	if err != nil {
		_ = os.Remove(name)
		return err
	}
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	printCredits(stdout, c.About)
	for _, left := range c.Left {
		fmt.Fprintln(stdout, "Left out:", packages.Plain(filepath.FromSlash(left)))
	}
	hasOwnName(stdout, c)
	fmt.Fprintf(stdout, "Wrote %s, %s. Put it on a web site, and others can get it with: musica package add, and its address\n", name, studio.Megabytes(info.Size()))
	return nil
}
