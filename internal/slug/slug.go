// Package slug computes the folder and file names (<ID>_<slug>) of archive records.
package slug

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Ollornog/kinfile/internal/dates"
	"github.com/Ollornog/kinfile/internal/model"
)

var translit = map[rune]string{
	'ä': "ae", 'ö': "oe", 'ü': "ue", 'ß': "ss", 'Ä': "ae", 'Ö': "oe", 'Ü': "ue", 'ẞ': "ss",
	'æ': "ae", 'Æ': "ae", 'ø': "oe", 'Ø': "oe", 'œ': "oe", 'Œ': "oe", 'å': "aa", 'Å': "aa",
	'ł': "l", 'Ł': "l", 'đ': "d", 'Đ': "d", 'ð': "d", 'þ': "th",
}

// accentBase maps accented Latin letters to their base letter.
var accentBase = func() map[rune]rune {
	m := map[rune]rune{}
	groups := map[rune]string{
		'a': "àáâãāăąǎ", 'c': "çćĉċč", 'd': "ď", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥħ",
		'i': "ìíîïĩīĭįı", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľŀ", 'n': "ñńņňŉ", 'o': "òóôõōŏő",
		'r': "ŕŗř", 's': "śŝşšș", 't': "ţťŧț", 'u': "ùúûũūŭůűų", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	}
	for base, letters := range groups {
		for _, r := range letters {
			m[r] = base
			m[unicode.ToUpper(r)] = unicode.ToUpper(base)
		}
	}
	return m
}()

// Text turns arbitrary text into a slug part: lowercase ASCII words joined by "-".
func Text(s string) string {
	var b strings.Builder
	dash := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		// A base vowel followed by a combining diaeresis (decomposed umlaut) becomes "ae" etc.
		if i+1 < len(rs) && rs[i+1] == '\u0308' && strings.ContainsRune("aouAOU", r) {
			b.WriteRune(unicode.ToLower(r))
			b.WriteByte('e')
			dash = false
			i++
			continue
		}
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if t, ok := translit[r]; ok {
			b.WriteString(t)
			dash = false
			continue
		}
		if base, ok := accentBase[r]; ok {
			r = base
		}
		r = unicode.ToLower(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func orX(s string) string {
	if s == "" {
		return "x"
	}
	return s
}

func year(events []model.Event, typ string) string {
	if e := model.MainEvent(events, typ); e != nil {
		if y := e.ParsedDate().SlugYear(); y > 0 {
			return strconv.Itoa(y)
		}
	}
	return "x"
}

// Person returns the slug of a person: <birthname>-<given>_<birthyear>-<deathyear>.
// Living (or unknown) persons end with "-".
func Person(p *model.Person) string {
	name := Text(p.BirthName() + " " + p.Name.Given)
	life := year(p.Events, "birth") + "-"
	if p.IsDeceased() {
		life += year(p.Events, "death")
	}
	return orX(name) + "_" + life
}

// Family returns the slug of a family: <name1>-<name2>, "x" for an unknown partner.
func Family(f *model.Family, a *model.Archive) string {
	names := make([]string, 0, 2)
	for _, id := range f.Partners {
		n := ""
		if p := a.Person(id); p != nil {
			n = Text(p.BirthName())
		}
		names = append(names, orX(n))
	}
	for len(names) < 2 {
		names = append(names, "x")
	}
	return strings.Join(names, "-")
}

var sourceNameRe = regexp.MustCompile(`^Q\d{4}_(?:\d{4}|x)_(.+)$`)

// Source returns the slug of a source: <year>_<short title>. The short title is taken from the
// current folder name if it already has one, otherwise from the first words of the title.
func Source(s *model.Source, currentBase string) string {
	y := "x"
	d := (&model.Event{Date: s.Date}).ParsedDate()
	switch {
	case d.SlugYear() > 0:
		y = strconv.Itoa(d.SlugYear())
	case d.Kind == dates.Between:
		// A document that spans years (a register 1914..1932) is named after its first year.
		y = strconv.Itoa(d.Year())
	}
	short := ""
	// "new" is the placeholder of `kinfile new source` (Q0001_x_new), not a short title.
	if m := sourceNameRe.FindStringSubmatch(currentBase); m != nil && m[1] != "new" {
		short = Text(m[1])
	}
	if short == "" {
		words := strings.Split(Text(s.Title), "-")
		if len(words) > 5 {
			words = words[:5]
		}
		short = strings.Join(words, "-")
	}
	return y + "_" + orX(short)
}
