package listening

import (
	"bufio"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"musicalang/internal/analysis"
	"musicalang/internal/ir"
	"musicalang/internal/lint"
	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

// Player is what one player sounds like without the others.
type Player struct {
	Name  string
	Sound io.Reader // a WAV file with two channels of 32-bit floating point numbers
}

// Input is a piece and its sound.
type Input struct {
	Plan     *plan.Plan
	Players  []Player // together they are the whole piece
	Held     float64  // decibels that the loudest moment was turned down
	Loudness *float64 // in LUFS; nil for silence
	Loudest  timing.Flicks
	// Accepted reports whether the composer accepted a rule at a time.
	Accepted func(code string, at timing.Flicks) bool
}

// Report is what Musica heard.
type Report struct {
	Piece    string              `json:"piece"`
	Loudness *float64            `json:"loudness"` // in LUFS; null for silence
	Held     float64             `json:"held"`     // decibels
	Side     float64             `json:"side"`     // decibels that the right is louder than the left
	Low      float64             `json:"low"`      // share of the sound between 100 and 300 Hz
	Players  []Heard             `json:"players"`
	Findings []*analysis.Finding `json:"findings"`
	Limits   []string            `json:"limits,omitempty"`
}

// Heard is how well one player can be heard.
type Heard struct {
	Name  string  `json:"name"`
	Level float64 `json:"level"` // decibels, next to the loudest player
	Clear float64 `json:"clear"` // the share of the sound that the others do not cover, from 0 to 1
}

const (
	block     = 2048  // samples that are looked at together
	covering  = 10.0  // a sound is covered if it is this many decibels softer than the others in its band
	least     = 2.0   // seconds that something must last
	silence   = 1e-7  // -70 dB
	quiet     = -30.0 // LUFS
	loud      = -9.0
	turned    = 3.0  // decibels
	clearly   = 0.1  // share of a player that must be above the others
	muddy     = 0.75 // share of the sound between 100 and 300 Hz
	several   = 0.2  // share of that which a player needs to count
	uneven    = 3.0  // decibels between the sides in the whole piece
	unevenFor = 6.0  // decibels between the sides for some time
	opposite  = 0.25 // what is left on one loudspeaker: -6 dB
	bands     = 24
	most      = 2_000_000 // measures of all players together
)

// edges are the borders of the 24 bands of the ear in Hz (Zwicker, 1961).
var edges = [bands + 1]float64{0, 100, 200, 300, 400, 510, 630, 770, 920, 1080, 1270, 1480, 1720, 2000, 2320, 2700, 3150, 3700, 4400, 5300, 6400, 7700, 9500, 12000, 15500}

// spread is how much a sound in one band covers in another one (Schroeder, Atal and Hall, 1979),
// already with the distance that is needed to cover.
var spread = func() (out [bands][bands]float64) {
	for from := range bands {
		for to := range bands {
			d := float64(to-from) + 0.474
			out[from][to] = math.Pow(10, (15.81+7.5*d-17.5*math.Sqrt(1+d*d)-covering)/10)
		}
	}
	return out
}()

// sums are the numbers of one player in one measure.
type sums struct {
	seconds, covered      float64 // while the player has notes
	power, above          float64 // all sound, and what is not covered
	left, right, together float64
	low, all              float64   // between 100 and 300 Hz, and everything
	by                    []float64 // how much each other player covers
}

type checker struct {
	Input
	rate   int
	bars   int
	names  []string
	table  [][]sums // by measure and player
	starts map[int]map[string][]start
	report *Report
}

type start struct {
	at  timing.Flicks
	key int
}

// ErrSound is for a file that the engine cannot have written.
var ErrSound = errors.New("this sound cannot be read")

// ErrLarge is for more music than Musica can listen to at once.
var ErrLarge = errors.New("the piece is too long, or has too many players, for the sound check")

// Check listens to a piece.
func Check(ctx context.Context, in Input) (*Report, error) {
	c := &checker{Input: in, bars: len(in.Plan.Measures), report: &Report{Piece: in.Plan.Title, Loudness: in.Loudness, Held: tenth(in.Held), Players: []Heard{}, Findings: []*analysis.Finding{}}}
	c.level()
	if in.Loudness == nil || c.bars == 0 || len(in.Players) == 0 {
		return c.report, nil
	}
	if err := c.listen(ctx); err != nil {
		return nil, err
	}
	c.players()
	c.covered()
	c.mud()
	c.sides()
	c.phase()
	order := func(f *analysis.Finding) string { return f.Code + " " + f.Place.Player }
	slices.SortStableFunc(c.report.Findings, func(a, b *analysis.Finding) int { return cmp.Compare(order(a), order(b)) })
	return c.report, nil
}

// open reads the head of a file and gives its sound.
func open(r io.Reader) (*bufio.Reader, int, error) {
	in := bufio.NewReaderSize(r, 1<<16)
	var head [12]byte
	if _, err := io.ReadFull(in, head[:]); err != nil || string(head[:4]) != "RIFF" || string(head[8:]) != "WAVE" {
		return nil, 0, ErrSound
	}
	rate := 0
	for {
		var part [8]byte
		if _, err := io.ReadFull(in, part[:]); err != nil {
			return nil, 0, ErrSound
		}
		size := int64(binary.LittleEndian.Uint32(part[4:]))
		switch string(part[:4]) {
		case "fmt ":
			if size < 16 || size > 64 {
				return nil, 0, ErrSound
			}
			b := make([]byte, size+size%2)
			if _, err := io.ReadFull(in, b); err != nil {
				return nil, 0, ErrSound
			}
			if binary.LittleEndian.Uint16(b) != 3 || binary.LittleEndian.Uint16(b[2:]) != 2 || binary.LittleEndian.Uint16(b[14:]) != 32 {
				return nil, 0, ErrSound
			}
			rate = int(binary.LittleEndian.Uint32(b[4:]))
		case "data":
			if rate < 8000 || rate > 192000 {
				return nil, 0, ErrSound
			}
			return in, rate, nil
		default:
			if _, err := io.CopyN(io.Discard, in, size+size%2); err != nil {
				return nil, 0, ErrSound
			}
		}
	}
}

// listen reads all players side by side, one block after the other.
func (c *checker) listen(ctx context.Context) error {
	n := len(c.Players)
	if n*c.bars > most {
		return ErrLarge
	}
	files := make([]*bufio.Reader, n)
	place := map[string]int{}
	for i, p := range c.Players {
		f, rate, err := open(p.Sound)
		if err != nil {
			return fmt.Errorf("%s: %w", p.Name, err)
		}
		if i > 0 && rate != c.rate {
			return ErrSound
		}
		files[i], c.rate, place[p.Name] = f, rate, i
		c.names = append(c.names, p.Name)
	}
	c.table = make([][]sums, c.bars)
	for i := range c.table {
		c.table[i] = make([]sums, n)
	}
	playing := c.notes(place)

	f := newFourier(block)
	bandOf := make([]int, block/2) // -1 above what is heard
	low := make([]bool, block/2)
	for k := range bandOf {
		hz := float64(k) * float64(c.rate) / block
		bandOf[k] = slices.IndexFunc(edges[1:], func(e float64) bool { return hz < e })
		low[k] = hz >= 100 && hz < 300
	}
	raw := make([]byte, block*8)
	x := make([]complex128, block)
	energy, covers := make([][bands]float64, n), make([][bands]float64, n)
	mixed := make([]complex128, block)
	seconds := float64(block) / float64(c.rate)
	bar := 0
	for at := 0; ; at++ {
		if at%64 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		now := timing.Flicks((float64(at) + 0.5) * seconds * timing.PerSecond)
		for bar+1 < c.bars && c.Plan.Measures[bar+1].Start <= now {
			bar++
		}
		row := c.table[bar]
		clear(mixed)
		any := false
		var all [bands]float64
		for i, file := range files {
			got, err := io.ReadFull(file, raw)
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%s: %w", c.names[i], err)
			}
			any = any || got > 0
			clear(raw[got:])
			s := &row[i]
			for k := range x {
				l := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[8*k:])))
				r := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[8*k+4:])))
				if math.IsNaN(l+r) || math.IsInf(l+r, 0) {
					l, r = 0, 0
				}
				s.left += l * l / block
				s.right += r * r / block
				s.together += (l + r) * (l + r) / block
				x[k] = complex(l, r)
				mixed[k] += x[k]
				x[k] *= complex(f.window[k], 0)
			}
			f.run(x)
			energy[i], covers[i] = [bands]float64{}, [bands]float64{}
			for k := 1; k < block/2; k++ {
				// Left and right were read at once, as the two halves of a complex number.
				a, b := x[k], x[block-k]
				e := (real(a)*real(a) + imag(a)*imag(a) + real(b)*real(b) + imag(b)*imag(b)) / (block * block * 0.375)
				if band := bandOf[k]; band >= 0 {
					energy[i][band] += e
				}
				if low[k] {
					s.low += e
				}
				s.all += e
			}
			for from, e := range energy[i] {
				for to := range bands {
					covers[i][to] += e * spread[from][to]
				}
			}
			for b := range bands {
				all[b] += covers[i][b]
			}
		}
		if !any {
			break
		}
		c.heard(row, energy, covers, all, playing(now), seconds)
	}
	return nil
}

