package html

import (
	"strings"
	"testing"

	"github.com/Ollornog/kinfile/internal/model"
)

func TestWayPeople(t *testing.T) {
	places := []*mapPlace{
		{Name: "A", Events: []mapEvent{
			{Year: 1900, People: []string{"P1", "P2"}},
			{Year: 0, People: []string{"P3"}}, // undated: no part of a path
			{Year: 1910, People: []string{"P4"}},
		}},
		{Name: "B", Events: []mapEvent{
			{Year: 1920, People: []string{"P1"}},
			{Year: 1921, People: []string{"P3"}},
			{Year: 1922, People: []string{"P4"}},
		}},
		{Name: "C", Events: []mapEvent{{Year: 1930, People: []string{"P4"}}}},
	}
	got := strings.Join(wayPeople(places), ",")
	// P1: A and B; P2: only A; P3: one dated place; P4: three places.
	if got != "P1,P4" {
		t.Errorf("wayPeople = %q, want P1,P4", got)
	}
}

// Every event type with a place is a station of the map and lands in a filter group, so none is lost.
func TestEveryEventTypeHasAMapKind(t *testing.T) {
	valid := map[string]bool{}
	for _, k := range mapKinds {
		valid[k] = true
	}
	for _, list := range [][]string{model.PersonEventTypes, model.FamilyEventTypes} {
		for _, typ := range list {
			if !valid[mapKind(typ)] {
				t.Errorf("event type %q has no map kind (%q)", typ, mapKind(typ))
			}
		}
	}
	for typ, want := range map[string]string{"baptism": "birth", "burial": "death", "emigration": "residence",
		"immigration": "residence", "occupation": "other", "military": "other", "education": "other", "religion": "other"} {
		if got := mapKind(typ); got != want {
			t.Errorf("mapKind(%q) = %q, want %q", typ, got, want)
		}
	}
}
