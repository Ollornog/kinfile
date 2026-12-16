package model

import "testing"

func TestNamesFiledUnderBirthSurname(t *testing.T) {
	cases := []struct {
		name               Name
		display, sort, wed string
	}{
		{Name{Given: "Gertrud", Surname: "Brömmel", BirthSurname: "Zinnober"}, "Gertrud Zinnober", "Zinnober, Gertrud", "Brömmel"},
		{Name{Given: "Heinrich", Surname: "Brömmel"}, "Heinrich Brömmel", "Brömmel, Heinrich", ""},
		{Name{Given: "Ida", Surname: "Kern", BirthSurname: "Kern"}, "Ida Kern", "Kern, Ida", ""},
		{Name{Given: "Lena", BirthSurname: "Ostwald"}, "Lena Ostwald", "Ostwald, Lena", ""},
		{Name{Surname: "Brömmel"}, "Brömmel", "Brömmel", ""},
	}
	for _, c := range cases {
		p := &Person{ID: "P0001", Name: c.name}
		if got := p.DisplayName(); got != c.display {
			t.Errorf("DisplayName(%+v) = %q, want %q", c.name, got, c.display)
		}
		if got := p.SortName(); got != c.sort {
			t.Errorf("SortName(%+v) = %q, want %q", c.name, got, c.sort)
		}
		if got := p.MarriedName(); got != c.wed {
			t.Errorf("MarriedName(%+v) = %q, want %q", c.name, got, c.wed)
		}
	}
	if got := (&Person{ID: "P0002"}).DisplayName(); got != "P0002" {
		t.Errorf("a person without a name shows the ID, got %q", got)
	}
}