// heard compares each player who has a note with all the others.
func (c *checker) heard(row []sums, energy, covers [][bands]float64, all [bands]float64, playing []bool, seconds float64) {
	for i := range energy {
		if !playing[i] {
			continue
		}
		power, above := 0.0, 0.0
		for b, e := range energy[i] {
			power += e
			if e > all[b]-covers[i][b] {
				above += e
			}
		}
		if power < silence {
			continue
		}
		s := &row[i]
		s.seconds += seconds
		s.power += power
		s.above += above
		if above < clearly*power {
			s.covered += seconds
		}
		if s.by == nil {
			s.by = make([]float64, len(energy))
		}
		for k := range covers {
			if k != i {
				for b, e := range energy[i] {
					s.by[k] += min(1, covers[k][b]/max(e, 1e-12)) * e / power
				}
			}
		}
	}
}

// notes says who has a note at a time. The times must not go back.
func (c *checker) notes(place map[string]int) func(timing.Flicks) []bool {
	c.starts = map[int]map[string][]start{}
	until := make([]timing.Flicks, len(c.Players))
	out := make([]bool, len(c.Players))
	bar, next, clip := 0, 0, 0
	list := c.Plan.Notes
	for i := range list {
		n := &list[i]
		for bar+1 < c.bars && c.Plan.Measures[bar+1].Start <= n.Start {
			bar++
		}
		if c.starts[bar] == nil {
			c.starts[bar] = map[string][]start{}
		}
		name := c.Plan.Heard(c.Plan.Tracks[n.Track])
		c.starts[bar][name] = append(c.starts[bar][name], start{n.Start, n.Key})
	}
	clips := slices.Clone(c.Plan.Clips)
	slices.SortStableFunc(clips, func(a, b plan.Clip) int { return cmp.Compare(a.Start, b.Start) })
	add := func(track int, end timing.Flicks) {
		if i, ok := place[c.Plan.Heard(c.Plan.Tracks[track])]; ok {
			until[i] = max(until[i], end)
		}
	}
	return func(now timing.Flicks) []bool {
		for ; next < len(list) && list[next].Start <= now; next++ {
			add(list[next].Track, list[next].Start+list[next].Length)
		}
		for ; clip < len(clips) && clips[clip].Start <= now; clip++ {
			add(clips[clip].Track, clips[clip].Start+clips[clip].Length)
		}
		for i := range out {
			out[i] = now < until[i]
		}
		return out
	}
}

