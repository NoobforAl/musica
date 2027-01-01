package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/sounds"
	"musicalang/internal/studio"
)

const soundsHelp = `Write one of these:
  musica sounds                      List the recorded instruments
  musica sounds get song.muse        Download what a piece needs
  musica sounds get Violin Cello     Download whole instruments
  musica sounds get all              Download everything
  musica sounds get Piano --large    Also the version with many more recordings
  musica sounds update               Bring what is new, and repair what is damaged
  musica sounds remove Violin        Delete the recordings of an instrument
  musica sounds remove unused        Delete files that Musica does not use any more
  musica sounds credits              Who recorded them`

func soundsCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	d := &loader{catalog: sounds.Load(), stdout: stdout, stderr: stderr}
	var err error
	if d.folder, err = sounds.Folder(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(args) == 0 {
		d.list()
		return 0
	}
	rest := args[1:]
	switch {
	case args[0] == "credits" && len(rest) == 0:
		d.credits()
		return 0
	case args[0] == "get" && len(rest) > 0:
		return d.get(rest)
	case args[0] == "update" && len(rest) == 0:
		return d.update()
	case args[0] == "remove" && len(rest) == 1 && rest[0] == "unused":
		return d.clean(stdin)
	case args[0] == "remove" && len(rest) > 0:
		return d.remove(rest)
	}
	fmt.Fprintln(stderr, soundsHelp)
	return 2
}

// loader is one call of musica sounds.
type loader struct {
	catalog        *sounds.Catalog
	folder         string
	stdout, stderr io.Writer
}

func (d *loader) list() {
	fmt.Fprintf(d.stdout, "Recorded instruments, kept in %s:\n\n", d.folder)
	var left int64
	seen := map[string]bool{} // some instruments share recordings
	for _, name := range d.catalog.Names() {
		i := d.catalog.Instruments[name]
		state := "ready"
		if missing := d.catalog.Lacks(d.folder, name, false); len(missing) > 0 {
			state = studio.Megabytes(sounds.Size(missing)) + " to download"
			for _, f := range missing {
				if place := i.Source + "/" + f.Path; !seen[place] {
					seen[place] = true
					left += sounds.Size([]sounds.File{f})
				}
			}
		}
		s := d.catalog.Sources[i.Source]
		fmt.Fprintf(d.stdout, "  %-20s  %-18s  %s, %s\n", name, state, s.Name, s.Licence)
		if i.Large != nil {
			state := "ready"
			if missing := d.catalog.Lacks(d.folder, name, true); len(missing) > 0 {
				state = studio.Megabytes(sounds.Size(missing)) + " to download"
			}
			fmt.Fprintf(d.stdout, "  %-20s  %-18s  with many more recordings: musica sounds get %s --large\n", "  large", state, name)
		}
	}
	fmt.Fprintf(d.stdout, "\nOn this computer: %s.", studio.Megabytes(d.catalog.Present(d.folder)))
	if left > 0 {
		fmt.Fprintf(d.stdout, " To download all the others: %s.", studio.Megabytes(left))
	}
	fmt.Fprint(d.stdout, "\n\n"+strings.TrimPrefix(soundsHelp, "Write one of these:\n")+"\n")
}

func (d *loader) credits() {
	for _, name := range d.catalog.Names() {
		s := d.catalog.Sources[d.catalog.Instruments[name].Source]
		fmt.Fprintf(d.stdout, "%s: %s by %s, %s, %s\n", name, s.Name, s.Author, s.Licence, s.Page)
		if s.Changes != "" {
			fmt.Fprintf(d.stdout, "  Changed for Musica: %s\n", s.Changes)
		}
		// These ask that a credit leads to them too.
		if version, by := strings.CutPrefix(s.Licence, "CC BY "); by {
			fmt.Fprintf(d.stdout, "  The licence: https://creativecommons.org/licenses/by/%s/\n", version)
		}
	}
}

