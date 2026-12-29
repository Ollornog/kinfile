package html

import (
	"html/template"
	"path"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/check"
	"github.com/Ollornog/kinfile/internal/dates"
	"github.com/Ollornog/kinfile/internal/i18n"
	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/slug"
)

// ---- tree / start page ----

type treePerson struct {
	Name   string `json:"n"`
	Years  string `json:"y,omitempty"`
	Sex    string `json:"s,omitempty"`
	Hidden bool   `json:"h,omitempty"`
	// Parents holds one entry per parent link: [id, type] or, with an explicit status, [id, type, status],
	// and for a hypothesis also its note: [id, type, "hypothesis", note].
	Parents [][]string `json:"p,omitempty"`
	URL     string     `json:"u,omitempty"`
	Search  string     `json:"q,omitempty"`
	Names   []string   `json:"a,omitempty"`
}

type treeFamily struct {
	ID       string   `json:"id,omitempty"`
	Partners []string `json:"p"`
	Type     string   `json:"t,omitempty"`
	URL      string   `json:"u,omitempty"`
	// Implicit marks a couple derived from a shared child, without a family file.
	Implicit bool `json:"x,omitempty"`
}

type treeData struct {
	People   map[string]treePerson `json:"people"`
	Families []treeFamily          `json:"families"`
	Root     string                `json:"root"`
	Text     map[string]string     `json:"text"`
}

// treeTexts are the UI strings the tree script needs, without the "ui." prefix.
var treeTexts = []string{"ui.openfile", "ui.living", "ui.private", "ui.parents", "ui.children", "ui.partners",
	"ui.siblings", "ui.none", "ui.focus", "ui.unknownp", "ui.showparents", "ui.hideparents", "ui.showchildren",
	"ui.hidechildren", "ui.showsiblings", "ui.hidesiblings", "ui.showside", "ui.hideside",
	"ui.names", "ui.callname", "ui.birthname", "ui.marriedname", "ui.aka", "ui.implicitcouple"}

func (s *site) index() error {
	return s.render("index.html", "tree", pageData{Title: s.t("nav.tree"), Nav: "tree", Data: s.treeData(), Script: true, Full: true})
}

// treeData builds the JSON the tree script draws from: people with their parent links (type, status), families
// with their type, and the implicit couples (parents of a shared child without a family file).
func (s *site) treeData() treeData {
	td := treeData{People: map[string]treePerson{}, Root: s.a.Config.RootPerson, Text: map[string]string{}}
	for _, p := range s.a.People {
		tp := treePerson{Sex: p.Sex}
		if p.Redacted != "" {
			tp.Name, tp.Hidden, tp.Sex = s.t("ui."+p.Redacted), true, ""
		} else {
			tp.Name, tp.Years, tp.URL = p.DisplayName(), s.lifeYears(p), p.ID+".html"
			tp.Names = s.otherNames(p)
			tp.Search = strings.Join(append([]string{p.Name.Given, p.Name.Call, p.Name.Surname, p.Name.BirthSurname,
				slug.Text(p.Name.Given + " " + p.Name.Surname + " " + p.Name.BirthSurname)}, p.Name.Aka...), " ")
		}
		for _, pr := range p.Parents {
			if s.a.Person(pr.ID) != nil {
				tp.Parents = append(tp.Parents, treeParent(pr))
			}
		}
		td.People[p.ID] = tp
	}
	for _, f := range s.a.Families {
		td.Families = append(td.Families, treeFamily{ID: f.ID, Partners: f.Partners, Type: f.Type, URL: f.ID + ".html"})
	}
	for _, f := range s.a.ImplicitCouples() {
		// Like a family file, a couple of two placeholders is no part of the public edition.
		if s.a.Person(f.Partners[0]).Redacted != "" && s.a.Person(f.Partners[1]).Redacted != "" {
			continue
		}
		td.Families = append(td.Families, treeFamily{Partners: f.Partners, Type: f.Type, Implicit: true})
	}
	// The tree places a person's partners in the order of the families, so they go in the order the couples
	// began; couples without any date keep their place after the dated ones (family files before implicit ones).
	start := map[string]int{}
	for _, f := range append(append([]*model.Family(nil), s.a.Families...), s.a.ImplicitCouples()...) {
		start[model.CoupleKey(f.Partners)] = s.coupleStart(f)
	}
	sort.SliceStable(td.Families, func(i, j int) bool {
		return start[model.CoupleKey(td.Families[i].Partners)] < start[model.CoupleKey(td.Families[j].Partners)]
	})
	if td.Root == "" || s.a.Person(td.Root) == nil {
		td.Root = ""
		for _, p := range s.a.People {
			if p.Redacted == "" {
				td.Root = p.ID
				break
			}
		}
	}
	for _, k := range treeTexts {
		td.Text[strings.TrimPrefix(k, "ui.")] = s.t(k)
	}
	for _, k := range []string{"ft.marriage", "ft.partnership", "ft.unknown", "st.hypothesis"} {
		td.Text[strings.ReplaceAll(k, ".", "")] = s.t(k)
	}
	return td
}

