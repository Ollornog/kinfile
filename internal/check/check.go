// Package check validates a loaded archive and produces findings.
package check

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/config"
	"github.com/Ollornog/kinfile/internal/dates"
	"github.com/Ollornog/kinfile/internal/i18n"
	"github.com/Ollornog/kinfile/internal/linked"
	"github.com/Ollornog/kinfile/internal/load"
	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/places"
	"github.com/Ollornog/kinfile/internal/redact"
	"github.com/Ollornog/kinfile/internal/seal"
	"github.com/Ollornog/kinfile/internal/slug"
)

// Severity of a finding.
type Severity int

// Severities, most serious first.
const (
	Error Severity = iota
	Evidence
	Notice
)

// Key returns the i18n key suffix of the severity.
func (s Severity) Key() string {
	return [...]string{"error", "evidence", "notice"}[s]
}

// Symbol returns the status symbol of the severity (never rely on color alone).
func (s Severity) Symbol() string {
	return [...]string{"❌", "⚠️", "ℹ️"}[s]
}

// Finding is one result of the check.
type Finding struct {
	Severity Severity
	Code     string
	// Kind is "person", "family", "source" or "other".
	Kind string
	// ID of the record the finding belongs to (may be empty).
	ID string
	// Path is the file, relative to the archive root.
	Path    string
	Message string
}

type checker struct {
	a        *model.Archive
	lang     string
	findings []Finding
	// hash returns the SHA-256 of an archive file (relative path).
	hash func(rel string) (string, error)
}

func (c *checker) add(sev Severity, code, kind, id, file string, args ...any) {
	c.findings = append(c.findings, Finding{Severity: sev, Code: code, Kind: kind, ID: id, Path: file,
		Message: i18n.F(c.lang, "msg."+code, args...)})
}

var idPattern = map[string]*regexp.Regexp{
	"person": regexp.MustCompile(`^P\d{4}$`),
	"family": regexp.MustCompile(`^F\d{4}$`),
	"source": regexp.MustCompile(`^Q\d{4}$`),
}

var idForm = map[string]string{"person": "P0000", "family": "F0000", "source": "Q0000"}

// Run checks a loaded archive and returns findings sorted by severity, kind, ID and path. Every sealed original is
// read and hashed.
func Run(r *load.Result) []Finding {
	return RunWith(r, nil)
}

// RunWith is Run with the checksums of sealed originals taken from h, which may answer unchanged files from its
// cache (see seal.Hasher). A nil h reads every file.
func RunWith(r *load.Result, h *seal.Hasher) []Finding {
	a := r.Archive
	c := &checker{a: a, lang: a.Config.Lang}
	c.hash = func(rel string) (string, error) { return seal.HashFile(filepath.Join(a.Root, filepath.FromSlash(rel))) }
	if h != nil {
		c.hash = h.Hash
	}
	for _, p := range r.Problems {
		kind, id := c.guessKind(p.Path)
		if p.Code == "yaml" {
			c.add(Error, "yaml_invalid", kind, id, p.Path, p.Message)
		} else {
			c.add(Error, "missing_index", kind, id, p.Path, p.Path)
		}
	}
	c.ids()
	if rp := a.Config.RootPerson; rp != "" && a.Person(rp) == nil {
		c.add(Error, "root_person", "other", "", "kinfile.yaml", rp)
	}
	for _, p := range a.People {
		c.person(p)
	}
	for _, f := range a.Families {
		c.family(f)
	}
	for _, s := range a.Sources {
		c.source(s)
	}
	c.textRefs(r)
	c.copiedLinks(r)
	c.forbiddenChars(r)
	c.publicFirstNames()
	c.namesMaps()
	c.placeCoords()
	sortFindings(c.findings)
	return c.findings
}

func (c *checker) guessKind(file string) (string, string) {
	d := c.a.Config.Dirs
	first, rest, _ := strings.Cut(file, "/")
	id := ""
	if base := strings.SplitN(strings.SplitN(rest, "/", 2)[0], "_", 2)[0]; len(base) == 5 {
		id = strings.TrimSuffix(base, ".md")
	}
	switch first {
	case d.People:
		return "person", id
	case d.Families:
		return "family", id
	case d.Sources:
		return "source", id
	}
	return "other", ""
}