func (d *loader) get(args []string) int {
	large := false
	var pieces, names []string
	for _, a := range args {
		switch {
		case a == "--large":
			large = true
		case strings.HasSuffix(a, ".muse"):
			pieces = append(pieces, a)
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(d.stderr, "unknown option %s\n", a)
			return 2
		default:
			names = append(names, a)
		}
	}
	names, err := d.catalog.Find(names)
	if err != nil {
		fmt.Fprintf(d.stderr, "%s. To see all: musica sounds\n", strings.ToUpper(err.Error()[:1])+err.Error()[1:])
		return 2
	}
	if large && !slices.ContainsFunc(names, func(n string) bool { return d.catalog.Instruments[n].Large != nil }) {
		fmt.Fprintln(d.stderr, "None of these has a large version. To see which do: musica sounds")
		return 2
	}
	var steps []sounds.Step
	for _, name := range names {
		steps = append(steps, sounds.Step{Name: name, Files: d.catalog.Lacks(d.folder, name, large)})
	}
	for _, piece := range pieces {
		music, ok := compile(piece, d.stderr)
		if !ok {
			return 1
		}
		files, err := studio.Needed(music, d.folder)
		if err != nil {
			fmt.Fprintln(d.stderr, err)
			return 1
		}
		for _, name := range d.catalog.Names() {
			if list, ok := files[name]; ok {
				steps = append(steps, sounds.Step{Name: name, Files: list})
			}
		}
	}
	if len(names) > 0 {
		if err := d.catalog.Want(d.folder, names, large); err != nil {
			fmt.Fprintln(d.stderr, err)
			return 1
		}
	}
	return d.fetch(steps)
}

// fetch downloads several instruments and says how far it is.
func (d *loader) fetch(steps []sounds.Step) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	seen := map[string]bool{}
	var total, got int64
	for i := range steps {
		source := d.catalog.Instruments[steps[i].Name].Source
		steps[i].Files = slices.DeleteFunc(slices.Clone(steps[i].Files), func(f sounds.File) bool {
			again := seen[source+"/"+f.Path]
			seen[source+"/"+f.Path] = true
			return again
		})
		total += sounds.Size(steps[i].Files)
	}
	if total > 0 && len(steps) > 1 {
		fmt.Fprintf(d.stdout, "%s to download. You can stop with Ctrl+C and go on later.\n", studio.Megabytes(total))
	}
	screen, shown, began := isTerminal(d.stdout), time.Time{}, time.Now()
	for _, s := range steps {
		size := sounds.Size(s.Files)
		if size == 0 {
			fmt.Fprintf(d.stdout, "%s: ready\n", s.Name)
			continue
		}
		fmt.Fprintf(d.stdout, "%s: downloading %s", s.Name, studio.Megabytes(size))
		err := d.catalog.Get(ctx, d.folder, s.Name, s.Files, func(n int64) {
			got += n
			if screen && time.Since(shown) > 200*time.Millisecond {
				fmt.Fprintf(d.stdout, "\r%s: downloading %s, %d%% of everything, %s ", s.Name, studio.Megabytes(size), 100*got/total, left(time.Since(began), got, total))
				shown = time.Now()
			}
		})
		if err != nil {
			fmt.Fprintf(d.stderr, "\n%s\nRun the same command to go on from here.\n", diag.Clean(err.Error()))
			return 1
		}
		if screen {
			fmt.Fprintf(d.stdout, "\r%-78s\r%s: %s", "", s.Name, studio.Megabytes(size))
		}
		fmt.Fprint(d.stdout, ". Ready.\n")
	}
	return 0
}

// left says how long a download still takes at the speed until now.
func left(since time.Duration, got, total int64) string {
	if since < 3*time.Second || got == 0 {
		return ""
	}
	t := time.Duration(float64(since) * float64(total-got) / float64(got))
	if t < time.Minute {
		return "less than a minute left  "
	}
	return fmt.Sprintf("about %d min left  ", int(t.Minutes()+0.5))
}

