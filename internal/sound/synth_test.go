package sound_test

import (
	"encoding/json"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/perform"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

func compile(t *testing.T, text string) *plan.Plan {
	t.Helper()
	diags := &diag.List{}
	music := sema.Compile(syntax.Parse(source.New("song.muse", text), diags), nil, diags)
	if diags.Errors() > 0 {
		t.Fatalf("%s\n%+v", text, diags.Sorted()[0])
	}
	p, err := perform.Piece(music.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const pad = `instrument WarmPad {
    range C2 to C7
    synth {
        wave saw detune 8 cents
        wave square 40% octave -1
        wave noise 5%
        attack 20 ms  decay 300 ms  sustain 70%  release 0.6 seconds
        lowpass 1.2 kHz sharp 30%  highpass 80 hz
        vibrato 5 Hz 20 cents
    }
}
`

func TestSynth(t *testing.T) {
	const want = `{"waves":[{"shape":"saw","level":1,"detune":8},{"shape":"square","level":0.4,"octave":-1},{"shape":"noise","level":0.05}],` +
		`"attack":0.02,"decay":0.3,"sustain":0.7,"release":0.6,"lowpass":{"hertz":1200,"sharp":0.3},"highpass":{"hertz":80},"vibrato":{"hertz":5,"cents":20}}`
	p := compile(t, pad+"composition Song {\n    instrument WarmPad\n    measure 1 { C4 whole }\n}\n")
	if got, _ := json.Marshal(p.Tracks[0].Design); string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The last word about the sound counts, also in an instrument that is like another.
func TestSynthInOthers(t *testing.T) {
	for made, want := range map[string]string{
		"instrument Two like WarmPad { }":                                            "yes",
		"instrument Two like WarmPad { tone organ }":                                 "no",
		"instrument Two like Violin { synth { wave sine } }":                         "yes",
		"instrument Two like Violin { tone organ  synth { wave sine }  volume 50% }": "yes",
		"instrument Two {\n    layer Violin { synth { wave sine }  octave -1 }\n    layer Piano { volume 60% }\n    layer Air { synth { wave noise } }\n}": "yes no yes",
	} {
		p := compile(t, pad+made+"\ncomposition Song {\n    instrument Two\n    measure 1 { C4 whole }\n}\n")
		var got []string
		for _, x := range p.Tracks {
			got = append(got, map[bool]string{true: "yes", false: "no"}[x.Design != nil])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v", made, got)
		}
	}
}

// The words of a synth can still be names everywhere else.
func TestSynthWordsAreNames(t *testing.T) {
	compile(t, "use Violin as wave\nuse Piano as attack\npattern Decay(sharp) { sharp whole }\ncomposition Song {\n    measure 1 {\n        wave. Decay(C4)\n        attack. C4 whole\n    }\n}\n")
}
