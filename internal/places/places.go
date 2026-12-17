// Package places resolves place names of events to coordinates with the gazetteer of kinfile.yaml.
package places

import (
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/config"
	"github.com/Ollornog/kinfile/internal/slug"
)

// Coord is a position in decimal degrees.
type Coord struct{ Lat, Lon float64 }

// Gazetteer looks up place names. Names are compared without case, accents and punctuation, so
// "Köln", "koeln" and "Koeln" are the same place; aliases count like the main name.
type Gazetteer struct {
	byKey map[string]entry
}

type entry struct {
	name  string
	coord Coord
}

// New builds the gazetteer from the configuration.
func New(c config.Config) *Gazetteer {
	g := &Gazetteer{byKey: map[string]entry{}}
	names := make([]string, 0, len(c.Places))
	for n := range c.Places {
		names = append(names, n)
	}
	sort.Strings(names) // deterministic when two entries claim the same spelling
	for _, n := range names {
		pl := c.Places[n]
		if pl.Lat == nil || pl.Lon == nil {
			continue
		}
		e := entry{name: n, coord: Coord{*pl.Lat, *pl.Lon}}
		for _, spelling := range append([]string{n}, pl.Aliases...) {
			if k := slug.Text(spelling); k != "" {
				if _, taken := g.byKey[k]; !taken {
					g.byKey[k] = e
				}
			}
		}
	}
	return g
}

// Lookup returns the gazetteer name (the key in kinfile.yaml) and the position of a place as written in an
// event. ok is false for an empty or unknown place.
func (g *Gazetteer) Lookup(place string) (name string, c Coord, ok bool) {
	e, ok := g.byKey[slug.Text(strings.TrimSpace(place))]
	return e.name, e.coord, ok
}
