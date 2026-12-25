package sounds

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits for sound files that come with a piece.
const (
	maxText  = 4 << 20 // bytes of one file, and of everything after includes and definitions
	maxDepth = 8       // files inside files
	maxNames = 1000    // definitions
	maxName  = 64      // bytes in the name of a definition
)

var (
	opcodeStart = regexp.MustCompile(`[A-Za-z0-9_]+=`)
	opcodeName  = regexp.MustCompile(`^[a-z0-9_]+$`)
	headerName  = regexp.MustCompile(`^[a-z0-9_]+$`)
	made        = regexp.MustCompile(`^\*[a-z0-9]+$`) // *sine and others are made, not read
	// Words for people, and pictures. Musica shows neither.
	unused = regexp.MustCompile(`label|^image|^md5$`)
)

// ReadSFZ reads a sound file that came with a piece, and returns it as plain text for the
// engine. People share pieces, so nothing in it may lead out of the folder, not even to look
// whether a file exists: on Windows, a name such as \\server\x signs in to that server.
// The sampler gets only what was checked here, and never reads the file itself. In the text,
// the places of recordings are counted from the folder of root, exactly as they were checked.
func ReadSFZ(root *os.Root, name string) (string, error) {
	r := &reader{root: root, folder: path.Dir(filepath.ToSlash(name)), defined: map[string]string{}}
	if err := r.file(filepath.ToSlash(name), 0); err != nil {
		return "", fmt.Errorf("the sound file %s cannot be used: %w", name, err)
	}
	if !r.regions {
		return "", fmt.Errorf("the sound file %s has no recordings", name)
	}
	return r.out.String(), nil
}

type reader struct {
	root    *os.Root
	folder  string // of the first file; all places are counted from it
	defined map[string]string
	before  string // the default_path
	regions bool
	read    int
	grown   int // bytes made by definitions
	out     strings.Builder
}

func (r *reader) file(name string, depth int) error {
	if depth > maxDepth {
		return errors.New("its files include each other too deeply")
	}
	if !local(name) {
		return fmt.Errorf("%q is not in the folder of the piece", name)
	}
	f, err := r.root.Open(filepath.FromSlash(name))
	if err != nil {
		return fmt.Errorf("%s is missing, or it is not in the folder of the piece", name)
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file", name)
	}
	text, err := io.ReadAll(io.LimitReader(f, maxText+1))
	if err != nil {
		return err
	}
	if r.read += len(text); r.read > maxText {
		return errors.New("it is too long")
	}
	// Other alphabets could turn into another name on the way to the sampler.
	if !utf8.Valid(text) {
		return fmt.Errorf("%s is not UTF-8 text", name)
	}
	for line := range strings.Lines(uncomment(string(text))) {
		if err := r.line(strings.TrimSpace(line), depth); err != nil {
			return err
		}
		if r.out.Len() > maxText {
			return errors.New("it is too long")
		}
	}
	return nil
}

// uncomment takes away comments: from // to the end of the line, and between /* and */.
func uncomment(s string) string {
	var out strings.Builder
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	for {
		i := strings.Index(s, "/")
		if i < 0 || i+1 == len(s) {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:i])
		var end, skip int
		switch s[i+1] {
		case '/':
			end = strings.Index(s[i:], "\n")
		case '*':
			end, skip = strings.Index(s[i:], "*/"), 2
		default:
			out.WriteByte('/')
			s = s[i+1:]
			continue
		}
		if end < 0 {
			return out.String()
		}
		out.WriteByte(' ')
		s = s[i+end+skip:]
	}
}

func (r *reader) line(s string, depth int) error {
	for s != "" {
		if rest, ok := strings.CutPrefix(s, "#define"); ok {
			f := strings.Fields(rest)
			if len(f) < 2 || len(f[0]) < 2 || f[0][0] != '$' {
				return fmt.Errorf("this part makes no sense: %q", s)
			}
			value, err := r.expand(f[1])
			if err != nil {
				return err
			}
			if r.defined[f[0][1:]] = value; len(r.defined) > maxNames || len(f[0]) > maxName {
				return errors.New("it has too many or too long definitions")
			}
			_, s, _ = strings.Cut(rest, f[0])
			_, s, _ = strings.Cut(s, f[1])
			s = strings.TrimSpace(s)
			continue
		}
		if rest, ok := strings.CutPrefix(s, "#include"); ok {
			f := strings.SplitN(rest, `"`, 3)
			if len(f) < 3 || strings.TrimSpace(f[0]) != "" {
				return fmt.Errorf("this part makes no sense: %q", s)
			}
			name, err := r.expand(f[1])
			if err != nil {
				return err
			}
			if err := r.file(join(r.folder, name), depth+1); err != nil {
				return err
			}
			s = strings.TrimSpace(f[2])
			continue
		}
		var part string
		part, s = s, ""
		for _, word := range []string{"#define", "#include"} {
			if i := strings.Index(part, word); i > 0 {
				part, s = part[:i], part[i:]+s
			}
		}
		part, err := r.expand(part)
		if err != nil {
			return err
		}
		if err := r.words(part); err != nil {
			return err
		}
	}
	return nil
}