func sortFindings(fs []Finding) {
	kindOrder := map[string]int{"person": 0, "family": 1, "source": 2, "other": 3}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.Severity != b.Severity {
			return a.Severity < b.Severity
		}
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Path < b.Path
	})
}

// ids checks presence, form and uniqueness of IDs.
func (c *checker) ids() {
	seen := map[string]string{}
	check := func(kind, id, file string) {
		if id == "" {
			c.add(Error, "missing_id", kind, "", file)
			return
		}
		if !idPattern[kind].MatchString(id) {
			c.add(Error, "bad_id", kind, id, file, id, idForm[kind])
		}
		if other, dup := seen[id]; dup {
			c.add(Error, "duplicate_id", kind, id, file, id, other)
			return
		}
		seen[id] = file
	}
	for _, p := range c.a.People {
		check("person", p.ID, p.Path)
	}
	for _, f := range c.a.Families {
		check("family", f.ID, f.Path)
	}
	for _, s := range c.a.Sources {
		check("source", s.ID, s.Path)
	}
}

func (c *checker) evLabel(e *model.Event) string {
	l := i18n.T(c.lang, "ev."+e.Type)
	if e.Type == "other" && e.Label != "" {
		l = e.Label
	}
	if e.Date != "" {
		l += " " + e.ParsedDate().Format(c.lang)
	}
	return l
}

func (c *checker) value(kind, id, file, field, v string, allowed []string) {
	if v != "" && !model.Contains(allowed, v) {
		c.add(Error, "invalid_value", kind, id, file, v, field, strings.Join(allowed, ", "))
	}
}

func (c *checker) person(p *model.Person) {
	k, id, f := "person", p.ID, p.Path
	c.value(k, id, f, "sex", p.Sex, []string{"m", "f", "u"})
	c.value(k, id, f, "living", p.Living, []string{"true", "false", "unknown"})
	for _, pr := range p.Parents {
		if c.a.Person(pr.ID) == nil {
			c.add(Error, "unknown_ref", k, id, f, pr.ID, "parents")
		}
		c.value(k, id, f, "parents.type", pr.Type, []string{"biological", "social", "adoptive", "foster", "step"})
		c.value(k, id, f, "parents.status", pr.Status, model.Statuses)
		if len(pr.Sources) == 0 {
			name := pr.ID
			if par := c.a.Person(pr.ID); par != nil {
				name = par.DisplayName() + " (" + pr.ID + ")"
			}
			c.add(Evidence, "parent_no_source", k, id, f, name)
		}
		c.citations(k, id, f, pr.Sources, "parents "+pr.ID)
	}
	c.events(k, id, f, p.Events, model.PersonEventTypes)
	c.required(k, id, f, p.Events, "birth")
	if p.IsDeceased() {
		c.required(k, id, f, p.Events, "death")
	}
	// Orphan: no parents, no partners, no children.
	if len(p.Parents) == 0 && len(c.a.FamiliesOf(p.ID)) == 0 && len(c.a.ChildrenOf(p.ID)) == 0 {
		c.add(Notice, "orphan", k, id, f)
	}
	if want := p.ID + "_" + slug.Person(p); path.Base(p.Dir) != want {
		c.add(Notice, "name_mismatch", k, id, f, path.Base(p.Dir), want)
	}
}

func (c *checker) family(fam *model.Family) {
	k, id, f := "family", fam.ID, fam.Path
	c.value(k, id, f, "type", fam.Type, []string{"marriage", "partnership", "unknown"})
	for _, pid := range fam.Partners {
		if c.a.Person(pid) == nil {
			c.add(Error, "unknown_ref", k, id, f, pid, "partners")
		}
	}
	c.events(k, id, f, fam.Events, model.FamilyEventTypes)
	if fam.Type == "marriage" {
		c.required(k, id, f, fam.Events, "marriage")
	}
	base := path.Base(f)
	if base == "index.md" {
		base = path.Base(path.Dir(f))
	} else {
		base = strings.TrimSuffix(base, ".md")
	}
	if want := fam.ID + "_" + slug.Family(fam, c.a); base != want {
		c.add(Notice, "name_mismatch", k, id, f, base, want)
	}
}

