package html

import (
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/places"
)

// mapKinds are the groups of event types the map page filters by, in display order.
var mapKinds = []string{"birth", "marriage", "death", "residence", "other"}

// mapKind groups an event type for the map.
func mapKind(t string) string {
	switch t {
	case "birth", "baptism":
		return "birth"
	case "engagement", "marriage", "separation", "divorce":
		return "marriage"
	case "death", "burial":
		return "death"
	case "residence", "emigration", "immigration":
		return "residence"
	}
	return "other"
}

type mapEvent struct {
	Kind  string `json:"k"`
	Year  int    `json:"y,omitempty"`
	Label string `json:"l"`
	Who   string `json:"w"`
	URL   string `json:"u"`
}

type mapPlace struct {
	Name   string     `json:"n"`
	Lat    float64    `json:"lat"`
	Lon    float64    `json:"lon"`
	Events []mapEvent `json:"e"`
}

type mapKindText struct {
	ID   string `json:"id"`
	Text string `json:"t"`
}

type mapData struct {
	Places  []*mapPlace       `json:"places"`
	Missing int               `json:"missing"`
	Kinds   []mapKindText     `json:"kinds"`
	Text    map[string]string `json:"text"`
}

// mapPage renders map.html. It reads only the archive of this edition, so in the public edition the events
// of hidden persons are not there to begin with.
func (s *site) mapPage() error {
	gaz := places.New(s.a.Config)
	byName := map[string]*mapPlace{}
	missing := map[string]bool{}
	add := func(url string, events []model.Event, who string) {
		for _, e := range events {
			place := strings.TrimSpace(e.Place)
			if place == "" {
				continue
			}
			key, c, ok := gaz.Lookup(place)
			if !ok {
				missing[place] = true
				continue
			}
			mp := byName[key]
			if mp == nil {
				mp = &mapPlace{Name: key, Lat: c.Lat, Lon: c.Lon}
				byName[key] = mp
			}
			d := e.ParsedDate()
			label := s.evLabel(e)
			if date := d.Format(s.lang); date != "" {
				label += " " + date
			}
			mp.Events = append(mp.Events, mapEvent{Kind: mapKind(e.Type), Year: d.Year(), Label: label, Who: who, URL: url})
		}
	}
	for _, p := range s.a.People {
		if p.Redacted == "" {
			add(p.ID+".html", p.Events, p.DisplayName())
		}
	}
	for _, f := range s.a.Families {
		add(f.ID+".html", f.Events, s.familyName(f))
	}
	d := mapData{Missing: len(missing), Text: map[string]string{}}
	for _, mp := range byName {
		sort.SliceStable(mp.Events, func(i, j int) bool {
			a, b := mp.Events[i], mp.Events[j]
			if a.Year != b.Year {
				return a.Year < b.Year
			}
			return a.Who < b.Who
		})
		d.Places = append(d.Places, mp)
	}
	sort.Slice(d.Places, func(i, j int) bool { return d.Places[i].Name < d.Places[j].Name })
	for _, k := range mapKinds {
		d.Kinds = append(d.Kinds, mapKindText{ID: k, Text: s.t("ui.mapkind." + k)})
	}
	for _, k := range []string{"ui.mapmissing", "ui.mapnone", "ui.mapempty", "ui.mapevents", "ui.mapundated",
		"ui.zoomin", "ui.zoomout", "ui.mapfit", "ui.mapall", "ui.mapoutside", "ui.mapfilters", "ui.close"} {
		d.Text[strings.TrimPrefix(k, "ui.")] = s.t(k)
	}
	return s.render("map.html", "map", pageData{Title: s.t("nav.map"), Nav: "map", Data: d, Full: true})
}
