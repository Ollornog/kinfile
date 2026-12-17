package config

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, yml string) (Config, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(dir)
}

func TestPlacesGazetteer(t *testing.T) {
	c, err := load(t, "places:\n  Köln: {lat: 50.94, lon: 6.96, aliases: [Cöln]}\n")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Places["Köln"]
	if p.Lat == nil || *p.Lat != 50.94 || *p.Lon != 6.96 || len(p.Aliases) != 1 {
		t.Errorf("place not read: %+v", p)
	}
}

func TestPlacesRejectBadCoordinates(t *testing.T) {
	for name, yml := range map[string]string{
		"no lon":        "places:\n  A: {lat: 1}\n",
		"no lat":        "places:\n  A: {lon: 1}\n",
		"lat too big":   "places:\n  A: {lat: 91, lon: 1}\n",
		"lon too small": "places:\n  A: {lat: 1, lon: -181}\n",
		"empty entry":   "places:\n  A:\n",
	} {
		if _, err := load(t, yml); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// 0/0 is a valid position and must not count as missing.
	if _, err := load(t, "places:\n  Null Island: {lat: 0, lon: 0}\n"); err != nil {
		t.Errorf("lat 0 lon 0 rejected: %v", err)
	}
}