func decibels(x float64) float64 { return 10 * math.Log10(max(x, 1e-12)) }

func tenth(x float64) float64 { return math.Round(x*10) / 10 }

func hundredth(x float64) float64 { return math.Round(x*100) / 100 }

// ---- findings ----

func (c *checker) add(code string, from, to int, player, message string, evidence ...string) {
	if c.Accepted != nil && c.Accepted(code, c.Plan.Measures[from].Start) {
		return
	}
	f := &analysis.Finding{Code: code, Kind: analysis.Observation, Message: message, Evidence: evidence, Place: c.place(from, to, player)}
	f.Title = Rules[slices.IndexFunc(Rules, func(r lint.Rule) bool { return r.Code == code })].Title
	c.report.Findings = append(c.report.Findings, f)
}

// place is a place of whole measures. It points to the first note in them, of the player if
// there is one.
func (c *checker) place(from, to int, player string) analysis.Place {
	p := analysis.Place{Measure: c.Plan.Measures[from].Number, Player: player}
	if last := c.Plan.Measures[to-1].Number; last != p.Measure {
		p.To = last
	}
	start := c.Plan.Measures[from].Start
	for _, n := range c.Plan.Notes {
		if n.Start >= start && n.File != "" && (player == "" || c.Plan.Heard(c.Plan.Tracks[n.Track]) == player) {
			p.Origin = ir.Origin{File: n.File, Line: n.Line, Span: n.Span}
			break
		}
	}
	return p
}

