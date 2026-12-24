// Package playability searches for a way that a person could play some music: which string and
// fret, or which hand. It knows only keys and seconds. The rules in package lint turn what it
// finds into messages.
//
// Every search is generous. It follows all the ways that remain possible, never one that it
// chose too early, and reports a problem only if none is left.
package playability
