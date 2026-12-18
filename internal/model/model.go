// Package model holds the in-memory representation of a kinfile archive:
// people, families, sources and free pages, plus relationship helpers.
package model

import (
	"regexp"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/config"
	"github.com/Ollornog/kinfile/internal/dates"
	"gopkg.in/yaml.v3"
)

// Person event types.
var PersonEventTypes = []string{"birth", "baptism", "confirmation", "death", "burial", "residence", "occupation",
	"education", "military", "religion", "emigration", "immigration", "other"}

// Family event types.
var FamilyEventTypes = []string{"engagement", "marriage", "separation", "divorce", "other"}

// Source kinds.
var SourceKinds = []string{"civil-record", "church-record", "directory", "archive-file", "military", "newspaper",
	"gravestone", "photo", "letter", "message", "oral", "manuscript", "index", "book", "website", "tree"}

// Event statuses.
const (
	StatusConfirmed = "confirmed"
	// StatusProbable: not stated by one source, but the evidence agrees (for example the same name,
	// day and place in two independent records).
	StatusProbable   = "probable"
	StatusReported   = "reported"
	StatusHypothesis = "hypothesis"
	StatusUncertain  = "uncertain"
	// StatusUnsourced is derived only: the event cites no source.
	StatusUnsourced = "unsourced"
)

// Statuses are the values allowed in a status field, from strongest to weakest.
var Statuses = []string{StatusConfirmed, StatusProbable, StatusReported, StatusHypothesis, StatusUncertain}

// Contains reports whether list contains s.
func Contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Name is a person's name.
type Name struct {
	Given        string   `yaml:"given"`
	Call         string   `yaml:"call"`
	Surname      string   `yaml:"surname"`
	BirthSurname string   `yaml:"birth_surname"`
	Aka          []string `yaml:"aka"`
}

// ParentRef links a child to one parent. Type is empty for biological parents. Like an event,
// the link carries its evidence: sources, a status and a note.
type ParentRef struct {
	ID      string   `yaml:"id"`
	Type    string   `yaml:"type"`
	Sources []string `yaml:"sources"`
	Status  string   `yaml:"status"`
	Note    string   `yaml:"note"`
}

// AsEvent returns the evidence of the link as an event, so status and citations work the same way.
func (p ParentRef) AsEvent() Event {
	return Event{Type: "other", Sources: p.Sources, Status: p.Status, Note: p.Note}
}

// UnmarshalYAML accepts both "P0007" and {id: P0007, type: …}.
func (p *ParentRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		p.ID = n.Value
		return nil
	}
	type plain ParentRef
	return n.Decode((*plain)(p))
}

// Citation is one entry of an event's sources list: "Q0101" or "Q0101: page 4".
type Citation struct {
	SourceID string
	Page     string
	Raw      string
}

var citationRe = regexp.MustCompile(`^\s*(Q\d{4})\s*(?::\s*(.*?))?\s*$`)

// ParseCitation splits a citation string. ok is false if it does not start with a source ID.
func ParseCitation(s string) (Citation, bool) {
	m := citationRe.FindStringSubmatch(s)
	if m == nil {
		return Citation{Raw: s}, false
	}
	return Citation{SourceID: m[1], Page: m[2], Raw: s}, true
}

// Event is a dated fact about a person or family.
type Event struct {
	Type      string   `yaml:"type"`
	Label     string   `yaml:"label"`
	Date      string   `yaml:"date"`
	Place     string   `yaml:"place"`
	Value     string   `yaml:"value"`
	Sources   []string `yaml:"sources"`
	Status    string   `yaml:"status"`
	Note      string   `yaml:"note"`
	Preferred bool     `yaml:"preferred"`
	Private   bool     `yaml:"private"`
}

// ParsedDate returns the parsed date; invalid dates yield Unknown.
func (e *Event) ParsedDate() dates.Date {
	d, _ := dates.Parse(e.Date)
	return d
}

// Citations returns the parsed source citations (invalid entries keep only Raw).
func (e *Event) Citations() []Citation {
	out := make([]Citation, 0, len(e.Sources))
	for _, s := range e.Sources {
		c, _ := ParseCitation(s)
		out = append(out, c)
	}
	return out
}

