// Package gedcom writes an archive as GEDCOM 5.5.1 (UTF-8).
package gedcom

import (
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Ollornog/kinfile/internal/i18n"
	"github.com/Ollornog/kinfile/internal/linked"
	"github.com/Ollornog/kinfile/internal/model"
)

// Options control the export.
type Options struct {
	// FilePath maps an archive-relative file path to the path written into OBJE/FILE.
	// Returning "" omits the file.
	FilePath func(rel string) string
	// Version is written into the header.
	Version string
	// Link, if set, decides where a link destination dest in a text from the archive file base leads (the public
	// edition's decision, html.PublicLinks): ok false keeps it as written, "" withholds it. Every free text (record
	// texts, event values and notes, citations, URLs) then goes through it: a withheld link keeps its text and gets
	// the marker "[not public]" in place of its path. Without Link, texts are written as they are (internal).
	Link func(base, dest string) (out string, ok bool)
}

var personTags = map[string]string{
	"birth": "BIRT", "baptism": "BAPM", "confirmation": "CONF", "death": "DEAT", "burial": "BURI",
	"residence": "RESI", "occupation": "OCCU", "education": "EDUC", "religion": "RELI",
	"emigration": "EMIG", "immigration": "IMMI",
}

var familyTags = map[string]string{"engagement": "ENGA", "marriage": "MARR", "divorce": "DIV"}

// valueTags carry their value on the tag line.
var valueTags = map[string]bool{"OCCU": true, "EDUC": true, "RELI": true}

type writer struct {
	w      io.Writer
	err    error
	link   func(base, dest string) (string, bool)
	marker string
}

// text applies the link decision (Options.Link) to a free text written in the archive file base.
func (w *writer) text(base, s string) string {
	if w.link == nil {
		return s
	}
	return linked.RewriteMarkdown(s, func(dest string) (string, bool) { return w.link(base, dest) }, w.marker)
}