// expand puts in the values of definitions. As in the sampler, the shortest name counts.
func (r *reader) expand(s string) (string, error) {
	if !strings.Contains(s, "$") {
		return s, nil
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' {
			found := false
			for end := i + 2; end <= min(len(s), i+maxName) && !found; end++ {
				if v, ok := r.defined[s[i+1:end]]; ok {
					if r.grown += len(v); r.grown > maxText {
						return "", errors.New("it is too long")
					}
					out.WriteString(v)
					i, found = end-1, true
				}
			}
			if found {
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String(), nil
}

// words reads headers such as <region>, and opcodes such as lokey=60.
func (r *reader) words(s string) error {
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		if s[0] == '<' {
			name, rest, ok := strings.Cut(s[1:], ">")
			if !ok || !headerName.MatchString(name) {
				return fmt.Errorf("this part makes no sense: %q", s)
			}
			if name == "control" {
				r.before = ""
			}
			r.regions = r.regions || name == "region"
			fmt.Fprintf(&r.out, "<%s>\n", name)
			s = rest
			continue
		}
		at := opcodeStart.FindStringIndex(s)
		if at == nil || at[0] != 0 {
			return fmt.Errorf("this part makes no sense: %q", s)
		}
		name, value := strings.ToLower(s[:at[1]-1]), s[at[1]:]
		s = ""
		// The value ends at the next opcode or header.
		for _, next := range opcodeStart.FindAllStringIndex(value, -1) {
			if next[0] > 0 && (value[next[0]-1] == ' ' || value[next[0]-1] == '\t') {
				value, s = value[:next[0]], value[next[0]:]
				break
			}
		}
		if i := strings.IndexByte(value, '<'); i >= 0 {
			value, s = value[:i], value[i:]+s
		}
		if err := r.opcode(name, strings.TrimSpace(value)); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) opcode(name, value string) error {
	if unused.MatchString(name) {
		return nil
	}
	value = strings.ReplaceAll(value, `\`, "/")
	switch {
	case !opcodeName.MatchString(name) || name == "base64data":
		return fmt.Errorf("this part makes no sense: %s", name)
	case name == "default_path":
		r.before = value
		return nil
	case name == "sample" && !made.MatchString(value):
		file := join(r.folder, r.before+value)
		if !local(file) {
			return fmt.Errorf("%q is not in the folder of the piece", r.before+value)
		}
		if r.root == nil {
			// Musica's own text. The files are checked against the catalogue.
		} else if info, err := r.root.Stat(filepath.FromSlash(file)); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("the recording %s is missing, or it is not in the folder of the piece", file)
		}
		value = file
		if strings.Contains(value, "=") {
			return fmt.Errorf("the name of the recording %s has a sign that Musica cannot read", file)
		}
	case strings.ContainsAny(value, "/:=") || strings.Contains(value, ".."):
		return fmt.Errorf("this part makes no sense: %s=%s", name, value)
	}
	// Nothing may be left that the sampler reads in another way.
	// It drops spaces at both ends, so " /x" would become "/x".
	if value != strings.TrimSpace(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return fmt.Errorf("this name has spaces or signs that cannot be used: %q", value)
	}
	if !utf8.ValidString(value) || strings.ContainsAny(value, "$<>\x00") || strings.Contains(value, "/*") || strings.Contains(value, "#define") || strings.Contains(value, "#include") {
		return fmt.Errorf("this part makes no sense: %s=%s", name, value)
	}
	fmt.Fprintf(&r.out, "%s=%s\n", name, value)
	return nil
}

// join adds a name to a folder without hiding a name that starts somewhere else.
func join(folder, name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") {
		return name
	}
	return path.Join(folder, name)
}

func local(name string) bool {
	return !strings.Contains(name, ":") && filepath.IsLocal(filepath.FromSlash(name))
}