// Person is one person file.
type Person struct {
	ID           string      `yaml:"id"`
	Name         Name        `yaml:"name"`
	Sex          string      `yaml:"sex"`
	Living       string      `yaml:"living"`
	Private      bool        `yaml:"private"`
	FamilySearch string      `yaml:"familysearch"`
	Parents      []ParentRef `yaml:"parents"`
	Events       []Event     `yaml:"events"`
	// Names says whom a bare first name in this record's texts means, e.g. {Klaus: P0049}. The
	// public edition replaces such a name by the reference if that person is hidden.
	Names map[string]string `yaml:"names"`

	// Body is the Markdown text after the front matter.
	Body string `yaml:"-"`
	// Path is the index file path relative to the archive root (slash separated).
	Path string `yaml:"-"`
	// Dir is the person folder relative to the archive root.
	Dir string `yaml:"-"`
	// Photos are files in the person's photo folder, relative to the archive root.
	Photos []string `yaml:"-"`
	// Redacted is set in public output: "living" or "private". All personal data is then removed.
	Redacted string `yaml:"-"`
}

// IsDeceased reports whether living is explicitly false.
func (p *Person) IsDeceased() bool { return p.Living == "false" }

// BirthName returns the birth surname (or the surname if none is given).
func (p *Person) BirthName() string {
	if p.Name.BirthSurname != "" {
		return p.Name.BirthSurname
	}
	return p.Name.Surname
}

// DisplayName returns "Given Surname".
func (p *Person) DisplayName() string {
	s := strings.TrimSpace(p.Name.Given + " " + p.LineName())
	if s == "" {
		return p.ID
	}
	return s
}

// LineName is the surname a person is filed under, as genealogy does: the birth surname where one is given,
// otherwise the surname.
func (p *Person) LineName() string {
	if p.Name.BirthSurname != "" {
		return p.Name.BirthSurname
	}
	return p.Name.Surname
}

// MarriedName returns the surname when it differs from the birth surname, otherwise "".
func (p *Person) MarriedName() string {
	if p.Name.BirthSurname != "" && p.Name.Surname != "" && p.Name.Surname != p.Name.BirthSurname {
		return p.Name.Surname
	}
	return ""
}

// SortName returns "Surname, Given" for sorting and lists, with the birth surname (LineName).
func (p *Person) SortName() string {
	sur := p.LineName()
	if sur == "" {
		return p.Name.Given
	}
	if p.Name.Given == "" {
		return sur
	}
	return sur + ", " + p.Name.Given
}

// MainEvent returns the preferred (or first) event of the given type, or nil.
func MainEvent(events []Event, typ string) *Event {
	var first *Event
	for i := range events {
		if events[i].Type != typ {
			continue
		}
		if events[i].Preferred {
			return &events[i]
		}
		if first == nil {
			first = &events[i]
		}
	}
	return first
}

// Family is one couple or partnership file.
type Family struct {
	ID       string   `yaml:"id"`
	Partners []string `yaml:"partners"`
	Type     string   `yaml:"type"`
	Private  bool     `yaml:"private"`
	Events   []Event  `yaml:"events"`
	// Names says whom a bare first name in this record's texts means, e.g. {Klaus: P0049}. The
	// public edition replaces such a name by the reference if that person is hidden.
	Names map[string]string `yaml:"names"`

	Body string `yaml:"-"`
	Path string `yaml:"-"`
	// Synthetic marks families created only to hold parent-child links (not in the archive).
	Synthetic bool `yaml:"-"`
}

// Quality describes source quality.
type Quality struct {
	Source      string `yaml:"source"`
	Information string `yaml:"information"`
}

// Rights describes sharing rights of a source.
type Rights struct {
	Share *bool  `yaml:"share"`
	Note  string `yaml:"note"`
}

// Shareable reports whether the source may appear in public output (default true).
func (r Rights) Shareable() bool { return r.Share == nil || *r.Share }

// Source is one source folder.
type Source struct {
	ID         string   `yaml:"id"`
	Title      string   `yaml:"title"`
	Kind       string   `yaml:"kind"`
	Date       string   `yaml:"date"`
	Author     string   `yaml:"author"`
	Repository string   `yaml:"repository"`
	CallNumber string   `yaml:"call_number"`
	Citation   string   `yaml:"citation"`
	URLs       []string `yaml:"urls"`
	Quality    Quality  `yaml:"quality"`
	People     []string `yaml:"people"`
	Rights     Rights   `yaml:"rights"`
	Private    bool     `yaml:"private"`
	Received   string   `yaml:"received"`
	// Names says whom a bare first name in this record's texts means, e.g. {Klaus: P0049}. The
	// public edition replaces such a name by the reference if that person is hidden.
	Names map[string]string `yaml:"names"`

	Body string `yaml:"-"`
	Path string `yaml:"-"`
	Dir  string `yaml:"-"`
	// Originals and Derived are files relative to the archive root.
	Originals []string `yaml:"-"`
	Derived   []string `yaml:"-"`
	// Withheld marks a citation target that exists but was removed from public output.
	Withheld bool `yaml:"-"`
}

