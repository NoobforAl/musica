// Command tidy runs clang-tidy on C++ files, several at the same time. It remembers which files
// passed and does not check them again until something changes that can change the answer: the
// file, a header, the settings, how it is compiled, or clang-tidy itself.
//
//	go run ./tools/tidy [-fix] [-build folder] files...
//
// With -fix it corrects what clang-tidy can, and does not fail for the rest.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

func main() {
	log.SetFlags(0)
	build := flag.String("build", "engine/build/release", "folder with compile_commands.json")
	fix := flag.Bool("fix", false, "correct the files")
	flag.Parse()
	failed, err := tidy(*build, flag.Args(), *fix)
	if err != nil {
		log.Fatal(err)
	}
	if failed > 0 && !*fix {
		log.Fatalf("clang-tidy: %d of %d files have problems. To correct some of them, run: make fix-cpp", failed, flag.NArg())
	}
}

func tidy(build string, files []string, fix bool) (failed int, err error) {
	marks, err := marksOf(build, files)
	if err != nil {
		return 0, err
	}
	memory := filepath.Join(build, "tidy.json")
	passed := map[string]string{} // the mark that each file had when it passed
	if data, err := os.ReadFile(memory); err == nil {
		_ = json.Unmarshal(data, &passed) // if it is broken, all files are checked
	}
	todo := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return passed[f] == marks[f] })
	fmt.Printf("clang-tidy: %d files, %d of them did not change\n", len(files), len(files)-len(todo))

	var wait sync.WaitGroup
	var one sync.Mutex
	var wrong []string
	room := make(chan bool, max(1, runtime.NumCPU()/2)) // other programs need some of the computer
	for _, f := range todo {
		wait.Go(func() {
			room <- true
			out, err := exec.Command("clang-tidy", "--quiet", "-p", build, f).Output()
			<-room
			one.Lock()
			defer one.Unlock()
			if err == nil {
				passed[f] = marks[f]
				return
			}
			wrong = append(wrong, f)
			if !fix {
				fmt.Printf("%s\n%s\n", f, bytes.TrimSpace(out))
			}
		})
	}
	wait.Wait()
	data, err := json.MarshalIndent(passed, "", " ")
	if err == nil {
		err = os.WriteFile(memory, data, 0o644)
	}
	if err != nil {
		return 0, err
	}
	if fix {
		slices.Sort(wrong)
		for _, f := range wrong { // one after another: two files could change the same header
			fmt.Println("Correcting", f)
			// What it cannot correct is an error here too. The check that follows shows it.
			_ = exec.Command("clang-tidy", "--quiet", "--fix", "--warnings-as-errors=-*", "-p", build, f).Run()
		}
	}
	return len(wrong), nil
}

// marksOf gives each file a mark that changes with everything that its result depends on.
func marksOf(build string, files []string) (map[string]string, error) {
	version, err := exec.Command("clang-tidy", "--version").Output()
	if err != nil {
		return nil, fmt.Errorf("clang-tidy does not start: %w", err)
	}
	same := []string{".clang-tidy", "engine/CMakeLists.txt"}
	// A change in any header checks all files again. That is simple, and never wrong.
	err = filepath.WalkDir("engine", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "build":
			return fs.SkipDir
		case !d.IsDir() && (filepath.Ext(path) == ".h" || filepath.Ext(path) == ".cmake"):
			same = append(same, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	all := sha256.New()
	all.Write(version)
	for _, f := range same {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(all, "%s %d\n%s", f, len(data), data)
	}

	data, err := os.ReadFile(filepath.Join(build, "compile_commands.json"))
	if err != nil {
		return nil, err
	}
	var commands []struct{ File, Command string }
	if err := json.Unmarshal(data, &commands); err != nil {
		return nil, fmt.Errorf("compile_commands.json: %w", err)
	}
	marks := map[string]string{}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		mark := sha256.New()
		fmt.Fprintf(mark, "%x\n%s", all.Sum(nil), text)
		for _, c := range commands {
			if strings.HasSuffix(filepath.ToSlash(c.File), "/"+filepath.ToSlash(f)) {
				fmt.Fprintf(mark, "\n%s", c.Command)
			}
		}
		marks[f] = hex.EncodeToString(mark.Sum(nil))
	}
	return marks, nil
}
