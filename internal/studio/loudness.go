package studio

import "fmt"

const (
	// Streaming is how loud Spotify, YouTube and others play music, in LUFS.
	Streaming = -14.0
	// Held is from how many decibels on people should know that loud moments were turned down.
	Held = 3.0
)

// Units writes a loudness for people.
func Units(loudness *float64) string {
	if loudness == nil {
		return "silent"
	}
	return fmt.Sprintf("%.1f LUFS", *loudness)
}