// line writes one GEDCOM line, splitting long values with CONC and newlines with CONT.
func (w *writer) line(level int, tag, value string) {
	if w.err != nil {
		return
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	parts := strings.Split(value, "\n")
	for i, part := range parts {
		lv, tg := level, tag
		if i > 0 {
			lv, tg = level+1, "CONT"
		}
		chunks := split(part, 200)
		for j, ch := range chunks {
			l, t := lv, tg
			if j > 0 {
				l, t = level+1, "CONC"
			}
			if ch == "" {
				_, w.err = fmt.Fprintf(w.w, "%d %s\r\n", l, t)
			} else {
				_, w.err = fmt.Fprintf(w.w, "%d %s %s\r\n", l, t, ch)
			}
		}
	}
}

// split cuts s into chunks of at most n bytes on rune boundaries, never leaving a chunk that
// starts or ends with a space (readers may trim those).
func split(s string, n int) []string {
	if len(s) <= n {
		return []string{s}
	}
	var out []string
	for len(s) > n {
		cut := n
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		for cut > 1 && (s[cut-1] == ' ' || s[cut] == ' ') {
			cut--
			for cut > 0 && !utf8.RuneStart(s[cut]) {
				cut--
			}
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	return append(out, s)
}

func xref(id string) string { return "@" + id + "@" }

// url applies the link decision to a URL of a source: a withheld one becomes the marker.
func (w *writer) url(base, u string) string {
	if w.link == nil {
		return u
	}
	out, ok := w.link(base, u)
	switch {
	case !ok:
		return u
	case out == "":
		return w.marker
	}
	return out
}

// Write writes the archive as GEDCOM.
func Write(out io.Writer, a *model.Archive, opt Options) error {
	lang := a.Config.Lang
	w := &writer{w: out, link: opt.Link, marker: "[" + i18n.T(lang, "ui.withheldlink") + "]"}
	w.line(0, "HEAD", "")
	w.line(1, "SOUR", "KINFILE")
	if opt.Version != "" {
		w.line(2, "VERS", opt.Version)
	}
	w.line(2, "NAME", "kinfile")
	w.line(1, "GEDC", "")
	w.line(2, "VERS", "5.5.1")
	w.line(2, "FORM", "LINEAGE-LINKED")
	w.line(1, "CHAR", "UTF-8")
	if lang == "de" {
		w.line(1, "LANG", "German")
	} else {
		w.line(1, "LANG", "English")
	}
	w.line(1, "SUBM", "@SUBM1@")
	w.line(1, "NOTE", a.Config.Title)
	w.line(0, "@SUBM1@ SUBM", "")
	w.line(1, "NAME", a.Config.Title)

	fams, childFams := families(a)
	repos := repositories(a)

	for _, p := range a.People {
		writePerson(w, a, p, fams, childFams[p.ID], opt)
	}
	for _, f := range fams {
		writeFamily(w, a, f, opt)
	}
	for _, s := range a.Sources {
		writeSource(w, a, s, repos, opt)
	}
	for i, name := range repos.names {
		w.line(0, fmt.Sprintf("@R%d@ REPO", i+1), "")
		w.line(1, "NAME", name)
	}
	w.line(0, "TRLR", "")
	return w.err
}

type famLink struct {
	FamilyID string
	Type     string
}

// families returns all families including synthetic ones for parent groups without a family file,
// plus the FAMC links per child.
func families(a *model.Archive) ([]*model.Family, map[string][]famLink) {
	fams := append([]*model.Family(nil), a.Families...)
	childFams := map[string][]famLink{}
	n := 0
	for _, p := range a.People {
		for _, g := range model.ParentGroups(p) {
			var f *model.Family
			for _, cand := range fams {
				if sameSet(cand.Partners, g.Parents) {
					f = cand
					break
				}
			}
			if f == nil {
				n++
				f = &model.Family{ID: fmt.Sprintf("FX%04d", n), Partners: g.Parents, Synthetic: true}
				fams = append(fams, f)
			}
			childFams[p.ID] = append(childFams[p.ID], famLink{FamilyID: f.ID, Type: g.Type})
		}
	}
	return fams, childFams
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !model.Contains(b, x) {
			return false
		}
	}
	return true
}

func displayGiven(p *model.Person, a *model.Archive) string {
	if p.Redacted != "" {
		return i18n.T(a.Config.Lang, "ui."+p.Redacted)
	}
	return p.Name.Given
}

func writePerson(w *writer, a *model.Archive, p *model.Person, fams []*model.Family, famc []famLink, opt Options) {
	w.line(0, xref(p.ID)+" INDI", "")
	if p.Redacted != "" {
		w.line(1, "NAME", displayGiven(p, a))
	} else {
		w.line(1, "NAME", strings.TrimSpace(p.Name.Given+" /"+p.Name.Surname+"/"))
		if p.Name.Given != "" {
			w.line(2, "GIVN", p.Name.Given)
		}
		if p.Name.Surname != "" {
			w.line(2, "SURN", p.Name.Surname)
		}
		if p.Name.Call != "" {
			w.line(2, "NICK", p.Name.Call)
		}
		if p.Name.BirthSurname != "" && p.Name.BirthSurname != p.Name.Surname {
			w.line(2, "TYPE", "married")
			w.line(1, "NAME", strings.TrimSpace(p.Name.Given+" /"+p.Name.BirthSurname+"/"))
			w.line(2, "TYPE", "birth")
		}
		for _, aka := range p.Name.Aka {
			w.line(1, "NAME", aka)
			w.line(2, "TYPE", "aka")
		}
	}
	switch p.Sex {
	case "m":
		w.line(1, "SEX", "M")
	case "f":
		w.line(1, "SEX", "F")
	default:
		w.line(1, "SEX", "U")
	}
	for _, e := range ordered(p.Events) {
		writeEvent(w, a, e, personTags, p.Path)
	}
	for _, l := range famc {
		w.line(1, "FAMC", xref(l.FamilyID))
		switch l.Type {
		case "", "biological":
			w.line(2, "PEDI", "birth")
		case "adoptive":
			w.line(2, "PEDI", "adopted")
		case "foster":
			w.line(2, "PEDI", "foster")
		default:
			w.line(2, "NOTE", "Relationship: "+l.Type)
		}
	}
	for _, f := range fams {
		if model.Contains(f.Partners, p.ID) {
			w.line(1, "FAMS", xref(f.ID))
		}
	}
	if p.FamilySearch != "" {
		w.line(1, "REFN", p.FamilySearch)
		w.line(2, "TYPE", "FamilySearch")
	}
	for _, ph := range p.Photos {
		writeObje(w, 1, ph, opt)
	}
	if body := strings.TrimSpace(p.Body); body != "" {
		w.line(1, "NOTE", w.text(p.Path, body))
	}
}

// ordered puts preferred events before alternatives of the same type, keeping file order otherwise.
func ordered(events []model.Event) []model.Event {
	out := append([]model.Event(nil), events...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Type == out[j].Type && out[i].Preferred && !out[j].Preferred
	})
	return out
}

func writeEvent(w *writer, a *model.Archive, e model.Event, tags map[string]string, base string) {
	tag, ok := tags[e.Type]
	typ := ""
	if !ok {
		tag = "EVEN"
		typ = "Event"
		if e.Type != "" {
			typ = strings.ToUpper(e.Type[:1]) + e.Type[1:]
		}
		if e.Type == "other" && e.Label != "" {
			typ = e.Label
		}
	}
	val := ""
	if valueTags[tag] {
		val = w.text(base, e.Value)
	} else if tag == "DEAT" || tag == "BIRT" || tag == "MARR" {
		if e.Date == "" && e.Place == "" {
			val = "Y"
		}
	}
	w.line(1, tag, val)
	if typ != "" {
		w.line(2, "TYPE", typ)
	}
	if d := e.ParsedDate(); !d.IsZero() {
		w.line(2, "DATE", d.GEDCOM())
	}
	if e.Place != "" {
		w.line(2, "PLAC", e.Place)
	}
	if e.Value != "" && !valueTags[tag] {
		if tag == "RESI" {
			w.line(2, "ADDR", w.text(base, e.Value))
		} else {
			w.line(2, "NOTE", w.text(base, e.Value))
		}
	}
	status := a.EventStatus(&e)
	for _, c := range e.Citations() {
		s := a.Source(c.SourceID)
		if s == nil {
			if a.WithheldSources[c.SourceID] {
				w.line(2, "NOTE", "Source: "+i18n.T(a.Config.Lang, "ui.withheld"))
			}
			continue
		}
		w.line(2, "SOUR", xref(s.ID))
		if c.Page != "" {
			w.line(3, "PAGE", c.Page)
		}
		w.line(3, "QUAY", quay(s, status))
	}
	var notes []string
	if e.Status != "" || status == model.StatusUnsourced {
		notes = append(notes, "Status: "+status)
	}
	if e.Preferred {
		notes = append(notes, "Preferred")
	}
	if e.Note != "" {
		notes = append(notes, w.text(base, e.Note))
	}
	if len(notes) > 0 {
		w.line(2, "NOTE", strings.Join(notes, "\n"))
	}
}

// quay maps source quality and event status to a GEDCOM certainty assessment (0–3).
func quay(s *model.Source, status string) string {
	switch status {
	case model.StatusHypothesis:
		return "0"
	case model.StatusUncertain:
		return "1"
	}
	switch {
	case s.Quality.Source == "original" && s.Quality.Information == "primary":
		return "3"
	case s.Quality.Source == "authored" || s.Quality.Information == "undetermined":
		return "1"
	case s.Quality.Source == "" && s.Quality.Information == "":
		return "1"
	}
	return "2"
}

func writeFamily(w *writer, a *model.Archive, f *model.Family, opt Options) {
	w.line(0, xref(f.ID)+" FAM", "")
	var husb, wife []string
	for _, id := range f.Partners {
		if p := a.Person(id); p != nil && p.Sex == "f" {
			wife = append(wife, id)
		} else {
			husb = append(husb, id)
		}
	}
	// GEDCOM 5.5.1 knows HUSB and WIFE only; same-sex couples use the order of the file.
	if len(husb) == 2 {
		w.line(1, "HUSB", xref(husb[0]))
		w.line(1, "WIFE", xref(husb[1]))
	} else if len(wife) == 2 {
		w.line(1, "HUSB", xref(wife[0]))
		w.line(1, "WIFE", xref(wife[1]))
	} else {
		for _, id := range husb {
			w.line(1, "HUSB", xref(id))
		}
		for _, id := range wife {
			w.line(1, "WIFE", xref(id))
		}
	}
	for _, c := range childrenOf(a, f) {
		w.line(1, "CHIL", xref(c))
	}
	for _, e := range ordered(f.Events) {
		writeEvent(w, a, e, familyTags, f.Path)
	}
	if body := strings.TrimSpace(f.Body); body != "" {
		w.line(1, "NOTE", w.text(f.Path, body))
	}
}

func childrenOf(a *model.Archive, f *model.Family) []string {
	var out []string
	for _, p := range a.People {
		for _, g := range model.ParentGroups(p) {
			if sameSet(g.Parents, f.Partners) {
				out = append(out, p.ID)
				break
			}
		}
	}
	return out
}

type repoIndex struct {
	names []string
	idx   map[string]int
}

func repositories(a *model.Archive) repoIndex {
	r := repoIndex{idx: map[string]int{}}
	for _, s := range a.Sources {
		if s.Repository == "" {
			continue
		}
		if _, ok := r.idx[s.Repository]; !ok {
			r.idx[s.Repository] = len(r.names)
			r.names = append(r.names, s.Repository)
		}
	}
	return r
}

func writeSource(w *writer, a *model.Archive, s *model.Source, repos repoIndex, opt Options) {
	w.line(0, xref(s.ID)+" SOUR", "")
	w.line(1, "TITL", s.Title)
	if s.Author != "" {
		w.line(1, "AUTH", s.Author)
	}
	if s.Repository != "" {
		w.line(1, "REPO", fmt.Sprintf("@R%d@", repos.idx[s.Repository]+1))
		if s.CallNumber != "" {
			w.line(2, "CALN", s.CallNumber)
		}
	}
	if s.Kind != "" {
		w.line(1, "ABBR", s.ID+" "+s.Kind)
	}
	var notes []string
	if s.Citation != "" {
		notes = append(notes, w.text(s.Path, s.Citation))
	}
	if s.Date != "" {
		notes = append(notes, "Date: "+(&model.Event{Date: s.Date}).ParsedDate().Format(a.Config.Lang))
	}
	for _, u := range s.URLs {
		notes = append(notes, w.url(s.Path, u))
	}
	if len(notes) > 0 {
		w.line(1, "NOTE", strings.Join(notes, "\n"))
	}
	if body := strings.TrimSpace(s.Body); body != "" {
		w.line(1, "TEXT", w.text(s.Path, body))
	}
	for _, f := range s.Files() {
		writeObje(w, 1, f, opt)
	}
}

func writeObje(w *writer, level int, rel string, opt Options) {
	p := rel
	if opt.FilePath != nil {
		p = opt.FilePath(rel)
	}
	if p == "" {
		return
	}
	w.line(level, "OBJE", "")
	w.line(level+1, "FILE", p)
	form := strings.ToLower(strings.TrimPrefix(path.Ext(rel), "."))
	if form == "jpeg" {
		form = "jpg"
	}
	if form == "" {
		form = "unknown"
	}
	w.line(level+2, "FORM", form)
	w.line(level+1, "TITL", path.Base(rel))
}