// Files returns all files of the source (originals first).
func (s *Source) Files() []string {
	return append(append([]string{}, s.Originals...), s.Derived...)
}

// Page is a free Markdown page in the research or context folder.
type Page struct {
	// Section is "research" or "context".
	Section string
	Path    string
	Title   string
	Private bool
	Body    string
	Names   map[string]string
}

// Archive is a loaded archive.
type Archive struct {
	Root     string
	Config   config.Config
	People   []*Person
	Families []*Family
	Sources  []*Source
	Pages    []*Page

	// Public is true for a redacted copy.
	Public bool
	// WithheldSources lists IDs of sources removed from public output.
	WithheldSources map[string]bool
	// WithheldFamilies lists IDs of families removed from public output.
	WithheldFamilies map[string]bool
	// WithheldCouples lists the partner sets (CoupleKey) of those families, so a couple withheld as a family
	// does not come back as an implicit couple derived from parent links.
	WithheldCouples map[string]bool

	person map[string]*Person
	family map[string]*Family
	source map[string]*Source
}

// Index (re)builds the ID lookup maps and sorts records by ID. Call after changing the slices.
func (a *Archive) Index() {
	sort.SliceStable(a.People, func(i, j int) bool { return a.People[i].ID < a.People[j].ID })
	sort.SliceStable(a.Families, func(i, j int) bool { return a.Families[i].ID < a.Families[j].ID })
	sort.SliceStable(a.Sources, func(i, j int) bool { return a.Sources[i].ID < a.Sources[j].ID })
	sort.SliceStable(a.Pages, func(i, j int) bool { return a.Pages[i].Path < a.Pages[j].Path })
	a.person = map[string]*Person{}
	a.family = map[string]*Family{}
	a.source = map[string]*Source{}
	for _, p := range a.People {
		if _, dup := a.person[p.ID]; !dup {
			a.person[p.ID] = p
		}
	}
	for _, f := range a.Families {
		if _, dup := a.family[f.ID]; !dup {
			a.family[f.ID] = f
		}
	}
	for _, s := range a.Sources {
		if _, dup := a.source[s.ID]; !dup {
			a.source[s.ID] = s
		}
	}
}

// Person returns the person with the ID or nil.
func (a *Archive) Person(id string) *Person { return a.person[id] }

// Family returns the family with the ID or nil.
func (a *Archive) Family(id string) *Family { return a.family[id] }

// Source returns the source with the ID or nil.
func (a *Archive) Source(id string) *Source { return a.source[id] }

// Child is a child of a person or family with the parent relationship type.
type Child struct {
	ID   string
	Type string
}

// ChildrenOf returns the children of a person, sorted by birth date.
func (a *Archive) ChildrenOf(id string) []Child {
	var out []Child
	for _, p := range a.People {
		for _, pr := range p.Parents {
			if pr.ID == id {
				out = append(out, Child{ID: p.ID, Type: pr.Type})
				break
			}
		}
	}
	a.sortByBirth(out)
	return out
}

func (a *Archive) sortByBirth(cs []Child) {
	key := func(id string) int {
		if p := a.Person(id); p != nil {
			if e := MainEvent(p.Events, "birth"); e != nil {
				return e.ParsedDate().SortKey()
			}
		}
		return 1 << 30
	}
	sort.SliceStable(cs, func(i, j int) bool { return key(cs[i].ID) < key(cs[j].ID) })
}

// FamiliesOf returns the families in which the person is a partner.
func (a *Archive) FamiliesOf(id string) []*Family {
	var out []*Family
	for _, f := range a.Families {
		if Contains(f.Partners, id) {
			out = append(out, f)
		}
	}
	return out
}

// ParentGroup is a set of parents of one relationship type for a child.
type ParentGroup struct {
	Type    string
	Parents []string
}

