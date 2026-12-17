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
	// Ord sorts events of one person chronologically (day precision); 0 for undated events.
	Ord int `json:"o,omitempty"`
	// People are the visible persons the event belongs to: the person, or both partners of a family event.
	// Only persons that can have a path (see wayPeople) are listed.
	People []string `json:"p,omitempty"`
}

// mapPerson is an entry of the person selection for the paths.
type mapPerson struct {
	ID   string `json:"id"`
	Name string `json:"n"`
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
	People  []mapPerson       `json:"people"`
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
	names := map[string]string{}
	add := func(url string, events []model.Event, who string, ids []string) {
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
			ev := mapEvent{Kind: mapKind(e.Type), Year: d.Year(), Label: label, Who: who, URL: url, People: ids}
			if ev.Year > 0 {
				ev.Ord = d.SortKey()
			}
			mp.Events = append(mp.Events, ev)
		}
	}
	for _, p := range s.a.People {
		if p.Redacted == "" {
			names[p.ID] = p.DisplayName()
			add(p.ID+".html", p.Events, p.DisplayName(), []string{p.ID})
		}
	}
	for _, f := range s.a.Families {
		// A family event counts for both partners; a hidden partner is not a person of this edition.
		var ids []string
		for _, id := range f.Partners {
			if p := s.a.Person(id); p != nil && p.Redacted == "" {
				ids = append(ids, id)
			}
		}
		add(f.ID+".html", f.Events, s.familyName(f), ids)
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
	d.People = []mapPerson{}
	listed := map[string]bool{}
	for _, id := range wayPeople(d.Places) {
		listed[id] = true
		d.People = append(d.People, mapPerson{ID: id, Name: names[id]})
	}
	sort.SliceStable(d.People, func(i, j int) bool { return d.People[i].Name < d.People[j].Name })
	for _, mp := range d.Places {
		for i := range mp.Events {
			var keep []string
			for _, id := range mp.Events[i].People {
				if listed[id] {
					keep = append(keep, id)
				}
			}
			mp.Events[i].People = keep
		}
	}
	for _, k := range mapKinds {
		d.Kinds = append(d.Kinds, mapKindText{ID: k, Text: s.t("ui.mapkind." + k)})
	}
	for _, k := range []string{"ui.mapmissing", "ui.mapnone", "ui.mapempty", "ui.mapevents", "ui.mapundated",
		"ui.zoomin", "ui.zoomout", "ui.mapfit", "ui.mapall", "ui.mapoutside", "ui.mapfilters", "ui.close",
		"ui.mapplay", "ui.mappause", "ui.mapway", "ui.mapwayof", "ui.mapwaytitle", "ui.mapnoperson", "ui.mapyear",
		"ui.maphint", "ui.mapchip", "ui.mapchipall", "ui.mapchipreset"} {
		d.Text[strings.TrimPrefix(k, "ui.")] = s.t(k)
	}
	return s.render("map.html", "map", pageData{Title: s.t("nav.map"), Nav: "map", Data: d, Full: true})
}

// wayPeople returns the IDs of the persons who can have a path: at least two dated events at two different
// places. Events carry the persons they belong to, so a family event counts for both partners.
func wayPeople(places []*mapPlace) []string {
	seen := map[string]map[string]bool{}
	for _, mp := range places {
		for _, e := range mp.Events {
			if e.Year <= 0 {
				continue
			}
			for _, id := range e.People {
				if seen[id] == nil {
					seen[id] = map[string]bool{}
				}
				seen[id][mp.Name] = true
			}
		}
	}
	var out []string
	for id, at := range seen {
		if len(at) >= 2 {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
