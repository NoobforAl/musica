// Command package puts musica, musica-engine and their licences into one archive that works on a
// computer without any other tools. Build the engine first, then run:
//
//	go run ./tools/package
//
// The archive appears in dist. For another system, give -os, -arch and the folder -engine
// with an engine that was built there. With -folder, the files go into that folder, without an
// archive; the VS Code extension takes them from there.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// licences lists what is inside the programs, and where the build has each licence.
// {deps} is the folder with the C++ libraries.
var licences = []struct{ name, file string }{
	{"Go standard library", "{go}/LICENSE"},
	{"gomidi/midi", "{midi}/LICENSE"},
	{"miniaudio", "{deps}/miniaudio-src/LICENSE"},
	{"nlohmann/json", "{deps}/json-src/LICENSE.MIT"},
	{"CLAP", "{deps}/clap-src/LICENSE"},
	{"sfizz", "{deps}/sfizz-src/LICENSE"},
	{"Abseil", "{deps}/pinned_absl-src/LICENSE"},
	{"SIMDe", "{deps}/pinned_simde-src/COPYING"},
	{"pugixml", "{deps}/pinned_pugixml-src/LICENSE.md"},
	{"WavPack", "{deps}/pinned_wavpack-src/COPYING"},
	{"dr_libs", "{deps}/pinned_dr_libs-src/LICENSE"},
	{"libaiff", "{deps}/pinned_libaiff-src/LICENSE"},
	{"atomic_queue", "{deps}/sfizz-src/external/atomic_queue/LICENSE"},
	{"cephes", "{deps}/sfizz-src/external/cephes/LICENSE.txt"},
	{"cpuid", "{deps}/sfizz-src/external/cpuid/LICENSE.rst"},
	{"cpuid platform code", "{deps}/sfizz-src/external/cpuid/platform/LICENSE.rst"},
	{"fmidi", "{deps}/sfizz-src/external/fmidi/LICENSE.md"},
	{"hiir", "{deps}/sfizz-src/external/hiir/license.txt"},
	{"jsl", "{deps}/sfizz-src/external/jsl/LICENSE.md"},
	{"KISS FFT", "{deps}/sfizz-src/external/kiss_fft/COPYING"},
	{"mda effects", "{deps}/sfizz-src/external/mda/LICENSE"},
	{"spline", "{deps}/sfizz-src/external/spline/LICENSE"},
	{"st_audiofile", "{deps}/sfizz-src/external/st_audiofile/LICENSE.md"},
	{"Petaluma, the handwritten fonts", "{deps}/petaluma-src/redist/OFL.txt"},
	{"tunings", "{deps}/sfizz-src/external/tunings/LICENSE.md"},
	{"ONNX Runtime", "{deps}/onnxruntime-src/LICENSE"},
	{"What ONNX Runtime contains", "{deps}/onnxruntime-src/ThirdPartyNotices.txt"},
	{"Basic Pitch, by Spotify: its model, and the way from the model to notes, written again in C++", "{deps}/basic-pitch-src/NOTICE"},
	{"The licence of Basic Pitch", "{deps}/basic-pitch-src/LICENSE"},
}

const ffmpegNotice = `FFmpeg
======

Musica uses the FFmpeg libraries (avformat, avcodec, swresample, avutil) under the GNU Lesser
General Public License, version 3. Its text follows, together with the GNU General Public
License, version 3, which it refers to. The libraries are separate files: you may replace
them with your own build of the same version.

This copy is the "lgpl-shared" build n9.1-7-gb19b76de55 of 2026-11-30 by
https://github.com/FFmpeg-Builds/FFmpeg-Builds
The source code is commit b19b76de55 of https://github.com/FFmpeg/FFmpeg
The build scripts, with the source addresses of the libraries inside, are at the first address.

`

const readme = `Musica: a language for composing music
======================================

1. Open a terminal in this folder.
2. Start a piece:   %[1]s init my-song
3. Hear it:         %[1]s play my-song/song.muse
4. All commands:    %[1]s help

To hear recorded instruments: %[1]s sounds

Keep all files of this folder together.
%[2]s
The licences of Musica and of everything it contains are in the folder "licences".
`

func main() {
	log.SetFlags(0)
	goos := flag.String("os", runtime.GOOS, "system: windows, linux or darwin")
	arch := flag.String("arch", runtime.GOARCH, "processor: amd64 or arm64")
	engine := flag.String("engine", "engine/build/release", "folder with musica-engine")
	version := flag.String("version", "", "version of a release, such as 0.1.0")
	deps := flag.String("deps", "engine/build/release/_deps", "folder with the C++ libraries, for their licences")
	folder := flag.String("folder", "", "write only the files, into this folder; what is there is removed")
	flag.Parse()
	if err := pack(*goos, *arch, *engine, *deps, *folder, *version); err != nil {
		log.Fatal(err)
	}
}

const verovioNotice = `Verovio
=======

The program verovio draws the sheet music. It is a program of its own, which Musica starts, and
its licence is the GNU Lesser General Public License, version 3. Its source code is at
https://github.com/rism-digital/verovio, version 6.5.0. You may replace it with your own build.

`

