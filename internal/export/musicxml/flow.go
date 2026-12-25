package musicxml

import (
	"errors"

	"musicalang/internal/ir"
)

// bar is a measure on the page, with its repeat signs.
type bar struct {
	measure int // index into Measures
	begin   bool
	again   int   // how often the repeat that ends here is played; 0 for no repeat
	ending  []int // the times that play the ending which begins here
	closes  []int // the same, where it ends
	last    bool  // no repeat sign follows the ending
}

// maxBars limits a piece whose repeats must be written out.
const maxBars = 20_000

// bars puts the measures in the order of the page. Printed music has repeats with endings, but
// no repeats inside repeats, and no free order of sections. Those are written out in full, and
// out is true.
func bars(t *ir.Timeline) (list []bar, out bool, err error) {
	var write func(flow []ir.Flow) error
	write = func(flow []ir.Flow) error {
		for _, f := range flow {
			if len(list) > maxBars {
				return errors.New("the piece is too long to print, because its repeats must be written out")
			}
			if f.Count == 0 {
				for i := f.From; i < f.To; i++ {
					list = append(list, bar{measure: i})
				}
				continue
			}
			if f.Count > 1 && printable(f) {
				repeat(&list, f)
				continue
			}
			out = out || f.Count > 1
			for k := 1; k <= f.Count; k++ {
				before := len(list)
				if err := write(f.Body); err != nil {
					return err
				}
				last := -1
				for i, e := range f.Ending {
					if e.Number <= k {
						last = i
					}
				}
				if last >= 0 {
					if err := write(f.Ending[last].Body); err != nil {
						return err
					}
				}
				if len(list) == before && len(f.Ending) == 0 {
					break // there is nothing in it
				}
			}
		}
		return nil
	}
	if err := write(t.Flow); err != nil {
		return nil, false, err
	}
	for i, b := range list {
		if b.measure != i {
			out = true
		}
	}
	return list, out || len(list) != len(t.Measures), nil
}

func plainFlow(flow []ir.Flow) bool {
	n := 0
	for _, f := range flow {
		if f.Count != 0 {
			return false
		}
		n += f.To - f.From
	}
	return n > 0
}

// printable reports whether repeat signs can say this.
func printable(f ir.Flow) bool {
	if !plainFlow(f.Body) || len(f.Ending) > 0 && f.Ending[0].Number != 1 {
		return false
	}
	for _, e := range f.Ending {
		if !plainFlow(e.Body) {
			return false
		}
	}
	return true
}

func repeat(list *[]bar, f ir.Flow) {
	add := func(flow []ir.Flow) (first, last int) {
		first = len(*list)
		for _, x := range flow {
			for i := x.From; i < x.To; i++ {
				*list = append(*list, bar{measure: i})
			}
		}
		return first, len(*list) - 1
	}
	first, last := add(f.Body)
	(*list)[first].begin = true
	if len(f.Ending) == 0 {
		(*list)[last].again = f.Count
		return
	}
	for i, e := range f.Ending {
		if e.Number > f.Count {
			break
		}
		to := f.Count
		if i+1 < len(f.Ending) {
			to = min(to, f.Ending[i+1].Number-1)
		}
		var times []int
		for k := e.Number; k <= to; k++ {
			times = append(times, k)
		}
		first, last := add(e.Body)
		(*list)[first].ending = times
		(*list)[last].closes = times
		if to < f.Count || len(times) > 1 {
			(*list)[last].again = len(times)
			if to < f.Count {
				(*list)[last].again++
			}
		} else {
			(*list)[last].last = true
		}
	}
}