// coupleStart is the sort key of when a couple began: the earliest engagement or marriage date, otherwise the
// birth of its eldest visible child, otherwise unknown (sorts last).
func (s *site) coupleStart(f *model.Family) int {
	key := 1 << 30
	for i := range f.Events {
		if t := f.Events[i].Type; t == "engagement" || t == "marriage" {
			key = min(key, f.Events[i].ParsedDate().SortKey())
		}
	}
	if key < 1<<30 {
		return key
	}
	for _, c := range s.a.ChildrenOfFamily(f) {
		if p := s.a.Person(c.ID); p != nil && p.Redacted == "" {
			if e := model.MainEvent(p.Events, "birth"); e != nil {
				key = min(key, e.ParsedDate().SortKey())
			}
		}
	}
	return key
}

// treeParent is the tree entry of one parent link.
func treeParent(pr model.ParentRef) []string {
	switch {
	case pr.Status == model.StatusHypothesis && strings.TrimSpace(pr.Note) != "":
		return []string{pr.ID, pr.Type, pr.Status, strings.TrimSpace(pr.Note)}
	case pr.Status != "":
		return []string{pr.ID, pr.Type, pr.Status}
	}
	return []string{pr.ID, pr.Type}
}

// otherNames lists, for the tree details, the names a person is known by besides the shown one: full name
// with the married name, call name, birth name and aliases, each with its label.
func (s *site) otherNames(p *model.Person) []string {
	var out []string
	add := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, label+": "+v)
		}
	}
	add(s.t("ui.birthname"), p.Name.BirthSurname)
	add(s.t("ui.marriedname"), p.MarriedName())
	add(s.t("ui.callname"), p.Name.Call)
	if len(p.Name.Aka) > 0 {
		add(s.t("ui.aka"), strings.Join(p.Name.Aka, ", "))
	}
	return out
}

// ---- people ----

type relRow struct {
	Link template.HTML
	Note string
	// Evidence is set for parent links: status, citations and note.
	Evidence template.HTML
}

type famRow struct {
	Family   *model.Family
	Partner  template.HTML
	Children []relRow
	Marriage string
}

type fileRow struct {
	URL     string
	Name    string
	Image   bool
	Caption template.HTML
}

type personView struct {
	P        *model.Person
	Years    string
	Events   []eventRow
	Parents  []relRow
	Families []famRow
	Children []relRow
	Siblings []relRow
	Body     template.HTML
	Citing   []template.HTML
	Photos   []fileRow
	Findings []check.Finding
}

type eventRow struct {
	E           model.Event
	Alternative bool
}

func (s *site) eventRows(events []model.Event) []eventRow {
	out := make([]eventRow, 0, len(events))
	count := map[string]int{}
	for _, e := range events {
		count[e.Type]++
	}
	sorted := append([]model.Event(nil), events...)
	// Chronological, undated events keep their position relative to each other at the end.
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].ParsedDate().SortKey() < sorted[j].ParsedDate().SortKey()
	})
	for _, e := range sorted {
		out = append(out, eventRow{E: e, Alternative: count[e.Type] > 1 && !e.Preferred && e.Type != "residence" &&
			e.Type != "occupation" && e.Type != "other" && e.Type != "education" && e.Type != "military"})
	}
	return out
}

func (s *site) people() error {
	type row struct {
		P                      *model.Person
		Birth, Death           string
		BirthKey, DeathKey     int
		BirthPlace, DeathPlace string
		SortName               string
	}
	var rows []row
	for _, p := range s.a.People {
		if p.Redacted != "" {
			continue
		}
		r := row{P: p, SortName: slug.Text(p.SortName()), BirthKey: 1 << 30, DeathKey: 1 << 30}
		if e := model.MainEvent(p.Events, "birth"); e != nil {
			r.Birth, r.BirthPlace, r.BirthKey = s.date(e.Date), e.Place, e.ParsedDate().SortKey()
		}
		if e := model.MainEvent(p.Events, "death"); e != nil {
			r.Death, r.DeathPlace, r.DeathKey = s.date(e.Date), e.Place, e.ParsedDate().SortKey()
		}
		rows = append(rows, r)
		if err := s.personPage(p); err != nil {
			return err
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].SortName < rows[j].SortName })
	return s.render("people.html", "people", pageData{Title: s.t("nav.people"), Nav: "people", Data: rows})
}

