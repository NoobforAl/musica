package lsp

import (
	"testing"
)

func TestInstruments(t *testing.T) {
	t.Setenv("MUSICA_SOUNDS", t.TempDir())
	e := start(t, t.TempDir())
	var list struct {
		Instruments []struct {
			Name, Size, From string
			Large, Ready     bool
		}
		Present string
	}
	e.ask("musica/instruments", object{}, &list)
	pianos := 0
	for _, i := range list.Instruments {
		if i.Ready || i.Size == "" || i.From == "" {
			t.Errorf("%+v", i)
		}
		if i.Name == "Piano" {
			pianos++
		}
	}
	if len(list.Instruments) < 40 || pianos != 2 {
		t.Error(len(list.Instruments), "instruments,", pianos, "pianos")
	}
	if p := e.try("musica/getInstruments", object{"names": []string{"Kazoo"}}, nil); p == nil {
		t.Error("there is no Kazoo")
	}
	var done struct{ Changed *int }
	e.ask("musica/updateInstruments", object{}, &done)
	if done.Changed == nil || *done.Changed != 0 {
		t.Error("nothing to update", done.Changed)
	}
}
