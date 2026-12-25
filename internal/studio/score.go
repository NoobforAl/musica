package studio

import (
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/project"
)

// Score chooses a piece for sheet music, with the credits of the project.
func Score(music *ir.Music, set *project.Project, name string, only []string) (*ir.Piece, error) {
	p, err := choose(music, name)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, x := range p.Players {
		all = append(all, x.ID)
	}
	for _, n := range only {
		if !slices.Contains(all, n) {
			return nil, fmt.Errorf("there is no player called %s. This piece has: %s", n, strings.Join(all, ", "))
		}
	}
	has := func(role string) bool {
		return slices.ContainsFunc(p.Credits, func(c ir.Credit) bool { return c.Role == role })
	}
	composer, license := has("composer"), has("license")
	q := *p
	q.Credits = slices.Clone(p.Credits)
	if set != nil && len(set.Project.Authors) > 0 && !composer {
		q.Credits = append(q.Credits, ir.Credit{Role: "composer", Text: strings.Join(set.Project.Authors, ", ")})
	}
	if set != nil && set.Project.License != "" && !license {
		q.Credits = append(q.Credits, ir.Credit{Role: "license", Text: set.Project.License})
	}
	return &q, nil
}
