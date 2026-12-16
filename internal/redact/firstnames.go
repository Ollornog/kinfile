package redact

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ollornog/kinfile/internal/model"
)

// Mark replaces a name or date of a hidden person when no single person can be named.
const Mark = "[…]"

// Nobody, as a value in a names map, says that the bare name means nobody in the archive (an
// archivist, a street, a saint): the word stays as written, also in the public edition.
const Nobody = "-"

// nameWords returns the single words a person may be called by in prose: the call name, every
// given name, one-word aliases, and with surnames also the surname and birth surname. Words of
// fewer than three letters, abbreviations ("N.") and lower-case words are left out.
func nameWords(p *model.Person, surnames bool) []string {
	cand := append([]string{p.Name.Call}, strings.Fields(p.Name.Given)...)
	for _, aka := range p.Name.Aka {
		if f := strings.Fields(aka); len(f) == 1 {
			cand = append(cand, f[0])
		}
	}
	if surnames {
		cand = append(cand, strings.Fields(p.Name.Surname)...)
		cand = append(cand, strings.Fields(p.Name.BirthSurname)...)
	}
	var out []string
	for _, w := range uniq(cand) {
		if isNameWord(w) && !model.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func isNameWord(w string) bool {
	if utf8.RuneCountInString(w) < 3 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(w)
	if !unicode.IsUpper(first) {
		return false
	}
	for _, r := range w {
		if !unicode.IsLetter(r) && r != '-' && r != '\'' && r != '’' {
			return false
		}
	}
	return true
}

// firstNameIndex sorts the first names of hidden persons into words that can be replaced safely
// and words that also name a visible person (by first name or surname).
type firstNameIndex struct {
	// safe maps a word to its replacement: "[P0002]" if one hidden person has it, Mark if several.
	safe map[string]string
	// ambiguous maps a word to the hidden persons that have it.
	ambiguous map[string][]string
	// visible maps an ambiguous word to the visible persons that have it.
	visible map[string][]string
	// words holds the name words (with surnames) of each visible person.
	words map[string][]string
}

func newFirstNameIndex(a *model.Archive, hidden map[string]string) *firstNameIndex {
	owners := map[string][]string{}
	visible := map[string][]string{}
	for _, p := range a.People {
		if _, h := hidden[p.ID]; h {
			for _, w := range nameWords(p, false) {
				owners[w] = append(owners[w], p.ID)
			}
		} else {
			for _, w := range nameWords(p, true) {
				visible[w] = append(visible[w], p.ID)
			}
		}
	}
	ix := &firstNameIndex{safe: map[string]string{}, ambiguous: map[string][]string{}, visible: map[string][]string{},
		words: map[string][]string{}}
	for _, p := range a.People {
		if _, h := hidden[p.ID]; !h {
			ix.words[p.ID] = nameWords(p, true)
		}
	}
	for w, ids := range owners {
		switch {
		case len(visible[w]) > 0:
			ix.ambiguous[w] = ids
			ix.visible[w] = visible[w]
		case len(ids) == 1:
			ix.safe[w] = "[" + ids[0] + "]"
		default:
			ix.safe[w] = Mark
		}
	}
	return ix
}

// wordRe matches a name word as a whole word, also with a genitive s ("Brittas", "Jim's"). A
// hyphen binds: "Klaus" does not match inside "Klaus-Dieter" or "Martin-Luther-Straße".
// Case matters: names are capitalised, ordinary words in English prose are not.
func wordRe(w string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\p{L}\p{N}-])` + regexp.QuoteMeta(w) + `(?:s|'s|’s)?($|[^\p{L}\p{N}-])`)
}

// scrubber replaces the safe words, except those a record's names map gives to Nobody. Run it after
// the full-name scrubber, so "Anna Muster" becomes one reference and not two.
func (ix *firstNameIndex) scrubber() func(names map[string]string) func(string) string {
	words := make([]string, 0, len(ix.safe))
	for w := range ix.safe {
		words = append(words, w)
	}
	// Longest first: "Annemarie" before "Anne".
	sort.Slice(words, func(i, j int) bool {
		if len(words[i]) != len(words[j]) {
			return len(words[i]) > len(words[j])
		}
		return words[i] < words[j]
	})
	res := make([]*regexp.Regexp, len(words))
	repls := make([]string, len(words))
	for i, w := range words {
		res[i] = wordRe(w)
		repls[i] = "${1}" + ix.safe[w] + "${2}"
	}
	return func(names map[string]string) func(string) string {
		return func(s string) string {
			for i, re := range res {
				if names[words[i]] == Nobody {
					continue
				}
				// Two passes: neighbouring mentions share the character between them.
				for k := 0; k < 2; k++ {
					s = re.ReplaceAllString(s, repls[i])
				}
			}
			return s
		}
	}
}

// refScrubber removes a hidden person's first name written right before that person's own
// reference: "Helga [P0071]" becomes "[P0071]", which the site renders as a placeholder.
func refScrubber(a *model.Archive, hidden map[string]string) func(string) string {
	var res []*regexp.Regexp
	for _, p := range a.People {
		if _, h := hidden[p.ID]; !h {
			continue
		}
		for _, w := range nameWords(p, false) {
			res = append(res, regexp.MustCompile(`(^|[^\p{L}\p{N}-])`+regexp.QuoteMeta(w)+
				`(?:s|'s|’s)?[ \t]*(\[`+p.ID+`\])`))
		}
	}
	return func(s string) string {
		for _, re := range res {
			s = re.ReplaceAllString(s, "${1}${2}")
		}
		return collapseRefs(s)
	}
}

var refPair = regexp.MustCompile(`\[(P\d{4})\][ \t]*\[(P\d{4})\]`)

// collapseRefs joins a reference repeated right after itself: replacing "Helga Schenk" in
// "Helga Schenk [P0071]" leaves "[P0071] [P0071]".
func collapseRefs(s string) string {
	for {
		changed := false
		s = refPair.ReplaceAllStringFunc(s, func(m string) string {
			sm := refPair.FindStringSubmatch(m)
			if sm[1] == sm[2] {
				changed = true
				return "[" + sm[1] + "]"
			}
			return m
		})
		if !changed {
			return s
		}
	}
}

// mapScrubber applies a record's names map: a bare name that the map gives to a hidden person
// becomes that person's reference.
func mapScrubber(names map[string]string, hidden map[string]string) func(string) string {
	var res []*regexp.Regexp
	var repls []string
	words := make([]string, 0, len(names))
	for w := range names {
		words = append(words, w)
	}
	sort.Strings(words)
	for _, w := range words {
		id := names[w]
		if _, h := hidden[id]; !h || strings.TrimSpace(w) == "" {
			continue
		}
		res = append(res, wordRe(w))
		repls = append(repls, "${1}["+id+"]${2}")
	}
	return func(s string) string {
		for i, re := range res {
			for k := 0; k < 2; k++ {
				s = replaceUnreferenced(re, s, repls[i])
			}
		}
		return s
	}
}

// replaceUnreferenced replaces the matches of re, except those followed by a person reference:
// in "Helga [P0048]" the reference already says whom the name means.
func replaceUnreferenced(re *regexp.Regexp, s, repl string) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		// m[4] is the start of the trailing boundary group: the name (with any genitive s) ends there.
		if refAfter.MatchString(s[m[4]:]) {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.Write(re.ExpandString(nil, repl, s, m))
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// Mention is a word in the public edition that names a hidden person but was kept, because a
// visible person has the same name.
type Mention struct {
	Word   string
	Hidden []string // hidden persons with this word
	Kind   string   // person, family, source or page
	ID     string   // record ID, empty for pages
	Path   string   // page path, empty for records
}

// Ambiguous lists the first names of hidden persons that stay in the public edition because a
// visible person has the same name. Each mention is judged on its own; it counts as resolved if
//   - the record's names map says whom the name means,
//   - a reference follows it ("Klaus [P0049]"),
//   - it stands next to another name of the visible namesake ("Julius Alexander", "Klaus Brunthaler"),
//   - or the record is the visible namesake's own.
func Ambiguous(a *model.Archive) []Mention {
	hidden := map[string]string{}
	for _, p := range a.People {
		if r := Hidden(p); r != "" {
			hidden[p.ID] = r
		}
	}
	ix := newFirstNameIndex(a, hidden)
	if len(ix.ambiguous) == 0 {
		return nil
	}
	words := make([]string, 0, len(ix.ambiguous))
	for w := range ix.ambiguous {
		words = append(words, w)
	}
	sort.Strings(words)
	pub := Public(a)
	var out []Mention
	scan := func(kind, id, path string, names map[string]string, texts ...string) {
		all := strings.Join(texts, "\n")
		for _, w := range words {
			if _, ok := names[w]; ok || model.Contains(ix.visible[w], id) {
				continue
			}
			if ix.unresolved(all, w) {
				out = append(out, Mention{Word: w, Hidden: ix.ambiguous[w], Kind: kind, ID: id, Path: path})
			}
		}
	}
	for _, p := range pub.People {
		if p.Redacted != "" {
			continue
		}
		texts := []string{p.Body}
		for _, e := range p.Events {
			texts = append(texts, e.Note, e.Value)
		}
		for _, pr := range p.Parents {
			texts = append(texts, pr.Note)
		}
		scan("person", p.ID, "", p.Names, texts...)
	}
	for _, f := range pub.Families {
		texts := []string{f.Body}
		for _, e := range f.Events {
			texts = append(texts, e.Note, e.Value)
		}
		scan("family", f.ID, "", f.Names, texts...)
	}
	for _, s := range pub.Sources {
		scan("source", s.ID, "", s.Names, s.Body, s.Title, s.Citation, s.Author, s.Repository, s.CallNumber, s.Rights.Note)
	}
	for _, pg := range pub.Pages {
		scan("page", "", pg.Path, pg.Names, pg.Body, pg.Title)
	}
	return out
}

var refAfter = regexp.MustCompile(`^(?:s|'s|’s)?[ \t]*\[(P\d{4})\]`)

// unresolved reports whether s mentions w at least once without a following reference and not
// next to another name of a visible person called w.
func (ix *firstNameIndex) unresolved(s, w string) bool {
	for _, loc := range wordRe(w).FindAllStringIndex(s, -1) {
		start := loc[0] + strings.Index(s[loc[0]:loc[1]], w)
		end := start + len(w)
		if refAfter.MatchString(s[end:]) {
			continue
		}
		if !ix.besideNamesake(s, w, start, end) {
			return true
		}
	}
	return false
}

var (
	lastWord  = regexp.MustCompile(`([\p{L}'’-]+)[ \t]+$`)
	firstWord = regexp.MustCompile(`^(?:s|'s|’s)?[ \t]+([\p{L}'’-]+)`)
)

// besideNamesake reports whether the mention s[start:end] of w stands next to another name word
// of a visible person called w, so that it plainly means that person.
func (ix *firstNameIndex) besideNamesake(s, w string, start, end int) bool {
	var before, after string
	if m := lastWord.FindStringSubmatch(s[:start]); m != nil {
		before = m[1]
	}
	if m := firstWord.FindStringSubmatch(s[end:]); m != nil {
		after = m[1]
	}
	for _, v := range ix.visible[w] {
		for _, o := range ix.words[v] {
			if o != w && (o == before || o == after || o+"s" == after || o+"'s" == after || o+"’s" == after) {
				return true
			}
		}
	}
	return false
}
