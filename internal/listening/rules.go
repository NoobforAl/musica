// Package listening checks the finished sound of a piece: how loud it is, whether every player
// can be heard, and whether it fits left and right. It hears the players apart, as the engine
// wrote them.
package listening

import (
	"slices"

	"musicalang/internal/lint"
)

// Rules are all findings about the sound.
var Rules = []lint.Rule{
	{Code: "S101", Title: "The piece is very loud, or very quiet",
		About:   "Either Musica had to turn the loudest moments down by 3 dB or more, which people can hear, or the whole piece is so quiet that listeners will turn it up.",
		Example: "eight brass players who all play fff"},
	{Code: "S102", Title: "One player can hardly be heard",
		About:   "The others are so loud in the same range of tones that they cover this player. Musica compares them in 24 bands, as the ear does, and only while the player has notes. A player who doubles the notes of another is not mentioned.",
		Example: "a flute with low notes behind three trumpets"},
	{Code: "S103", Title: "Much sound of several players is between 100 and 300 Hz",
		About:   "Low notes of several players close together sound muddy: the ear cannot tell them apart. It can help to move one of them higher, to make it softer, or to give it less bass.",
		Example: "a cello, a bass guitar and the left hand of the piano, all between C2 and C3"},
	{Code: "S104", Title: "One side is much louder",
		About:   "With headphones, music that is louder on one side for long becomes tiring. A player on the other side, or a smaller pan, makes it even.",
		Example: "all loud players with pan left"},
	{Code: "S105", Title: "Sound disappears on one loudspeaker",
		About:   "Left and right move against each other. On a phone or a radio with one loudspeaker they take each other away. Effects such as chorus, and some recordings, do this.",
		Example: "a sound file whose left side is the right side upside down"},
}

// Known reports whether there is a finding with this code.
func Known(code string) bool {
	return slices.ContainsFunc(Rules, func(r lint.Rule) bool { return r.Code == code })
}