// runs calls fn for measures in a row that are all of a kind, if they last long enough.
func (c *checker) runs(long float64, is func(bar int) bool, fn func(from, to int)) {
	for i := 0; i < c.bars; {
		k := i
		for k < c.bars && is(k) {
			k++
		}
		if k > i {
			end := c.Plan.Length
			if k < c.bars {
				end = c.Plan.Measures[k].Start
			}
			if (end - c.Plan.Measures[i].Start).Seconds() >= long {
				fn(i, k)
			}
		}
		i = max(k, i+1)
	}
}

func (c *checker) level() {
	if c.bars == 0 {
		return
	}
	at := 0
	for at+1 < c.bars && c.Plan.Measures[at+1].Start <= c.Loudest {
		at++
	}
	switch {
	case c.Held >= turned:
		c.add("S101", at, at+1, "", fmt.Sprintf("The loudest moments are turned down by %.0f dB, so that they are not distorted.", c.Held), fmt.Sprintf("the loudest 3 seconds begin in measure %d", c.Plan.Measures[at].Number))
	case c.Loudness == nil:
	case *c.Loudness > loud:
		c.add("S101", at, at+1, "", "The whole piece is very loud.", fmt.Sprintf("%.1f LUFS; streaming services play music at about -14", *c.Loudness))
	case *c.Loudness < quiet:
		c.add("S101", 0, c.bars, "", "The whole piece is very quiet.", fmt.Sprintf("%.1f LUFS; streaming services play music at about -14", *c.Loudness))
	}
}

func (c *checker) players() {
	loudest := 0.0
	power := make([]float64, len(c.names))
	free := make([]float64, len(c.names))
	for i := range c.names {
		seconds, all, above := 0.0, 0.0, 0.0
		for _, row := range c.table {
			seconds, all, above = seconds+row[i].seconds, all+row[i].power, above+row[i].above
		}
		power[i], free[i] = all/max(seconds, 1e-9), above/max(all, 1e-12)
		loudest = max(loudest, power[i])
	}
	for i, name := range c.names {
		c.report.Players = append(c.report.Players, Heard{name, tenth(decibels(power[i] / max(loudest, 1e-12))), hundredth(free[i])})
	}
}

// covered finds players that the others hide.
func (c *checker) covered() {
	for i, name := range c.names {
		c.runs(least, func(bar int) bool {
			s := &c.table[bar][i]
			return s.seconds >= 0.3 && s.covered >= 0.8*s.seconds && !c.doubles(bar, name)
		}, func(from, to int) {
			by := make([]float64, len(c.names))
			covered, seconds := 0.0, 0.0
			for _, row := range c.table[from:to] {
				covered, seconds = covered+row[i].covered, seconds+row[i].seconds
				for k, x := range row[i].by {
					by[k] += x
				}
			}
			top := 0
			for k := range by {
				if by[k] > by[top] {
					top = k
				}
			}
			c.add("S102", from, to, name, fmt.Sprintf("%s can hardly be heard. Most of all, %s covers it.", name, c.names[top]),
				fmt.Sprintf("covered for %.1f of %.1f seconds with notes", covered, seconds))
		})
	}
}

