package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/plugins"
)

const pluginsUsage = `Usage: musica plugins                      list the CLAP plugins of this computer
       musica plugins allow "Surge XT"     let Musica use one. Musica asks you first
       musica plugins show "Surge XT"      its settings
       musica plugins forget "Surge XT"    take the permission back
`

func pluginsCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	allowed, err := plugins.List()
	switch {
	case err != nil:
	case len(args) == 0:
		listPlugins(allowed, stdout)
	case len(args) == 2 && args[0] == "allow":
		err = allowPlugin(args[1], stdin, stdout)
	case len(args) == 2 && args[0] == "show":
		err = showPlugin(allowed, args[1], stdout)
	case len(args) == 2 && args[0] == "forget":
		err = forgetPlugin(allowed, args[1], stdout)
	default:
		fmt.Fprint(stderr, pluginsUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "musica:", diag.Clean(err.Error()))
		return 1
	}
	return 0
}

// inside says what is in an allowed file.
func inside(a plugins.Allowed) string {
	var out []string
	for _, p := range a.Plugins {
		kind := "effect"
		if p.Instrument {
			kind = "instrument"
		}
		out = append(out, fmt.Sprintf("%q (%s)", p.Name, kind))
	}
	return strings.Join(out, ", ")
}

func listPlugins(allowed []plugins.Allowed, stdout io.Writer) {
	files := plugins.Find()
	if len(files) == 0 {
		fmt.Fprintln(stdout, "There are no CLAP plugins on this computer. Musica plays everything without them.")
		return
	}
	for _, f := range files {
		i := slices.IndexFunc(allowed, func(a plugins.Allowed) bool { return a.Path == f.Path })
		switch name := diag.Clean(f.Name); {
		case i < 0:
			fmt.Fprintf(stdout, "%s: not allowed. To use it: musica plugins allow %q\n", name, name)
		case allowed[i].Changed():
			fmt.Fprintf(stdout, "%s: has changed since you allowed it, so it is not used. To allow it again: musica plugins allow %q\n", name, name)
		default:
			fmt.Fprintf(stdout, "%s: allowed. It has %s\n", name, inside(allowed[i]))
		}
	}
}

func allowPlugin(name string, stdin io.Reader, stdout io.Writer) error {
	files := slices.DeleteFunc(plugins.Find(), func(f plugins.File) bool { return !strings.EqualFold(f.Name, name) && f.Path != name })
	switch {
	case len(files) == 0:
		return fmt.Errorf("there is no plugin file called %s on this computer. See: musica plugins", name)
	case len(files) > 1:
		var paths []string
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		return fmt.Errorf("there are several. Write one of these in place of the name: %s", strings.Join(paths, ", "))
	}
	f := files[0]
	a, err := plugins.Allow(f, func() bool {
		fmt.Fprintf(stdout, `%s is a program from someone else:
  %s
If you allow it, Musica starts it now to see what it can do, and again whenever a piece uses it.
It can then do everything that you can do on this computer, such as read and change your files.
Musica protects the music from a plugin that crashes, but it does not protect your computer.
Allow it only if you trust the place where you got it.
Type yes to allow it: `, diag.Clean(f.Name), diag.Clean(f.Path))
		line := bufio.NewScanner(stdin)
		return line.Scan() && strings.EqualFold(strings.TrimSpace(line.Text()), "yes")
	})
	if errors.Is(err, plugins.ErrRefused) {
		fmt.Fprintln(stdout, "\nNothing was allowed.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s cannot be used, so it was not allowed: %w", f.Name, err)
	}
	first := a.Plugins[0]
	fmt.Fprintf(stdout, "Allowed. It has %s.\n", inside(a))
	if first.Instrument {
		fmt.Fprintf(stdout, "In a piece: instrument Lead like Piano { plugin %q }\n", first.Name)
	} else {
		fmt.Fprintf(stdout, "In a piece: use Piano as pf { effects { plugin %q } }\n", first.Name)
	}
	fmt.Fprintf(stdout, "Its settings: musica plugins show %q\n", first.Name)
	return nil
}

func showPlugin(allowed []plugins.Allowed, name string, stdout io.Writer) error {
	for _, a := range allowed {
		for _, p := range a.Plugins {
			if !strings.EqualFold(p.Name, name) {
				continue
			}
			fmt.Fprintf(stdout, "%s %s, by %s\n", p.Name, p.Version, p.Vendor)
			for _, x := range p.Params {
				fmt.Fprintf(stdout, "  %q %.0f%%\n", x.Name, x.Percent())
			}
			fmt.Fprintf(stdout, "The numbers are its usual values. In a piece: plugin %q { \"name\" 40%% }\n", p.Name)
			return nil
		}
	}
	return fmt.Errorf("no allowed plugin is called %s. See: musica plugins", name)
}

func forgetPlugin(allowed []plugins.Allowed, name string, stdout io.Writer) error {
	for _, a := range allowed {
		if a.Path != name && !strings.EqualFold(plugins.Base(a.Path), name) && !slices.ContainsFunc(a.Plugins, func(p plugins.Plugin) bool { return strings.EqualFold(p.Name, name) }) {
			continue
		}
		if err := plugins.Forget(a.Path); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s is not used any more. The plugin itself is still on this computer.\n", diag.Clean(plugins.Base(a.Path)))
		return nil
	}
	return fmt.Errorf("no allowed plugin is called %s. See: musica plugins", name)
}