// ParentGroups groups a person's parents by relationship type (biological first).
func ParentGroups(p *Person) []ParentGroup {
	var out []ParentGroup
	idx := map[string]int{}
	for _, pr := range p.Parents {
		i, ok := idx[pr.Type]
		if !ok {
			i = len(out)
			idx[pr.Type] = i
			out = append(out, ParentGroup{Type: pr.Type})
		}
		out[i].Parents = append(out[i].Parents, pr.ID)
	}
	return out
}

// FamilyFor returns the family whose partners equal the given parent set, or nil.
func (a *Archive) FamilyFor(parents []string) *Family {
	for _, f := range a.Families {
		if sameSet(f.Partners, parents) {
			return f
		}
	}
	return nil
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for _, x := range a {
		if !Contains(b, x) {
			return false
		}
	}
	return true
}

// CoupleKey identifies a set of partners independent of their order.
func CoupleKey(partners []string) string {
	s := append([]string(nil), partners...)
	sort.Strings(s)
	return strings.Join(s, "+")
}

// ImplicitCouples returns one synthetic family of type "unknown" for every pair of persons who are parents of a
// shared child (same relationship type, "" and "biological" counted as one) but have no family file. Pairs whose
// family was withheld from public output are left out, so are pairs with a partner missing from the archive.
func (a *Archive) ImplicitCouples() []*Family {
	known := map[string]bool{}
	for _, f := range a.Families {
		known[CoupleKey(f.Partners)] = true
	}
	var out []*Family
	for _, p := range a.People {
		groups := map[string][]string{}
		var order []string
		for _, pr := range p.Parents {
			t := pr.Type
			if t == "biological" {
				t = ""
			}
			if _, ok := groups[t]; !ok {
				order = append(order, t)
			}
			groups[t] = append(groups[t], pr.ID)
		}
		for _, t := range order {
			g := groups[t]
			if len(g) != 2 || g[0] == g[1] || a.Person(g[0]) == nil || a.Person(g[1]) == nil {
				continue
			}
			k := CoupleKey(g)
			if known[k] || a.WithheldCouples[k] {
				continue
			}
			known[k] = true
			out = append(out, &Family{Partners: []string{g[0], g[1]}, Type: "unknown", Synthetic: true})
		}
	}
	return out
}

// ChildrenOfFamily returns persons whose parent group equals the family's partners.
func (a *Archive) ChildrenOfFamily(f *Family) []Child {
	var out []Child
	for _, p := range a.People {
		for _, g := range ParentGroups(p) {
			if sameSet(g.Parents, f.Partners) {
				out = append(out, Child{ID: p.ID, Type: g.Type})
			}
		}
	}
	a.sortByBirth(out)
	return out
}

// Sibling is a person sharing at least one parent; Half is true if not all parents are shared.
type Sibling struct {
	ID   string
	Half bool
}

// SiblingsOf returns siblings of a person via biological parents.
func (a *Archive) SiblingsOf(p *Person) []Sibling {
	mine := bioParents(p)
	if len(mine) == 0 {
		return nil
	}
	var cs []Child
	half := map[string]bool{}
	for _, q := range a.People {
		if q.ID == p.ID {
			continue
		}
		theirs := bioParents(q)
		shared := 0
		for _, x := range theirs {
			if Contains(mine, x) {
				shared++
			}
		}
		if shared > 0 {
			cs = append(cs, Child{ID: q.ID})
			half[q.ID] = !sameSet(mine, theirs)
		}
	}
	a.sortByBirth(cs)
	out := make([]Sibling, len(cs))
	for i, c := range cs {
		out[i] = Sibling{ID: c.ID, Half: half[c.ID]}
	}
	return out
}

func bioParents(p *Person) []string {
	var out []string
	for _, pr := range p.Parents {
		if pr.Type == "" || pr.Type == "biological" {
			out = append(out, pr.ID)
		}
	}
	return out
}

// RefRe matches text references like [P0016], [F0010], [Q0101] and [Q0101: p. 4].
var RefRe = regexp.MustCompile(`\[([PFQ])(\d{4})(?::\s*([^\]\n]*))?\]`)

// EventStatus returns the explicit status or derives one from the cited sources.
func (a *Archive) EventStatus(e *Event) string {
	if e.Status != "" {
		return e.Status
	}
	if len(e.Sources) == 0 {
		return StatusUnsourced
	}
	for _, c := range e.Citations() {
		if s := a.Source(c.SourceID); s != nil && s.Quality.Source == "original" {
			return StatusConfirmed
		}
	}
	return StatusReported
}
