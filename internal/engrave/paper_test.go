package engrave

import (
	"strings"
	"testing"
)

func TestPapers(t *testing.T) {
	page := func(height string) string {
		return `<svg viewBox="0 0 2100 ` + height + `" id="a"><svg class="definition-scale" color="black" viewBox="0 0 21000 ` + height + `0"><g color="black"/></svg></svg>`
	}
	s := Score{Hand: true, Pages: []string{page("735"), page("4200")}}
	got := s.Papers()
	for i, want := range [][]string{
		{`width="210mm" height="297mm" viewBox="0 0 2100 2970"`, `viewBox="0 0 21000 29700"`, handPaper},
		{`width="210mm" height="420mm" viewBox="0 0 2100 4200"`, `viewBox="0 0 21000 42000"`, handPaper},
	} {
		for _, w := range want {
			if !strings.Contains(got[i], w) {
				t.Errorf("no %s in %s", w, got[i])
			}
		}
		if strings.Contains(got[i], "black") {
			t.Error("black ink on a page written by hand", got[i])
		}
	}
	s.Hand = false
	if p := s.Papers()[0]; !strings.Contains(p, `fill="white"`) || !strings.Contains(p, `color="black"`) {
		t.Error(p)
	}
}