func (c *checker) events(kind, id, file string, events []model.Event, allowed []string) {
	for i := range events {
		e := &events[i]
		switch {
		case kind == "person" && model.Contains(model.FamilyEventTypes, e.Type) && e.Type != "other":
			c.add(Error, "family_event_person", kind, id, file, e.Type)
		case !model.Contains(allowed, e.Type):
			c.add(Error, "unknown_event_type", kind, id, file, e.Type)
		}
		if e.Type == "other" && e.Label == "" {
			c.add(Notice, "other_no_label", kind, id, file)
		}
		if _, err := dates.Parse(e.Date); err != nil {
			c.add(Error, "invalid_date", kind, id, file, e.Date, c.evLabelNoDate(e))
		}
		c.value(kind, id, file, "status", e.Status, model.Statuses)
		if len(e.Sources) == 0 {
			c.add(Evidence, "no_source", kind, id, file, c.evLabel(e))
		}
		c.citations(kind, id, file, e.Sources, "sources ("+c.evLabelNoDate(e)+")")
	}
}

func (c *checker) citations(kind, id, file string, sources []string, where string) {
	for _, raw := range sources {
		cit, ok := model.ParseCitation(raw)
		if !ok {
			c.add(Error, "bad_citation", kind, id, file, raw)
			continue
		}
		if c.a.Source(cit.SourceID) == nil {
			c.add(Error, "unknown_ref", kind, id, file, cit.SourceID, where)
		}
	}
}

func (c *checker) evLabelNoDate(e *model.Event) string {
	return i18n.T(c.lang, "ev."+e.Type)
}

// required checks a mandatory event type: present, dated, placed, and conflicts resolved.
func (c *checker) required(kind, id, file string, events []model.Event, typ string) {
	var found []*model.Event
	preferred := 0
	for i := range events {
		if events[i].Type == typ {
			found = append(found, &events[i])
			if events[i].Preferred {
				preferred++
			}
		}
	}
	label := i18n.T(c.lang, "ev."+typ)
	if len(found) == 0 {
		c.add(Evidence, "missing_event", kind, id, file, label)
		return
	}
	main := model.MainEvent(events, typ)
	if main.Date == "" {
		c.add(Evidence, "missing_date", kind, id, file, label)
	}
	if main.Place == "" {
		c.add(Evidence, "missing_place", kind, id, file, label)
	}
	if len(found) > 1 && preferred == 0 {
		c.add(Notice, "conflict", kind, id, file, len(found), label)
	}
	if preferred > 1 {
		c.add(Notice, "multiple_preferred", kind, id, file, preferred, label)
	}
}

func (c *checker) source(s *model.Source) {
	k, id, f := "source", s.ID, s.Path
	c.value(k, id, f, "kind", s.Kind, model.SourceKinds)
	c.value(k, id, f, "quality.source", s.Quality.Source, []string{"original", "derivative", "authored"})
	c.value(k, id, f, "quality.information", s.Quality.Information, []string{"primary", "secondary", "undetermined"})
	if _, err := dates.Parse(s.Date); err != nil {
		c.add(Error, "invalid_date", k, id, f, s.Date, "date")
	}
	for _, pid := range s.People {
		p := c.a.Person(pid)
		if p == nil {
			c.add(Error, "unknown_ref", k, id, f, pid, "people")
			continue
		}
		if !c.citesSource(p, s.ID) {
			c.add(Notice, "not_cited", k, id, f, pid)
		}
	}
	if len(s.Files()) == 0 && len(s.URLs) == 0 {
		c.add(Notice, "source_no_file", k, id, f)
	}
	if want := s.ID + "_" + slug.Source(s, path.Base(s.Dir)); path.Base(s.Dir) != want {
		c.add(Notice, "name_mismatch", k, id, f, path.Base(s.Dir), want)
	}
	c.originals(s)
}