func (s *site) personPage(p *model.Person) error {
	v := personView{P: p, Years: s.lifeYears(p), Events: s.eventRows(p.Events)}
	for _, pr := range p.Parents {
		ev := pr.AsEvent()
		evidence := s.status(ev) + " " + s.cites(ev)
		if pr.Note != "" {
			evidence += template.HTML(` <span class="muted small">` + template.HTMLEscapeString(s.plain(pr.Note)) + `</span>`)
		}
		v.Parents = append(v.Parents, relRow{Link: s.personLink(pr.ID), Note: s.ptype(pr.Type), Evidence: evidence})
	}
	for _, f := range s.a.FamiliesOf(p.ID) {
		fr := famRow{Family: f, Partner: template.HTML(template.HTMLEscapeString(s.t("ui.unknownp")))}
		for _, id := range f.Partners {
			if id != p.ID {
				fr.Partner = s.personLink(id)
			}
		}
		if e := model.MainEvent(f.Events, "marriage"); e != nil {
			fr.Marriage = s.date(e.Date)
		}
		for _, c := range s.a.ChildrenOfFamily(f) {
			fr.Children = append(fr.Children, relRow{Link: s.personLink(c.ID), Note: s.ptype(c.Type)})
		}
		v.Families = append(v.Families, fr)
	}
	for _, c := range s.a.ChildrenOf(p.ID) {
		v.Children = append(v.Children, relRow{Link: s.personLink(c.ID), Note: s.ptype(c.Type)})
	}
	for _, sib := range s.a.SiblingsOf(p) {
		note := ""
		if sib.Half {
			note = s.t("ui.half")
		}
		v.Siblings = append(v.Siblings, relRow{Link: s.personLink(sib.ID), Note: note})
	}
	v.Body = s.markdown(p.Body, p.Path)
	// Sources: cited by events, listing the person, or referenced in the text.
	seen := map[string]bool{}
	addSrc := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if src := s.a.Source(id); src != nil {
			v.Citing = append(v.Citing, template.HTML(string(s.sourceLink(id, ""))+" "+template.HTMLEscapeString(src.Title)))
		}
	}
	for _, e := range p.Events {
		for _, c := range e.Citations() {
			addSrc(c.SourceID)
		}
	}
	for _, src := range s.a.Sources {
		if model.Contains(src.People, p.ID) {
			addSrc(src.ID)
		}
	}
	for _, m := range model.RefRe.FindAllStringSubmatch(p.Body, -1) {
		if m[1] == "Q" {
			addSrc("Q" + m[2])
		}
	}
	sort.Slice(v.Citing, func(i, j int) bool { return v.Citing[i] < v.Citing[j] })
	// Photos: own photo folder plus image files of photo sources naming the person.
	for _, ph := range p.Photos {
		if u := s.fileURL(ph); u != "" {
			v.Photos = append(v.Photos, fileRow{URL: u, Name: path.Base(ph), Image: isImage(ph)})
		}
	}
	for _, src := range s.a.Sources {
		if src.Kind != "photo" || !model.Contains(src.People, p.ID) {
			continue
		}
		for _, f := range src.Files() {
			if u := s.fileURL(f); u != "" && isImage(f) {
				v.Photos = append(v.Photos, fileRow{URL: u, Name: path.Base(f), Image: true,
					Caption: s.sourceLink(src.ID, "")})
			}
		}
	}
	v.Findings = check.For(s.opt.Findings, p.ID)
	return s.render(p.ID+".html", "person", pageData{Title: p.DisplayName(), Nav: "people", Data: v, Script: true})
}

func (s *site) ptype(t string) string {
	if t == "" || t == "biological" {
		return ""
	}
	return s.t("pt." + t)
}

// ---- families ----

type familyView struct {
	F        *model.Family
	Partners []template.HTML
	Events   []eventRow
	Children []relRow
	Body     template.HTML
	Findings []check.Finding
}

