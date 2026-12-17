package places

import (
	"testing"

	"github.com/Ollornog/kinfile/internal/config"
)

func f(v float64) *float64 { return &v }

func gaz() *Gazetteer {
	return New(config.Config{Places: map[string]config.Place{
		"Köln":    {Lat: f(50.94), Lon: f(6.96), Aliases: []string{"Cöln", "Colonia"}},
		"Hamburg": {Lat: f(53.55), Lon: f(9.99)},
		"Broken":  {Lat: f(1)}, // no lon: ignored
	}})
}

func TestLookup(t *testing.T) {
	g := gaz()
	for _, in := range []string{"Köln", "koeln", " KÖLN ", "Cöln", "Colonia", "coeln"} {
		name, c, ok := g.Lookup(in)
		if !ok || name != "Köln" || c.Lat != 50.94 || c.Lon != 6.96 {
			t.Errorf("Lookup(%q) = %q %v %v", in, name, c, ok)
		}
	}
	for _, in := range []string{"", "  ", "Bonn", "Broken", "Köln am Rhein"} {
		if _, _, ok := g.Lookup(in); ok {
			t.Errorf("Lookup(%q) found a place", in)
		}
	}
}

func TestAliasNeverStealsMainName(t *testing.T) {
	g := New(config.Config{Places: map[string]config.Place{
		"Alpha": {Lat: f(1), Lon: f(1), Aliases: []string{"Beta"}},
		"Beta":  {Lat: f(2), Lon: f(2)},
	}})
	// Both claim "Beta"; the choice must be the same on every run (names are processed sorted).
	for i := 0; i < 20; i++ {
		if name, _, _ := g.Lookup("Beta"); name != "Alpha" {
			t.Fatalf("run %d: Beta resolved to %q", i, name)
		}
	}
}