// citesSource reports whether any event of the person, or of a family the person belongs to, cites the source.
func (c *checker) citesSource(p *model.Person, sid string) bool {
	cites := func(events []model.Event) bool {
		for i := range events {
			for _, cit := range events[i].Citations() {
				if cit.SourceID == sid {
					return true
				}
			}
		}
		return false
	}
	if cites(p.Events) {
		return true
	}
	for _, f := range c.a.FamiliesOf(p.ID) {
		if cites(f.Events) {
			return true
		}
	}
	return false
}

// originals compares the original files with SHA256SUMS.
func (c *checker) originals(s *model.Source) {
	k, id, f := "source", s.ID, s.Path
	prefix := path.Join(s.Dir, c.a.Config.OriginalDir)
	sumsPath := filepath.Join(c.a.Root, filepath.FromSlash(prefix), load.SumsFile)
	sums, err := load.ReadSums(sumsPath)
	if errors.Is(err, os.ErrNotExist) {
		if len(s.Originals) > 0 {
			c.add(Notice, "no_sums", k, id, f)
		}
		return
	}
	if err != nil {
		c.add(Error, "bad_sums", k, id, f, err.Error())
		return
	}
	present := map[string]bool{}
	for _, file := range s.Originals {
		name := strings.TrimPrefix(file, prefix+"/")
		present[name] = true
		want, ok := sums[name]
		if !ok {
			c.add(Notice, "unsealed", k, id, f, file)
			continue
		}
		got, err := c.hash(file)
		if err != nil || got != want {
			c.add(Error, "original_modified", k, id, f, file)
		}
	}
	names := make([]string, 0, len(sums))
	for n := range sums {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !present[n] {
			c.add(Error, "original_missing", k, id, f, prefix+"/"+n)
		}
	}
}

