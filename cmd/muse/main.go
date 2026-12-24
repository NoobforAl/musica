// Command muse is the command-line tool for the Muse music language.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.0.0-dev"

const usage = `Muse: a language for composing music.

Usage:
  muse version    Print the version
  muse help       Show this message
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return 0
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, "muse", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "muse: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	return 0
}