func (s *site) families() error {
	type row struct {
		F        *model.Family
		Name     string
		Marriage string
	}
	var rows []row
	for _, f := range s.a.Families {
		v := familyView{F: f, Events: s.eventRows(f.Events), Body: s.markdown(f.Body, f.Path),
			Findings: check.For(s.opt.Findings, f.ID)}
		for _, id := range f.Partners {
			v.Partners = append(v.Partners, s.personLink(id))
		}
		for _, c := range s.a.ChildrenOfFamily(f) {
			v.Children = append(v.Children, relRow{Link: s.personLink(c.ID), Note: s.ptype(c.Type)})
		}
		if err := s.render(f.ID+".html", "family", pageData{Title: s.familyName(f), Nav: "families", Data: v, Script: true}); err != nil {
			return err
		}
		r := row{F: f, Name: s.familyName(f)}
		if e := model.MainEvent(f.Events, "marriage"); e != nil {
			r.Marriage = s.date(e.Date)
		}
		rows = append(rows, r)
	}
	return s.render("families.html", "families", pageData{Title: s.t("nav.families"), Nav: "families", Data: rows})
}

// ---- sources ----

type citedBy struct {
	Who   template.HTML
	Event string
	Date  string
	Page  string
}

type sourceView struct {
	S         *model.Source
	Originals []fileRow
	Derived   []fileRow
	People    []template.HTML
	CitedBy   []citedBy
	Body      template.HTML
	Findings  []check.Finding
}

func (s *site) fileRows(files []string) []fileRow {
	var out []fileRow
	for _, f := range files {
		if u := s.fileURL(f); u != "" {
			out = append(out, fileRow{URL: u, Name: path.Base(f), Image: isImage(f)})
		}
	}
	return out
}

func (s *site) sources() error {
	type group struct {
		Kind    string
		Sources []*model.Source
	}
	byKind := map[string][]*model.Source{}
	for _, src := range s.a.Sources {
		byKind[src.Kind] = append(byKind[src.Kind], src)
		v := sourceView{S: src, Originals: s.fileRows(src.Originals), Derived: s.fileRows(src.Derived),
			Body: s.markdown(src.Body, src.Path), Findings: check.For(s.opt.Findings, src.ID)}
		for _, id := range src.People {
			v.People = append(v.People, s.personLink(id))
		}
		v.CitedBy = s.citedBy(src.ID)
		if err := s.render(src.ID+".html", "source", pageData{Title: src.Title, Nav: "sources", Data: v, Script: true}); err != nil {
			return err
		}
	}
	var groups []group
	kinds := append(append([]string(nil), model.SourceKinds...), "")
	for k := range byKind {
		if !model.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	for _, k := range kinds {
		if len(byKind[k]) > 0 {
			groups = append(groups, group{Kind: k, Sources: byKind[k]})
		}
	}
	return s.render("sources.html", "sources", pageData{Title: s.t("nav.sources"), Nav: "sources", Data: groups, Script: true})
}

func (s *site) citedBy(id string) []citedBy {
	var out []citedBy
	scan := func(who template.HTML, events []model.Event) {
		for _, e := range events {
			for _, c := range e.Citations() {
				if c.SourceID == id {
					out = append(out, citedBy{Who: who, Event: s.evLabel(e), Date: s.date(e.Date), Page: c.Page})
				}
			}
		}
	}
	for _, p := range s.a.People {
		if p.Redacted == "" {
			scan(s.personLink(p.ID), p.Events)
		}
	}
	for _, f := range s.a.Families {
		scan(s.familyLink(f.ID), f.Events)
	}
	return out
}

// ---- timeline and places ----

type tlRow struct {
	Key   int
	Date  string
	Event string
	Who   template.HTML
	Place string
	Value string
	Stat  template.HTML
}

func (s *site) allEvents() []tlRow {
	var rows []tlRow
	add := func(who template.HTML, events []model.Event) {
		for _, e := range events {
			d, _ := dates.Parse(e.Date)
			rows = append(rows, tlRow{Key: d.SortKey(), Date: d.Format(s.lang), Event: s.evLabel(e), Who: who,
				Place: e.Place, Value: e.Value, Stat: s.status(e)})
		}
	}
	for _, p := range s.a.People {
		if p.Redacted == "" {
			add(s.personLink(p.ID), p.Events)
		}
	}
	for _, f := range s.a.Families {
		add(s.familyLink(f.ID), f.Events)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Key < rows[j].Key })
	return rows
}