// textRefs checks [P…], [F…] and [Q…] references in all Markdown bodies.
func (c *checker) textRefs(r *load.Result) {
	files := make([]string, 0, len(r.Texts))
	for f := range r.Texts {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, file := range files {
		kind, id := c.guessKind(file)
		_, body, ok := load.SplitFrontMatter([]byte(r.Texts[file]))
		offset := 0
		if ok {
			offset = strings.Count(r.Texts[file], "\n") - strings.Count(string(body), "\n")
		}
		for i, line := range strings.Split(string(body), "\n") {
			for _, m := range model.RefRe.FindAllStringSubmatch(line, -1) {
				ref := m[1] + m[2]
				var known bool
				switch m[1] {
				case "P":
					known = c.a.Person(ref) != nil
				case "F":
					known = c.a.Family(ref) != nil
				case "Q":
					known = c.a.Source(ref) != nil
				}
				if !known {
					c.add(Error, "unknown_ref_text", kind, id, file, ref, i+1+offset)
				}
			}
		}
	}
}

// copiedLinks notes links the internal edition would copy (linked.Copied: outside the archive root, or inside it but
// not in the sources or output folder) but cannot: folders, missing targets and symbolic links or other special
// files. They stay as written; never an error, since the neighbouring folders are often not present where the
// archive is checked.
func (c *checker) copiedLinks(r *load.Result) {
	files := make([]string, 0, len(r.Texts))
	for f := range r.Texts {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, file := range files {
		kind, id := c.guessKind(file)
		body := []byte(r.Texts[file])
		if _, b, ok := load.SplitFrontMatter(body); ok {
			body = b
		}
		seen := map[string]bool{}
		for _, dest := range linked.Destinations(body) {
			rel, _, ok := linked.Target(file, dest)
			if !ok || !linked.Copied(rel, c.a.Config.Dirs.Sources, c.a.Config.Dirs.Output) || seen[rel] {
				continue
			}
			seen[rel] = true
			switch state, _ := linked.Stat(c.a.Root, rel); state {
			case linked.Folder:
				c.add(Notice, "linked_folder", kind, id, file, dest)
			case linked.Missing:
				c.add(Notice, "linked_missing", kind, id, file, dest)
			case linked.Special:
				c.add(Notice, "linked_special", kind, id, file, dest)
			}
		}
	}
}

// namesMaps checks that every names map points at a known person or at nobody ("-").
func (c *checker) namesMaps() {
	check := func(kind, id, file string, names map[string]string) {
		words := make([]string, 0, len(names))
		for w := range names {
			words = append(words, w)
		}
		sort.Strings(words)
		for _, w := range words {
			if names[w] != redact.Nobody && c.a.Person(names[w]) == nil {
				c.add(Error, "unknown_ref", kind, id, file, names[w], "names ("+w+")")
			}
		}
	}
	for _, p := range c.a.People {
		check("person", p.ID, p.Path, p.Names)
	}
	for _, f := range c.a.Families {
		check("family", f.ID, f.Path, f.Names)
	}
	for _, s := range c.a.Sources {
		check("source", s.ID, s.Path, s.Names)
	}
	for _, pg := range c.a.Pages {
		check("other", "", pg.Path, pg.Names)
	}
}

// publicFirstNames reports first names of hidden persons that the public edition keeps because a
// visible person has the same name.
func (c *checker) publicFirstNames() {
	for _, m := range redact.Ambiguous(c.a) {
		file := m.Path
		switch m.Kind {
		case "person":
			file = c.a.Person(m.ID).Path
		case "family":
			file = c.a.Family(m.ID).Path
		case "source":
			file = c.a.Source(m.ID).Path
		}
		kind := m.Kind
		if kind == "page" {
			kind = "other"
		}
		c.add(Notice, "first_name_public", kind, m.ID, file, m.Word, strings.Join(m.Hidden, ", "))
	}
}

// forbiddenChars reports characters listed in lint.forbidden_chars.
func (c *checker) forbiddenChars(r *load.Result) {
	forbidden := map[rune]bool{}
	for _, s := range c.a.Config.Lint.ForbiddenChars {
		for _, ch := range s {
			forbidden[ch] = true
		}
	}
	if len(forbidden) == 0 {
		return
	}
	files := make([]string, 0, len(r.Texts))
	for f := range r.Texts {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, file := range files {
		kind, id := c.guessKind(file)
		for i, line := range strings.Split(r.Texts[file], "\n") {
			reported := map[rune]bool{}
			for _, ch := range line {
				if forbidden[ch] && !reported[ch] {
					reported[ch] = true
					c.add(Notice, "forbidden_char", kind, id, file, ch, i+1)
				}
			}
		}
	}
}

// Count returns the number of findings per severity.
func Count(fs []Finding) [3]int {
	var n [3]int
	for _, f := range fs {
		n[f.Severity]++
	}
	return n
}

// HasErrors reports whether any finding is an error.
func HasErrors(fs []Finding) bool { return Count(fs)[Error] > 0 }

// For returns findings that belong to the record with the given ID.
func For(fs []Finding, id string) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.ID == id {
			out = append(out, f)
		}
	}
	return out
}

// placeCoords (only for an archive that keeps a gazetteer) reports every place named in an event that has no coordinates in the gazetteer (places: in
// kinfile.yaml). Such a place is not drawn on the map page, which is no error.
func (c *checker) placeCoords() {
	if len(c.a.Config.Places) == 0 {
		return // no gazetteer: the archive does not use the map
	}
	gaz := places.New(c.a.Config)
	count := map[string]int{}
	add := func(events []model.Event) {
		for _, e := range events {
			if name := strings.TrimSpace(e.Place); name != "" {
				if _, _, ok := gaz.Lookup(name); !ok {
					count[name]++
				}
			}
		}
	}
	for _, p := range c.a.People {
		add(p.Events)
	}
	for _, f := range c.a.Families {
		add(f.Events)
	}
	names := make([]string, 0, len(count))
	for n := range count {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c.add(Notice, "place_no_coords", "other", "", config.FileName, n, count[n])
	}
}
