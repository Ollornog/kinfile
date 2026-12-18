// Package redact produces the public copy of an archive. Everything the public output (HTML,
// embedded JSON, GEDCOM, copied files) contains is derived from this copy only, so a rule
// enforced here holds for every output format.
//
// Rules:
//   - persons with living != false or private: true become placeholders (ID and parent links only);
//   - private events, families and sources are dropped;
//   - sources with rights.share: false are dropped together with their files;
//   - <!-- private --> … <!-- /private --> blocks are removed from all texts;
//   - research pages and pages with private: true are dropped;
//   - families are kept only if at least one partner is not a placeholder; their events are dropped
//     unless all partners are visible (the text stays, without private blocks); the partner sets of withheld
//     families are remembered, so they do not come back as implicit couples derived from parent links;
//   - photo sources that show a placeholder person lose their files;
//   - plain-text mentions of a placeholder person's full name are replaced as a safety net, and so
//     are single first names, call names and one-word aliases unless a visible person has the same
//     name (those are reported by Ambiguous and kinfile check);
//   - exact days of a placeholder person's events are blanked in free text.
package redact

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/dates"
	"github.com/Ollornog/kinfile/internal/model"
)

// Placeholder reasons.
const (
	ReasonLiving  = "living"
	ReasonPrivate = "private"
)

var privateBlock = regexp.MustCompile(`(?s)<!--\s*private\s*-->.*?<!--\s*/private\s*-->`)
var privateOpen = regexp.MustCompile(`(?s)<!--\s*private\s*-->.*$`)

// StripPrivate removes private blocks. An unclosed block removes everything to the end of the text.
func StripPrivate(s string) string {
	s = privateBlock.ReplaceAllString(s, "")
	return privateOpen.ReplaceAllString(s, "")
}

// Hidden returns the placeholder reason for a person, or "" if the person may be shown.
func Hidden(p *model.Person) string {
	switch {
	case p.Private:
		return ReasonPrivate
	case !p.IsDeceased():
		return ReasonLiving
	}
	return ""
}

// Public returns a redacted deep copy of the archive.
func Public(a *model.Archive) *model.Archive {
	out := &model.Archive{Root: a.Root, Config: a.Config, Public: true,
		WithheldSources: map[string]bool{}, WithheldFamilies: map[string]bool{}, WithheldCouples: map[string]bool{}}

	hidden := map[string]string{}
	for _, p := range a.People {
		if r := Hidden(p); r != "" {
			hidden[p.ID] = r
		}
	}
	// Sources first: their availability decides how citations are rendered.
	keptSource := map[string]bool{}
	for _, s := range a.Sources {
		if s.Private || !s.Rights.Shareable() {
			out.WithheldSources[s.ID] = true
			continue
		}
		keptSource[s.ID] = true
	}
	nameScrub := nameScrubber(a, hidden)
	ix := newFirstNameIndex(a, hidden)
	refScrub := refScrubber(a, hidden)
	firstScrub := ix.scrubber()
	dateScrub := dateScrubber(a, hidden)
	// scrub returns the text filters for one record; names is the record's names map.
	scrub := func(names map[string]string) (func(string) string, func(string) string) {
		mapScrub := mapScrubber(names, hidden)
		first := firstScrub(names)
		n := func(s string) string { return dateScrub(first(mapScrub(refScrub(nameScrub(s))))) }
		return n, func(s string) string { return n(StripPrivate(s)) }
	}

	for _, p := range a.People {
		if r, ok := hidden[p.ID]; ok {
			out.People = append(out.People, &model.Person{ID: p.ID, Living: p.Living,
				Parents: parents(p.Parents, nil), Redacted: r})
			continue
		}
		_, text := scrub(p.Names)
		q := *p
		q.Name.Aka = append([]string(nil), p.Name.Aka...)
		q.Parents = parents(p.Parents, text)
		q.Events = events(p.Events, text)
		q.Body = text(p.Body)
		q.Photos = append([]string(nil), p.Photos...)
		q.Path, q.Dir = "", ""
		out.People = append(out.People, &q)
	}
	for _, f := range a.Families {
		visible := 0
		for _, id := range f.Partners {
			if _, h := hidden[id]; !h {
				visible++
			}
		}
		if f.Private || visible == 0 {
			out.WithheldFamilies[f.ID] = true
			out.WithheldCouples[model.CoupleKey(f.Partners)] = true
			continue
		}
		_, text := scrub(f.Names)
		g := *f
		g.Partners = append([]string(nil), f.Partners...)
		// Dates of a couple with a living or private partner are personal data of that partner.
		if visible == len(f.Partners) {
			g.Events = events(f.Events, text)
		} else {
			g.Events = nil
		}
		g.Body = text(f.Body)
		g.Path = ""
		out.Families = append(out.Families, &g)
	}
	for _, s := range a.Sources {
		if !keptSource[s.ID] {
			continue
		}
		names, text := scrub(s.Names)
		t := *s
		t.URLs = append([]string(nil), s.URLs...)
		t.People = append([]string(nil), s.People...)
		t.Body = text(s.Body)
		t.Citation = names(s.Citation)
		t.Title = names(s.Title)
		t.Author = names(s.Author)
		t.Repository = names(s.Repository)
		t.CallNumber = names(s.CallNumber)
		t.Rights.Note = names(s.Rights.Note)
		t.Originals = append([]string(nil), s.Originals...)
		t.Derived = append([]string(nil), s.Derived...)
		if s.Kind == "photo" {
			for _, id := range s.People {
				if _, h := hidden[id]; h {
					t.Originals, t.Derived = nil, nil
					break
				}
			}
		}
		t.Path, t.Dir = "", ""
		out.Sources = append(out.Sources, &t)
	}
	for _, pg := range a.Pages {
		if pg.Section == "research" || pg.Private {
			continue
		}
		names, text := scrub(pg.Names)
		q := *pg
		q.Body = text(pg.Body)
		q.Title = names(pg.Title)
		out.Pages = append(out.Pages, &q)
	}
	if rp := out.Config.RootPerson; rp != "" {
		if _, h := hidden[rp]; h {
			out.Config.RootPerson = ""
		}
	}
	out.Index()
	return out
}

