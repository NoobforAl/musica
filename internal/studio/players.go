package studio

import (
	"fmt"
	"path/filepath"
	"strings"

	"musicalang/internal/engine"
	"musicalang/internal/plan"
)

// PlayerFile is the sound file of one player alone.
type PlayerFile struct{ Player, File string }

// PlayerFiles names a file for each player, beside the file with everyone: song.mp3 gets
// "song - Violin I.wav". They are WAV files, for other music programs.
func PlayerFiles(p *plan.Plan, target string) (out []PlayerFile) {
	base := strings.TrimSuffix(target, filepath.Ext(target))
	seen, used := map[string]bool{}, map[string]bool{strings.ToLower(target): true}
	for _, t := range p.Tracks {
		player := p.Heard(t)
		if seen[player] {
			continue // a player may have several tracks
		}
		seen[player] = true
		name := fmt.Sprintf("%s - %s.wav", base, fileName(player))
		for n := 2; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s - %s %d.wav", base, fileName(player), n)
		}
		used[strings.ToLower(name)] = true
		out = append(out, PlayerFile{player, name})
	}
	return out
}

// fileName leaves out what a file name cannot hold on every system.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	if name = strings.Trim(name, " ."); name == "" {
		return "player"
	}
	return name
}

// Render writes a piece to a sound file, and each player to a file of their own if there are
// any. Every file is written whole or not at all. After an error it calls stop, because the
// engine must be gone before its unfinished files can be removed.
func Render(e *engine.Engine, w engine.Wish, target string, players []PlayerFile, stop func()) (said engine.Message, err error) {
	w.Players = map[string]string{}
	var next func(i int) error
	next = func(i int) error {
		if i == len(players) {
			if said, err = e.Render(w); err != nil {
				stop()
			}
			return err
		}
		return Replace(players[i].File, func(part string) error {
			w.Players[players[i].Player] = part
			return next(i + 1)
		})
	}
	err = Replace(target, func(part string) error {
		w.File = part
		return next(0)
	})
	return said, err
}
