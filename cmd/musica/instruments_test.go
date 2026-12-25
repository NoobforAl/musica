package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestInstruments(t *testing.T) {
	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"", 0, "Violin                G3 to A7     recorded"},
		{"Violin", 0, "pizzicato, staccato, tremolo"},
		{"Alto", 0, "ah eh ee oh oo"},
		{"DrumKit", 0, "kick snare"},
		{"StringQuartet", 0, "violin2    Violin"},
		{"Violinn", 1, "Did you mean Violin?"},
	} {
		var out bytes.Buffer
		if code := run(append([]string{"instruments"}, strings.Fields(c.args)...), &out, &out); code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: %d\n%s", c.args, code, out.String())
		}
	}
}
