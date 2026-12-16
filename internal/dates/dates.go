// Package dates parses the EDTF-like date notation used in kinfile archives
// and formats it for humans (en, de) and for GEDCOM.
//
// Supported forms:
//
//	1893-01-01   exact day
//	1893-01      month
//	1893         year
//	1918~        about 1918
//	..1945       before 1945
//	1945..       after 1945
//	1918/1919    1918 or 1919
//	1930..1932   between 1930 and 1932
//	2020~..      after about 2020 (a range end may carry "~")
//	(empty)      unknown
package dates

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Kind says how a date is qualified.
type Kind int

// Date kinds.
const (
	Unknown Kind = iota
	Exact
	About
	Before
	After
	Or
	Between
)

// Point is a calendar point with optional month and day (0 = not given). Approx marks a range
// end given as "about" (for example 2020~..).
type Point struct {
	Y, M, D int
	Approx  bool
}

// Date is a parsed date. A is the main point; B is the second point for Or and Between.
type Date struct {
	Kind Kind
	A, B Point
	Raw  string
}

// Parse parses a date string. The empty string yields an Unknown date.
func Parse(s string) (Date, error) {
	raw := s
	s = strings.TrimSpace(s)
	d := Date{Raw: raw}
	if s == "" {
		return d, nil
	}
	var err error
	switch {
	case strings.HasPrefix(s, ".."):
		d.Kind = Before
		d.A, err = parseEnd(strings.TrimPrefix(s, ".."))
	case strings.HasSuffix(s, ".."):
		d.Kind = After
		d.A, err = parseEnd(strings.TrimSuffix(s, ".."))
	case strings.Contains(s, ".."):
		d.Kind = Between
		d.A, d.B, err = parsePair(s, "..")
	case strings.Contains(s, "/"):
		d.Kind = Or
		d.A, d.B, err = parsePair(s, "/")
	case strings.HasSuffix(s, "~"):
		d.Kind = About
		d.A, err = parsePoint(strings.TrimSuffix(s, "~"))
	default:
		d.Kind = Exact
		d.A, err = parsePoint(s)
	}
	if err != nil {
		return Date{Raw: raw}, fmt.Errorf("invalid date %q: %w", raw, err)
	}
	return d, nil
}

func parsePair(s, sep string) (Point, Point, error) {
	parts := strings.Split(s, sep)
	if len(parts) != 2 {
		return Point{}, Point{}, fmt.Errorf("expected two parts separated by %q", sep)
	}
	a, err := parseEnd(parts[0])
	if err != nil {
		return a, Point{}, err
	}
	b, err := parseEnd(parts[1])
	if err != nil {
		return a, b, err
	}
	if b.key() < a.key() {
		return a, b, fmt.Errorf("second date is earlier than the first")
	}
	return a, b, nil
}

// parseEnd parses one end of a range, which may be marked approximate with a trailing "~".
func parseEnd(s string) (Point, error) {
	approx := strings.HasSuffix(s, "~")
	p, err := parsePoint(strings.TrimSuffix(s, "~"))
	p.Approx = approx
	return p, err
}