// parents copies parent links. With text nil (hidden person) only ID and type are kept, otherwise the
// note goes through the same scrubbing as event notes.
func parents(in []model.ParentRef, text func(string) string) []model.ParentRef {
	out := make([]model.ParentRef, 0, len(in))
	for _, pr := range in {
		if text == nil {
			out = append(out, model.ParentRef{ID: pr.ID, Type: pr.Type})
			continue
		}
		pr.Sources = append([]string(nil), pr.Sources...)
		pr.Note = text(pr.Note)
		out = append(out, pr)
	}
	return out
}

func events(in []model.Event, text func(string) string) []model.Event {
	var out []model.Event
	for _, e := range in {
		if e.Private {
			continue
		}
		e.Sources = append([]string(nil), e.Sources...)
		e.Note = text(e.Note)
		e.Value = text(e.Value)
		e.Place = text(e.Place)
		out = append(out, e)
	}
	return out
}

// nameScrubber returns a function that replaces the full names of hidden persons in free text.
// Only multi-word names are used, so shared surnames of visible relatives stay intact.
func nameScrubber(a *model.Archive, hidden map[string]string) func(string) string {
	type pair struct{ name, repl string }
	var pairs []pair
	for _, p := range a.People {
		if _, ok := hidden[p.ID]; !ok {
			continue
		}
		repl := "[" + p.ID + "]"
		surnames := uniq([]string{p.Name.Surname, p.Name.BirthSurname})
		firsts := uniq(append([]string{p.Name.Given, p.Name.Call}, strings.Fields(p.Name.Given)...))
		for _, s := range surnames {
			for _, g := range firsts {
				pairs = append(pairs, pair{g + " " + s, repl}, pair{s + ", " + g, repl})
			}
		}
		for _, aka := range p.Name.Aka {
			if strings.Contains(strings.TrimSpace(aka), " ") {
				pairs = append(pairs, pair{strings.TrimSpace(aka), repl})
			}
		}
	}
	// Longest names first so "Anna Maria Muster" wins over "Anna Muster".
	sort.SliceStable(pairs, func(i, j int) bool { return len(pairs[i].name) > len(pairs[j].name) })
	var res []*regexp.Regexp
	var repls []string
	for _, p := range pairs {
		// Unicode-aware word boundaries (\b in Go is ASCII only).
		res = append(res, regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])`+regexp.QuoteMeta(p.name)+`($|[^\p{L}\p{N}])`))
		repls = append(repls, "${1}"+p.repl+"${2}")
	}
	return func(s string) string {
		for i, re := range res {
			s = re.ReplaceAllString(s, repls[i])
		}
		return s
	}
}

// DateMark replaces an exact date of a hidden person in public free text.
const DateMark = Mark

// dateScrubber returns a function that blanks the exact days of hidden persons' events
// (written as 1940-07-11 or 11.07.1940) in free text, for example a birthday mentioned in the
// story of a visible parent. Years and months alone are kept: they identify nobody.
func dateScrubber(a *model.Archive, hidden map[string]string) func(string) string {
	var forms []string
	for _, p := range a.People {
		if _, ok := hidden[p.ID]; !ok {
			continue
		}
		for _, e := range p.Events {
			d, err := dates.Parse(e.Date)
			if err != nil {
				continue
			}
			for _, pt := range []dates.Point{d.A, d.B} {
				if pt.D == 0 {
					continue
				}
				forms = append(forms, fmt.Sprintf("%04d-%02d-%02d", pt.Y, pt.M, pt.D),
					fmt.Sprintf("%02d.%02d.%04d", pt.D, pt.M, pt.Y), fmt.Sprintf("%d.%d.%04d", pt.D, pt.M, pt.Y))
			}
		}
	}
	forms = uniq(forms)
	if len(forms) == 0 {
		return func(s string) string { return s }
	}
	quoted := make([]string, len(forms))
	for i, f := range forms {
		quoted[i] = regexp.QuoteMeta(f)
	}
	re := regexp.MustCompile(`(^|[^0-9.])(` + strings.Join(quoted, "|") + `)($|[^0-9])`)
	return func(s string) string {
		// Two passes: adjacent matches share the separator between them.
		for i := 0; i < 2; i++ {
			s = re.ReplaceAllString(s, "${1}"+DateMark+"${3}")
		}
		return s
	}
}

func uniq(in []string) []string {
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !model.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
