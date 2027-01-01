// Site makes the website of Musica from the documents. Run it with: make site
package main

import (
	"flag"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	music := flag.Bool("music", false, "make the sound and the paper of the pieces again, or only of those that are named after it")
	to := flag.String("to", filepath.Join("dist", "site"), "the folder for the website")
	show := flag.Bool("show", false, "also open the website in a browser, until you press Ctrl+C")
	flag.Parse()
	err := run(".", *to, *music, flag.Args())
	if err == nil && *show {
		err = serve(*to)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// serve shows the website on this computer only. The editor cannot start from a folder.
func serve(folder string) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	address := "http://" + l.Addr().String() + "/"
	fmt.Println("The website is at", address, "until you press Ctrl+C")
	program := []string{"xdg-open"}
	switch runtime.GOOS {
	case "windows":
		program = []string{"rundll32", "url.dll,FileProtocolHandler"}
	case "darwin":
		program = []string{"open"}
	}
	if err := exec.Command(program[0], append(program[1:], address)...).Start(); err != nil {
		fmt.Println("Open this address in your browser.")
	}
	_ = mime.AddExtensionType(".js", "text/javascript") // Windows can have another idea
	_ = mime.AddExtensionType(".mjs", "text/javascript")
	return http.Serve(l, http.FileServer(http.Dir(folder)))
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
