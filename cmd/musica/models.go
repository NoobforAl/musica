package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/models"
	"musicalang/internal/studio"
)

const modelsHelp = `Write one of these:
  musica models                 List the models, and what is on this computer
  musica models get judge       Download one, or check the one that is here
  musica models remove judge    Delete it`

func modelsCommand(args []string, stdout, stderr io.Writer) int {
	folder, err := models.Folder()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(args) == 0 || len(args) == 1 && args[0] == "list" {
		listModels(folder, stdout)
		return 0
	}
	if len(args) != 2 || args[0] != "get" && args[0] != "remove" {
		fmt.Fprintln(stderr, modelsHelp)
		return 2
	}
	m := models.Find(args[1])
	if m == nil {
		fmt.Fprintf(stderr, "There is no model %q. To see all: musica models\n", args[1])
		return 2
	}
	if args[0] == "get" {
		return getModel(m, folder, stdout, stderr)
	}
	freed, err := m.Remove(folder)
	switch {
	case err != nil:
		fmt.Fprintln(stderr, err)
		return 1
	case freed == 0:
		fmt.Fprintf(stdout, "%s is not on this computer.\n", m.Name)
	default:
		fmt.Fprintf(stdout, "Deleted %s: %s.\n", m.Name, studio.Megabytes(freed))
	}
	return 0
}

func listModels(folder string, stdout io.Writer) {
	fmt.Fprintf(stdout, "Models that learned from recordings, kept in %s:\n\n", folder)
	for _, m := range models.All {
		state := "ready"
		switch left := studio.Megabytes(m.Left(folder)); m.State(folder) {
		case models.Ready:
		case models.Damaged:
			state = "damaged, " + left + " to download"
		case models.Begun:
			state = "begun, " + left + " to download"
		case models.Missing:
			state = left + " to download"
		}
		fmt.Fprintf(stdout, "  %-10s  %s\n", m.Name, state)
		fmt.Fprintf(stdout, "              %s\n", m.Use)
		fmt.Fprintf(stdout, "              %s by %s, %s, %s\n", m.Title, m.Author, m.Licence, m.Changes)
		fmt.Fprintf(stdout, "              %s\n", m.Page)
	}
	fmt.Fprint(stdout, "\nMusica works without them, and never downloads one by itself.\n\n"+modelsHelp+"\n")
}

func getModel(m *models.Model, folder string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if m.State(folder) == models.Ready {
		fmt.Fprintf(stdout, "%s: checking the file\n", m.Name)
		if m.Whole(folder) {
			fmt.Fprintf(stdout, "%s: ready\n", m.Name)
			return 0
		}
		fmt.Fprintf(stdout, "%s: the file is damaged, so it is downloaded again\n", m.Name)
	}
	size := m.File.Size
	fmt.Fprintf(stdout, "%s by %s, %s\n", m.Title, m.Author, m.Licence)
	fmt.Fprintf(stdout, "%s: downloading %s. You can stop with Ctrl+C and go on later.\n", m.Name, studio.Megabytes(size))
	screen, shown, began, first := isTerminal(stdout), time.Time{}, time.Now(), int64(-1)
	err := m.Get(ctx, folder, func(have int64) {
		if first < 0 { // what came earlier says nothing about the speed
			first = have
		}
		if screen && time.Since(shown) > 200*time.Millisecond {
			fmt.Fprintf(stdout, "\r%s: %d%%, %s ", m.Name, 100*have/size, left(time.Since(began), have-first, size-first))
			shown = time.Now()
		}
	})
	if screen {
		fmt.Fprintf(stdout, "\r%-60s\r", "")
	}
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "Stopped. Run the same command to go on from here.")
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, diag.Clean(err.Error()))
		if m.State(folder) == models.Begun {
			fmt.Fprintln(stderr, "What came until now is kept. Run the same command to go on from there.")
		}
		return 1
	}
	fmt.Fprintf(stdout, "%s: ready\n", m.Name)
	return 0
}