// doubles reports whether most notes of a player begin together with the same note of another one,
// in any octave.
func (c *checker) doubles(bar int, name string) bool {
	mine := c.starts[bar][name]
	others := map[start]bool{}
	for other, list := range c.starts[bar] {
		if other != name {
			for _, n := range list {
				others[start{n.at / (timing.PerSecond / 20), n.key % 12}] = true
			}
		}
	}
	same := 0
	for _, n := range mine {
		if others[start{n.at / (timing.PerSecond / 20), n.key % 12}] {
			same++
		}
	}
	return len(mine) > 0 && 2*same >= len(mine)
}

// mud finds much sound of several players between 100 and 300 Hz.
func (c *checker) mud() {
	low, all := 0.0, 0.0
	who := func(row []sums) (names []string, share float64) {
		low, all := 0.0, 0.0
		for i := range row {
			low, all = low+row[i].low, all+row[i].all
		}
		for i := range row {
			if row[i].low > several*low {
				names = append(names, c.names[i])
			}
		}
		return names, low / max(all, 1e-12)
	}
	for _, row := range c.table {
		for i := range row {
			low, all = low+row[i].low, all+row[i].all
		}
	}
	c.report.Low = hundredth(low / max(all, 1e-12))
	c.runs(least, func(bar int) bool {
		names, share := who(c.table[bar])
		return share >= muddy && len(names) >= 2
	}, func(from, to int) {
		together := make([]sums, len(c.names))
		for _, row := range c.table[from:to] {
			for i := range row {
				together[i].low += row[i].low
				together[i].all += row[i].all
			}
		}
		names, share := who(together)
		if len(names) > 1 {
			c.add("S103", from, to, "", fmt.Sprintf("%s have most of their sound in the same low range. That can sound muddy.", listed(names)),
				fmt.Sprintf("%.0f%% of the sound is between 100 and 300 Hz", 100*share))
		}
	})
}

func listed(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// sides compares left and right. One player alone may stand anywhere.
func (c *checker) sides() {
	if len(c.names) < 2 {
		return
	}
	side := func(from, to int) (louder float64, sounds bool) {
		l, r := 0.0, 0.0
		for _, row := range c.table[from:to] {
			for i := range row {
				l, r = l+row[i].left, r+row[i].right
			}
		}
		return decibels(r) - decibels(l), l+r > silence
	}
	word := func(d float64) string {
		if d > 0 {
			return "right"
		}
		return "left"
	}
	d, _ := side(0, c.bars)
	c.report.Side = tenth(d)
	if math.Abs(d) >= uneven {
		c.add("S104", 0, c.bars, "", fmt.Sprintf("The %s side is louder in the whole piece.", word(d)), fmt.Sprintf("%.1f dB louder", math.Abs(d)))
		return
	}
	for _, way := range []float64{-1, 1} {
		c.runs(8, func(bar int) bool {
			x, sounds := side(bar, bar+1)
			return sounds && way*x >= unevenFor
		}, func(from, to int) {
			x, _ := side(from, to)
			c.add("S104", from, to, "", fmt.Sprintf("The %s side is much louder here.", word(x)), fmt.Sprintf("%.1f dB louder", math.Abs(x)))
		})
	}
}

// phase finds players whose left and right take each other away.
func (c *checker) phase() {
	left := func(s *sums) float64 { return s.together / max(2*(s.left+s.right), 1e-12) }
	for i, name := range c.names {
		c.runs(least, func(bar int) bool {
			s := &c.table[bar][i]
			return s.left+s.right > silence*100 && left(s) < opposite
		}, func(from, to int) {
			var s sums
			for _, row := range c.table[from:to] {
				s.left, s.right, s.together = s.left+row[i].left, s.right+row[i].right, s.together+row[i].together
			}
			c.add("S105", from, to, name, fmt.Sprintf("%s gets much softer on one loudspeaker, because left and right take each other away.", name),
				fmt.Sprintf("%.0f dB softer", -decibels(left(&s))))
		})
	}
}
