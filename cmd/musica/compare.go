package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/judging"
	"musicalang/internal/models"
	"musicalang/internal/studio"
)

const compareHelp = `musica compare needs two sound files:
  musica compare before.wav after.wav           Show what is different
  musica compare before.wav after.wav --json    The same for other programs
To make a sound file from a piece: musica render song.muse`

// scales are what the model judges, in the order in which they are shown.
var scales = []struct{ key, name string }{
	{"enjoyment", "Pleasant to hear"},
	{"usefulness", "Useful for other work"},
	{"complexity", "Complex"},
	{"quality", "Clean recording"},
}

// compared is one file in the answer for other programs.
type compared struct {
	File string `json:"file"`
	judging.Heard
}

func compare(args []string, stdout, stderr io.Writer) int {
	var files []string
	machine := false
	for _, a := range args {
		switch {
		case a == "--json":
			machine = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "musica: unknown option %s\n", a)
			return 2
		default:
			files = append(files, a)
		}
	}
	if len(files) != 2 || strings.HasSuffix(files[0], ".muse") || strings.HasSuffix(files[1], ".muse") {
		fmt.Fprintln(stderr, compareHelp)
		return 2
	}
	if one, err := os.Stat(files[0]); err == nil {
		if two, err := os.Stat(files[1]); err == nil && os.SameFile(one, two) {
			fmt.Fprintln(stderr, "Both names are the same file, so there is nothing to compare.")
			return 2
		}
	}
	model, state, err := judgeModel()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if model != "" && !machine && isTerminal(stdout) {
		fmt.Fprintln(stdout, "Listening. Long files take some minutes.")
	}
	heard, err := judging.Measure(ctx, model, files...)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			fmt.Fprintln(stderr, diag.Clean(err.Error()))
		}
		return 1
	}
	for i, h := range heard {
		if h.Loudness == nil {
			fmt.Fprintf(stderr, "%s is silent, so there is nothing to compare.\n", diag.Clean(files[i]))
			return 1
		}
	}
	if machine {
		text, err := json.Marshal(struct {
			Before compared `json:"before"`
			After  compared `json:"after"`
			Judge  string   `json:"judge"` // ready, missing or damaged
		}{compared{files[0], heard[0]}, compared{files[1], heard[1]}, state})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, string(text))
		return 0
	}
	showCompared(stdout, heard[0], heard[1], state)
	return 0
}

// judgeModel returns the file of the model, or "" and why it cannot be used.
func judgeModel() (file, state string, err error) {
	folder, err := models.Folder()
	if err != nil {
		return "", "", err
	}
	switch models.Judge.State(folder) {
	case models.Ready:
		return models.Judge.Place(folder), "ready", nil
	case models.Damaged:
		return "", "damaged", nil
	case models.Missing, models.Begun:
	}
	return "", "missing", nil
}

// row is one line of the table.
func row(w io.Writer, name string, before, after *float64, digits int, unit string) {
	write := func(x *float64) string {
		if x == nil {
			return "-"
		}
		return strings.TrimSpace(number(*x, digits) + " " + unit)
	}
	difference := ""
	if before != nil && after != nil {
		if difference = number(*after-*before, digits); !strings.HasPrefix(difference, "-") && strings.Trim(difference, "0.") != "" {
			difference = "+" + difference
		}
	}
	fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  %-22s %12s %12s %12s", name, write(before), write(after), difference), " "))
}

// number writes a number, and never "-0.0".
func number(x float64, digits int) string {
	step := math.Pow(10, float64(digits))
	return fmt.Sprintf("%.*f", digits, math.Round(x*step)/step+0)
}

func showCompared(w io.Writer, before, after judging.Heard, state string) {
	fmt.Fprintf(w, "  %-22s %12s %12s %12s\n", "", "Before", "After", "Difference")
	line := func(name string, of func(judging.Heard) float64, digits int, unit string) {
		b, a := of(before), of(after)
		row(w, name, &b, &a, digits, unit)
	}
	line("Length", func(h judging.Heard) float64 { return h.Seconds }, 1, "s")
	row(w, "Loudness", before.Loudness, after.Loudness, 1, "LUFS")
	line("Highest wave", func(h judging.Heard) float64 { return 20 * math.Log10(max(h.Peak, 1e-6)) }, 1, "dB")
	fmt.Fprintln(w, "\nAt the same loudness:")
	line("Clicks", func(h judging.Heard) float64 { return float64(h.Clicks) }, 0, "")
	row(w, "Quietest moments", before.Noise, after.Noise, 1, "dB")
	line("Brightness", func(h judging.Heard) float64 { return h.Brightness }, 0, "Hz")
	line("Width, from 0 to 1", func(h judging.Heard) float64 { return h.Width }, 2, "")
	switch state {
	case "missing":
		fmt.Fprintf(w, "\nA model can judge both files too. To download it (%s): musica models get judge\n", studio.Megabytes(models.Judge.File.Size))
		return
	case "damaged":
		fmt.Fprintln(w, "\nThe model that judges both files is damaged. To repair it: musica models get judge")
		return
	}
	shown := false
	for _, s := range scales {
		b, one := before.Scores[s.key]
		a, two := after.Scores[s.key]
		if !one || !two {
			continue
		}
		if !shown {
			fmt.Fprintln(w, "\nWhat the model thinks, from 1 to 10:")
			shown = true
		}
		row(w, s.name, &b, &a, 1, "")
	}
	if !shown {
		fmt.Fprintln(w, "\nThe model gave no scores for these files.")
		return
	}
	fmt.Fprintln(w, "\nThe model hears 10 seconds at a time, in mono, and nothing above 8000 Hz. It is only a hint: your ears decide.")
}
