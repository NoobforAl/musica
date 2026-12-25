// Package analysis judges how a finished piece is built: its harmony, melody, rhythm, structure,
// tension, and how well its parts belong together. It reads the piece and never changes it. The
// same piece always gives the same result.
//
// Everything is calculated by the rules and formulas in docs/deep-check.md. Positions are exact
// fractions; decimal numbers appear only in weights and measurements.
package analysis
