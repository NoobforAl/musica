// Site makes the website of Musica from the documents. Run it with: make site
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	music := flag.Bool("music", false, "make the sound and the paper of the pieces again, or only of those that are named after it")
	to := flag.String("to", filepath.Join("dist", "site"), "the folder for the website")
	flag.Parse()
	if err := run(".", *to, *music, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, to string, music bool, only []string) error {
	if music {
		return makeMusic(root, only)
	}
	s, err := build(root)
	if err != nil {
		return err
	}
	if err := s.write(to); err != nil {
		return err
	}
	fmt.Printf("Made %d pages: %s\n", len(s.pages), filepath.Join(to, "index.html"))
	return nil
}
