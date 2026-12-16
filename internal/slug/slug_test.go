package slug

import (
	"testing"

	"github.com/Ollornog/kinfile/internal/model"
)

func TestText(t *testing.T) {
	tests := map[string]string{
		"Johann Joseph":                       "johann-joseph",
		"Brömmel":                             "broemmel",
		"Größe Übel Ärger":                    "groesse-uebel-aerger",
		"Straße":                              "strasse",
		"van Dijk":                            "van-dijk",
		"  Klaus--Dieter  ":                   "klaus-dieter",
		"Heiratseintrag Talheim Nr. 512/1884": "heiratseintrag-talheim-nr-512-1884",
		"José Núñez":                          "jose-nunez",
		"Brömmel":                            "broemmel", // decomposed umlaut
		"Łódź":                                "lodz",
		"":                                    "",
		"!!!":                                 "",
	}
	for in, want := range tests {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPerson(t *testing.T) {
	ev := func(typ, date string) model.Event { return model.Event{Type: typ, Date: date} }
	tests := []struct {
		name string
		p    model.Person
		want string
	}{
		{"deceased", model.Person{Name: model.Name{Given: "Friedrich August", Surname: "Brömmel"}, Living: "false",
			Events: []model.Event{ev("birth", "1893-01-01"), ev("death", "1965-03-26")}}, "broemmel-friedrich-august_1893-1965"},
		{"birth name", model.Person{Name: model.Name{Given: "Auguste", Surname: "Brömmel", BirthSurname: "Quastenberg"},
			Living: "false", Events: []model.Event{ev("birth", "1885")}}, "quastenberg-auguste_1885-x"},
		{"living", model.Person{Name: model.Name{Given: "Jasper", Surname: "Brömmel"}, Living: "true",
			Events: []model.Event{ev("birth", "1968-02-29")}}, "broemmel-jasper_1968-"},
		{"unknown living", model.Person{Name: model.Name{Given: "Anna"}, Events: []model.Event{ev("birth", "1918~")}}, "anna_1918-"},
		{"no data", model.Person{Living: "false"}, "x_x-x"},
		{"preferred birth wins", model.Person{Name: model.Name{Given: "H", Surname: "B"}, Living: "false",
			Events: []model.Event{ev("birth", "1907"), {Type: "birth", Date: "1906", Preferred: true}, ev("death", "1975")}}, "b-h_1906-1975"},
	}
	for _, tt := range tests {
		if got := Person(&tt.p); got != tt.want {
			t.Errorf("%s: Person = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestFamilyAndSource(t *testing.T) {
	a := &model.Archive{People: []*model.Person{
		{ID: "P0001", Name: model.Name{Surname: "Brömmel"}},
		{ID: "P0002", Name: model.Name{Surname: "Brömmel", BirthSurname: "Quastenberg"}},
	}}
	a.Index()
	if got := Family(&model.Family{Partners: []string{"P0001", "P0002"}}, a); got != "broemmel-quastenberg" {
		t.Errorf("Family = %q", got)
	}
	if got := Family(&model.Family{Partners: []string{"P0001"}}, a); got != "broemmel-x" {
		t.Errorf("Family one partner = %q", got)
	}
	s := &model.Source{Title: "Heiratseintrag Talheim Nr. 512/1884 (Brömmel und Zinnober)", Date: "1884-06-24"}
	if got := Source(s, "Q0101_1884_heiratseintrag-talheim-512"); got != "1884_heiratseintrag-talheim-512" {
		t.Errorf("Source keeps short title: %q", got)
	}
	if got := Source(s, "Q0101_1883_heiratseintrag-talheim-512"); got != "1884_heiratseintrag-talheim-512" {
		t.Errorf("Source fixes year: %q", got)
	}
	if got := Source(s, "Q0101_new"); got != "1884_heiratseintrag-talheim-nr-512-1884" {
		t.Errorf("Source from title: %q", got)
	}
	// The folder that `kinfile new source` creates carries a placeholder, not a short title.
	if got := Source(s, "Q0101_x_new"); got != "1884_heiratseintrag-talheim-nr-512-1884" {
		t.Errorf("Source(new folder) = %q", got)
	}
	if got := Source(&model.Source{Title: "Foto"}, "Q0001_x_foto"); got != "x_foto" {
		t.Errorf("Source without date: %q", got)
	}
}

func TestSourceYear(t *testing.T) {
	for date, want := range map[string]string{
		"1884-06-24": "1884_heirat", "1914..1932": "1914_heirat", "1940/1941": "1940_heirat",
		"..1945": "x_heirat", "1945..": "x_heirat", "": "x_heirat",
	} {
		if got := Source(&model.Source{Title: "Heirat", Date: date}, "Q0001_x_heirat"); got != want {
			t.Errorf("Source(date %q) = %q, want %q", date, got, want)
		}
	}
}