func parsePoint(s string) (Point, error) {
	var p Point
	parts := strings.Split(s, "-")
	if len(parts) > 3 || len(parts[0]) != 4 {
		return p, fmt.Errorf("expected YYYY, YYYY-MM or YYYY-MM-DD")
	}
	nums := make([]int, len(parts))
	for i, part := range parts {
		if (i > 0 && len(part) != 2) || !allDigits(part) {
			return p, fmt.Errorf("expected YYYY, YYYY-MM or YYYY-MM-DD")
		}
		nums[i], _ = strconv.Atoi(part)
	}
	p.Y = nums[0]
	if len(nums) > 1 {
		p.M = nums[1]
		if p.M < 1 || p.M > 12 {
			return p, fmt.Errorf("month %d out of range", p.M)
		}
	}
	if len(nums) > 2 {
		p.D = nums[2]
		t := time.Date(p.Y, time.Month(p.M), p.D, 0, 0, 0, 0, time.UTC)
		if p.D < 1 || t.Day() != p.D {
			return p, fmt.Errorf("day %d does not exist in %04d-%02d", p.D, p.Y, p.M)
		}
	}
	return p, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (p Point) key() int { return p.Y*10000 + p.M*100 + p.D }

// IsZero reports whether the date is unknown.
func (d Date) IsZero() bool { return d.Kind == Unknown }

// Year returns the main year, or 0 if unknown.
func (d Date) Year() int { return d.A.Y }

// SlugYear returns the year to show in a folder name: only for exact, about and either-or dates.
// Open or bounded ranges (before, after, between) give 0, so a name never claims a year that
// is only a limit.
func (d Date) SlugYear() int {
	switch d.Kind {
	case Exact, About, Or:
		return d.A.Y
	}
	return 0
}

// SortKey returns a number usable for chronological sorting; unknown dates sort last.
func (d Date) SortKey() int {
	if d.Kind == Unknown {
		return 1 << 30
	}
	return d.A.key()
}

var monthsDE = []string{"", "Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September",
	"Oktober", "November", "Dezember"}
var monthsEN = []string{"", "January", "February", "March", "April", "May", "June", "July", "August", "September",
	"October", "November", "December"}
var monthsGED = []string{"", "JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

func (p Point) human(lang string) string {
	if p.Approx {
		pre := "about "
		if lang == "de" {
			pre = "ca. "
		}
		q := p
		q.Approx = false
		return pre + q.human(lang)
	}
	switch {
	case p.D > 0 && lang == "de":
		return fmt.Sprintf("%02d.%02d.%04d", p.D, p.M, p.Y)
	case p.D > 0:
		return fmt.Sprintf("%d %s %04d", p.D, monthsEN[p.M], p.Y)
	case p.M > 0 && lang == "de":
		return fmt.Sprintf("%s %04d", monthsDE[p.M], p.Y)
	case p.M > 0:
		return fmt.Sprintf("%s %04d", monthsEN[p.M], p.Y)
	default:
		return fmt.Sprintf("%04d", p.Y)
	}
}

func (p Point) gedcom() string {
	switch {
	case p.D > 0:
		return fmt.Sprintf("%d %s %04d", p.D, monthsGED[p.M], p.Y)
	case p.M > 0:
		return fmt.Sprintf("%s %04d", monthsGED[p.M], p.Y)
	default:
		return fmt.Sprintf("%04d", p.Y)
	}
}

// Format renders the date for humans in the given language ("de" or "en").
func (d Date) Format(lang string) string {
	de := lang == "de"
	a, b := d.A.human(lang), d.B.human(lang)
	switch d.Kind {
	case Exact:
		return a
	case About:
		if de {
			return "ca. " + a
		}
		return "about " + a
	case Before:
		if de {
			return "vor " + a
		}
		return "before " + a
	case After:
		if de {
			return "nach " + a
		}
		return "after " + a
	case Or:
		if de {
			return a + " oder " + b
		}
		return a + " or " + b
	case Between:
		if de {
			return "zwischen " + a + " und " + b
		}
		return "between " + a + " and " + b
	}
	return ""
}

// GEDCOM renders the date as a GEDCOM 5.5.1 date value. "Or" dates become a BET…AND range,
// the closest standard form.
func (d Date) GEDCOM() string {
	switch d.Kind {
	case Exact:
		return d.A.gedcom()
	case About:
		return "ABT " + d.A.gedcom()
	case Before:
		return "BEF " + d.A.gedcom()
	case After:
		return "AFT " + d.A.gedcom()
	case Or, Between:
		return "BET " + d.A.gedcom() + " AND " + d.B.gedcom()
	}
	return ""
}

// ShortYear returns a compact year label for tree boxes: "1918", "~1918", "<1945", ">1945", "1930/1932".
func (d Date) ShortYear() string {
	switch d.Kind {
	case Exact:
		return strconv.Itoa(d.A.Y)
	case About:
		return "~" + strconv.Itoa(d.A.Y)
	case Before:
		return "<" + strconv.Itoa(d.A.Y)
	case After:
		return ">" + strconv.Itoa(d.A.Y)
	case Or, Between:
		if d.A.Y == d.B.Y {
			return strconv.Itoa(d.A.Y)
		}
		return strconv.Itoa(d.A.Y) + "/" + strconv.Itoa(d.B.Y)
	}
	return ""
}