func (d *loader) update() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	present := d.catalog.Present(d.folder)
	if present == 0 && len(d.catalog.Kept(d.folder)) == 0 {
		fmt.Fprintln(d.stdout, "There are no recordings on this computer yet. To get them all: musica sounds get all")
		return 0
	}
	fmt.Fprintf(d.stdout, "Checking %s of recordings", studio.Megabytes(present))
	var read int64
	screen, shown := isTerminal(d.stdout), time.Time{}
	damaged, err := d.catalog.Check(ctx, d.folder, func(n int64) {
		read += n
		if screen && time.Since(shown) > 200*time.Millisecond {
			fmt.Fprintf(d.stdout, "\rChecking %s of recordings, %d%% ", studio.Megabytes(present), 100*read/max(present, 1))
			shown = time.Now()
		}
	})
	fmt.Fprintln(d.stdout)
	var steps []sounds.Step
	if err == nil {
		steps, err = d.catalog.Update(d.folder, damaged)
	}
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 1
	}
	if len(damaged) > 0 {
		fmt.Fprintf(d.stdout, "Damaged files, which are downloaded again: %d\n", len(damaged))
	}
	if code := d.fetch(steps); code != 0 {
		return code
	}
	if len(steps) == 0 {
		fmt.Fprintln(d.stdout, "Everything is up to date.")
	}
	if old, err := d.catalog.Unused(d.folder); err == nil && len(old) > 0 {
		fmt.Fprintf(d.stdout, "%s are not used any more. To delete them: musica sounds remove unused\n", studio.Megabytes(sizeOf(old)))
	}
	return 0
}

func sizeOf(old []sounds.Old) (total int64) {
	for _, o := range old {
		total += o.Size
	}
	return total
}

func (d *loader) remove(args []string) int {
	if slices.ContainsFunc(args, func(a string) bool { return strings.EqualFold(a, "all") }) {
		fmt.Fprintf(d.stderr, "To delete everything, delete this folder: %s\n", d.folder)
		return 2
	}
	names, err := d.catalog.Find(args)
	if err != nil {
		fmt.Fprintf(d.stderr, "%s. To see all: musica sounds\n", strings.ToUpper(err.Error()[:1])+err.Error()[1:])
		return 2
	}
	freed, also, err := d.catalog.Remove(d.folder, names)
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 1
	}
	fmt.Fprintf(d.stdout, "Deleted %s: %s.\n", strings.Join(names, ", "), studio.Megabytes(freed))
	if len(also) > 0 {
		fmt.Fprintf(d.stdout, "The same recordings were also used by %s.\n", strings.Join(also, ", "))
	}
	return 0
}

func (d *loader) clean(stdin io.Reader) int {
	old, err := d.catalog.Unused(d.folder)
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 1
	}
	if len(old) == 0 {
		fmt.Fprintln(d.stdout, "There is nothing to delete.")
		return 0
	}
	fmt.Fprintf(d.stdout, "Musica does not use these %d files (%s):\n", len(old), studio.Megabytes(sizeOf(old)))
	for i, o := range old {
		if i == 10 {
			fmt.Fprintf(d.stdout, "  and %d more\n", len(old)-10)
			break
		}
		fmt.Fprintf(d.stdout, "  %s\n", diag.Clean(o.Place))
	}
	fmt.Fprint(d.stdout, "Type yes to delete them: ")
	if !yes(stdin) {
		fmt.Fprintln(d.stdout, "\nNothing was deleted.")
		return 0
	}
	if err := d.catalog.Clean(d.folder, old); err != nil {
		fmt.Fprintln(d.stderr, err)
		return 1
	}
	fmt.Fprintf(d.stdout, "Deleted %s.\n", studio.Megabytes(sizeOf(old)))
	return 0
}

// yes reads one answer. It reads letter by letter, because what comes after the line can be
// for someone else, such as the keys while a piece plays.
func yes(stdin io.Reader) bool {
	var line []byte
	one := make([]byte, 1)
	for len(line) < 100 {
		n, err := stdin.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				break
			}
			line = append(line, one[0])
		}
		if err != nil {
			break
		}
	}
	return strings.EqualFold(strings.TrimSpace(string(line)), "yes")
}

// offer asks whether to download what a piece needs. It only asks a person: not in a script,
// where nobody can answer.
func (r *request) offer(missing studio.Missing, stdin io.Reader, stdout, stderr io.Writer) bool {
	if stdin == nil || !isTerminal(stdout) || !fromTerminal(stdin) {
		return false
	}
	fmt.Fprintf(stdout, "These instruments have recordings that sound much better: %s (%s).\nType yes to download them now, or press Enter to go on with the simple sounds: ", missing.Instruments(), studio.Megabytes(missing.Size))
	if !yes(stdin) {
		return false
	}
	d := &loader{catalog: sounds.Load(), stdout: stdout, stderr: stderr}
	var err error
	if d.folder, err = sounds.Folder(); err != nil {
		return false
	}
	return d.get([]string{r.song}) == 0
}

func fromTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && isTerminal(f)
}
