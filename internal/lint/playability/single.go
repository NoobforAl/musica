package playability

// Quick finds notes that follow each other too quickly for a wind instrument or a voice.
func Quick(times []float64, sung bool, l Limits) (out []Problem) {
	least := stroke
	if sung {
		least = syllable
	}
	quick := 0
	for i := 1; i < len(times); i++ {
		gap := times[i] - times[i-1]
		if gap >= least*l.Slow {
			quick = 0
		} else if quick++; quick > burst {
			out = append(out, Problem{At: i, Kind: Fast, Time: gap})
		}
	}
	return out
}

// Sticks finds strokes that two hands cannot share, and a kick that is too quick for a foot.
// hands is how many drums are struck by hand at each time.
func Sticks(times []float64, hands []int, kick []bool, l Limits) (out []Problem) {
	var struck []float64
	quick := 0
	foot := -1.0
	for i, t := range times {
		for range min(hands[i], 2) {
			// Hands take turns, so each stroke needs the hand of the stroke before the last.
			if n := len(struck); n < 2 || t-struck[n-2] >= stick*l.Slow {
				quick = 0
			} else if quick++; quick > burst {
				out = append(out, Problem{At: i, Kind: Fast, Time: t - struck[n-2]})
			}
			struck = append(struck, t)
		}
		if kick[i] {
			if foot >= 0 && t-foot < pedal*l.Slow {
				out = append(out, Problem{At: i, Kind: Fast, Time: t - foot, Far: 1})
			}
			foot = t
		}
	}
	return out
}
