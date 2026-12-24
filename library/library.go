// Package library holds the instruments and ensembles that come with Muse. They are written
// in Muse, in the same way as anybody's own instruments.
package library

import "embed"

// Files are the library's .muse files.
//
//go:embed */*.muse
var Files embed.FS
