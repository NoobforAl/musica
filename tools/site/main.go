// Site makes the website of Musica from the documents. Run it with: make site
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	music := flag.Bool("music", false, "make the sound and the paper of the pieces again")
	to := flag.String("to", filepath.Join("dist", "site"), "the folder for the website")
	flag.Parse()
	if err := run(".", *to, *music); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, to string, music bool) error {
	if music {
		return makeMusic(root)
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