func pack(goos, arch, engine, deps, only, version string) error {
	name := fmt.Sprintf("musica-%s-%s", goos, arch)
	folder := filepath.Join("dist", name)
	if only != "" {
		folder = only
	}
	if err := os.RemoveAll(folder); err != nil { // made by an earlier run
		return err
	}
	if err := os.MkdirAll(filepath.Join(folder, "licences"), 0o755); err != nil {
		return err
	}
	exe, libraries, onnx := "", []string{"libav*", "libsw*"}, "libonnxruntime.so"
	command, warning := "./musica", ""
	switch goos {
	case "windows":
		exe, libraries, onnx = ".exe", []string{"av*.dll", "sw*.dll"}, "onnxruntime.dll"
		command = `.\musica`
		warning = "\nWindows may say that it does not know this program, because it is not signed yet.\nChoose \"More info\", then \"Run anyway\".\n"
	case "darwin":
		onnx = "libonnxruntime.dylib"
		warning = "\nmacOS may refuse the program, because it is not signed yet. Allow it in\nSystem Settings, Privacy & Security.\n"
	}

	flags := "-s -w"
	if version != "" {
		flags += " -X main.version=" + version
	}
	build := exec.Command("go", "build", "-tags", "release", "-trimpath", "-ldflags", flags, "-o", filepath.Join(folder, "musica"+exe), "./cmd/musica")
	build.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return err
	}
	files := []string{filepath.Join(engine, "musica-engine"+exe), filepath.Join(engine, "musica-plugin-host"+exe), filepath.Join(engine, "verovio"+exe),
		filepath.Join(engine, "musica-listen"+exe), filepath.Join(engine, "musica-judge"+exe), filepath.Join(engine, "basic-pitch.onnx"), filepath.Join(engine, onnx)}
	for _, pattern := range libraries {
		found, err := filepath.Glob(filepath.Join(engine, pattern))
		if err != nil || len(found) == 0 {
			return errors.Join(err, fmt.Errorf("no %s in %s", pattern, engine))
		}
		files = append(files, found...)
	}
	for _, f := range files {
		if err := copyFile(f, filepath.Join(folder, filepath.Base(f)), 0o755); err != nil {
			return err
		}
	}
	// The fonts and measurements that Verovio reads.
	if err := os.CopyFS(filepath.Join(folder, "verovio-data"), os.DirFS(filepath.Join(engine, "verovio-data"))); err != nil {
		return err
	}
	if err := copyFile("LICENSE", filepath.Join(folder, "licences", "Musica.txt"), 0o644); err != nil {
		return err
	}
	notices, err := thirdParty(deps)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "licences", "Others.txt"), []byte(notices), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "README.txt"), fmt.Appendf(nil, readme, command, warning), 0o644); err != nil {
		return err
	}
	if only != "" {
		return nil
	}
	archive := folder + ".tar.gz"
	if goos == "windows" {
		archive = folder + ".zip"
	}
	if err := compress(archive, name); err != nil {
		return err
	}
	info, err := os.Stat(archive)
	if err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d MB)\n", archive, info.Size()/1e6)
	return nil
}

func thirdParty(deps string) (string, error) {
	goroot, err := output("go", "env", "GOROOT")
	if err != nil {
		return "", err
	}
	midi, err := output("go", "list", "-m", "-f", "{{.Dir}}", "gitlab.com/gomidi/midi/v2")
	if err != nil {
		return "", err
	}
	places := strings.NewReplacer("{deps}", deps, "{go}", goroot, "{midi}", midi)
	var b strings.Builder
	b.WriteString("Musica contains the work of others. Thank you to all of them.\n\n")
	add := func(name, file string) error {
		text, err := os.ReadFile(file)
		if name != "" {
			fmt.Fprintf(&b, "%s\n%s\n\n", name, strings.Repeat("=", len(name)))
		}
		b.WriteString(strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")) + "\n\n\n")
		return err
	}
	for _, l := range licences {
		if err := add(l.name, places.Replace(l.file)); err != nil {
			return "", err
		}
	}
	b.WriteString(verovioNotice)
	for _, f := range []string{"COPYING.LESSER", "THIRD_PARTY_NOTICES.md"} {
		if err := add("", filepath.Join(deps, "verovio-src", f)); err != nil {
			return "", err
		}
	}
	b.WriteString(ffmpegNotice)
	if err := add("", filepath.Join(deps, "ffmpeg-src", "LICENSE.txt")); err != nil {
		return "", err
	}
	if err := add("", "tools/licences/GPL-3.0.txt"); err != nil {
		return "", err
	}
	return b.String(), nil
}

func output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func copyFile(from, to string, mode fs.FileMode) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, mode)
}

// compress packs dist/name. Programs stay executable, also when packed on Windows.
func compress(archive, name string) (err error) {
	out, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	var add func(path string, info fs.FileInfo, mode fs.FileMode) (io.Writer, error)
	if strings.HasSuffix(archive, ".zip") {
		z := zip.NewWriter(out)
		defer func() { err = errors.Join(err, z.Close()) }()
		add = func(path string, info fs.FileInfo, mode fs.FileMode) (io.Writer, error) {
			h := &zip.FileHeader{Name: path, Method: zip.Deflate, Modified: info.ModTime()}
			h.SetMode(mode)
			return z.CreateHeader(h)
		}
	} else {
		g := gzip.NewWriter(out)
		t := tar.NewWriter(g)
		defer func() { err = errors.Join(err, t.Close(), g.Close()) }()
		add = func(path string, info fs.FileInfo, mode fs.FileMode) (io.Writer, error) {
			return t, t.WriteHeader(&tar.Header{Name: path, Size: info.Size(), Mode: int64(mode), ModTime: info.ModTime(), Typeflag: tar.TypeReg})
		}
	}
	return filepath.WalkDir(filepath.Join("dist", name), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o755)
		if strings.HasSuffix(path, ".txt") {
			mode = 0o644
		}
		inside, err := filepath.Rel("dist", path)
		if err != nil {
			return err
		}
		w, err := add(filepath.ToSlash(inside), info, mode)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	})
}