func (s *site) timeline() error {
	var dated []tlRow
	undated := 0
	for _, r := range s.allEvents() {
		if r.Date == "" {
			undated++
			continue
		}
		dated = append(dated, r)
	}
	d := struct {
		Rows    []tlRow
		Undated int
	}{dated, undated}
	return s.render("timeline.html", "timeline", pageData{Title: s.t("nav.timeline"), Nav: "timeline", Data: d, Script: true})
}

func (s *site) places() error {
	type place struct {
		Name   string
		Anchor string
		Rows   []tlRow
	}
	byName := map[string]*place{}
	var list []*place
	for _, r := range s.allEvents() {
		name := strings.TrimSpace(r.Place)
		if name == "" {
			continue
		}
		pl := byName[name]
		if pl == nil {
			pl = &place{Name: name, Anchor: "pl-" + slug.Text(name)}
			byName[name] = pl
			list = append(list, pl)
		}
		pl.Rows = append(pl.Rows, r)
	}
	sort.SliceStable(list, func(i, j int) bool { return slug.Text(list[i].Name) < slug.Text(list[j].Name) })
	return s.render("places.html", "places", pageData{Title: s.t("nav.places"), Nav: "places", Data: list, Script: true})
}

// ---- hypotheses and open questions ----

func (s *site) questions() error {
	type item struct {
		Who        template.HTML
		Hypotheses template.HTML
		Questions  template.HTML
	}
	var items []item
	hyp := []string{"hypothesen", "hypotheses", "hypothesis"}
	que := []string{"offene fragen", "open questions"}
	add := func(who template.HTML, body, base string) {
		h, q := sections(body, hyp...), sections(body, que...)
		if h == "" && q == "" {
			return
		}
		it := item{Who: who}
		if h != "" {
			it.Hypotheses = s.markdown(h, base)
		}
		if q != "" {
			it.Questions = s.markdown(q, base)
		}
		items = append(items, it)
	}
	for _, p := range s.a.People {
		if p.Redacted == "" {
			add(s.personLink(p.ID), p.Body, p.Path)
		}
	}
	for _, f := range s.a.Families {
		add(s.familyLink(f.ID), f.Body, f.Path)
	}
	for _, src := range s.a.Sources {
		add(s.sourceLink(src.ID, ""), src.Body, src.Path)
	}
	return s.render("questions.html", "questions", pageData{Title: s.t("nav.questions"), Nav: "questions", Data: items})
}

// ---- findings ----

func (s *site) findings() error {
	if s.a.Public {
		return nil
	}
	type group struct {
		Label    string
		Findings []check.Finding
	}
	var groups []group
	for sev := check.Error; sev <= check.Notice; sev++ {
		g := group{Label: sev.Symbol() + " " + s.t("sev."+sev.Key())}
		for _, f := range s.opt.Findings {
			if f.Severity == sev {
				g.Findings = append(g.Findings, f)
			}
		}
		groups = append(groups, g)
	}
	return s.render("findings.html", "findings", pageData{Title: s.t("nav.findings"), Nav: "findings", Data: groups, Script: true})
}

// recordLink links the record a finding belongs to.
func (s *site) recordLink(f check.Finding) template.HTML {
	switch f.Kind {
	case "person":
		if s.a.Person(f.ID) != nil {
			return s.personLink(f.ID)
		}
	case "family":
		if s.a.Family(f.ID) != nil {
			return s.familyLink(f.ID)
		}
	case "source":
		if s.a.Source(f.ID) != nil {
			return s.sourceLink(f.ID, "")
		}
	}
	return template.HTML(template.HTMLEscapeString(f.Path))
}

// ---- research and context pages ----

func (s *site) pages() error {
	type entry struct {
		Title, URL, Path string
	}
	groups := map[string][]entry{}
	for _, pg := range s.a.Pages {
		d := struct {
			P    *model.Page
			Body template.HTML
		}{pg, s.markdown(pg.Body, pg.Path)}
		if err := s.render(s.pageURL[pg], "page", pageData{Title: pg.Title, Nav: "pages", Data: d, Script: true}); err != nil {
			return err
		}
		groups[pg.Section] = append(groups[pg.Section], entry{pg.Title, s.pageURL[pg], pg.Path})
	}
	d := []struct {
		Label   string
		Entries []entry
	}{
		{i18n.T(s.lang, "ui.research"), groups["research"]},
		{i18n.T(s.lang, "ui.context"), groups["context"]},
	}
	return s.render("pages.html", "pages", pageData{Title: s.t("nav.pages"), Nav: "pages", Data: d})
}
