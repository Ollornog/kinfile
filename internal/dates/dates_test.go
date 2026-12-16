package dates

import "testing"

func TestParseAndFormat(t *testing.T) {
	tests := []struct {
		in       string
		kind     Kind
		de, en   string
		gedcom   string
		shortYr  string
		sortKey  int
		wantYear int
	}{
		{"", Unknown, "", "", "", "", 1 << 30, 0},
		{"1965-03-26", Exact, "26.03.1965", "26 March 1965", "26 MAR 1965", "1965", 19650326, 1965},
		{"1893-01", Exact, "Januar 1893", "January 1893", "JAN 1893", "1893", 18930100, 1893},
		{"1893", Exact, "1893", "1893", "1893", "1893", 18930000, 1893},
		{"1918~", About, "ca. 1918", "about 1918", "ABT 1918", "~1918", 19180000, 1918},
		{"..1945", Before, "vor 1945", "before 1945", "BEF 1945", "<1945", 19450000, 1945},
		{"1945..", After, "nach 1945", "after 1945", "AFT 1945", ">1945", 19450000, 1945},
		{"1918/1919", Or, "1918 oder 1919", "1918 or 1919", "BET 1918 AND 1919", "1918/1919", 19180000, 1918},
		{"1930..1932", Between, "zwischen 1930 und 1932", "between 1930 and 1932", "BET 1930 AND 1932", "1930/1932", 19300000, 1930},
		{"1968-02-29", Exact, "29.02.1968", "29 February 1968", "29 FEB 1968", "1968", 19680229, 1968},
		{"2020~..", After, "nach ca. 2020", "after about 2020", "AFT 2020", ">2020", 20200000, 2020},
		{"..1945~", Before, "vor ca. 1945", "before about 1945", "BEF 1945", "<1945", 19450000, 1945},
		{"1930~..1932", Between, "zwischen ca. 1930 und 1932", "between about 1930 and 1932", "BET 1930 AND 1932", "1930/1932", 19300000, 1930},
		{" 1900 ", Exact, "1900", "1900", "1900", "1900", 19000000, 1900},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			d, err := Parse(tt.in)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.in, err)
			}
			if d.Kind != tt.kind {
				t.Errorf("kind = %v, want %v", d.Kind, tt.kind)
			}
			if got := d.Format("de"); got != tt.de {
				t.Errorf("de = %q, want %q", got, tt.de)
			}
			if got := d.Format("en"); got != tt.en {
				t.Errorf("en = %q, want %q", got, tt.en)
			}
			if got := d.GEDCOM(); got != tt.gedcom {
				t.Errorf("gedcom = %q, want %q", got, tt.gedcom)
			}
			if got := d.ShortYear(); got != tt.shortYr {
				t.Errorf("short = %q, want %q", got, tt.shortYr)
			}
			if got := d.SortKey(); got != tt.sortKey {
				t.Errorf("sort = %d, want %d", got, tt.sortKey)
			}
			if got := d.Year(); got != tt.wantYear {
				t.Errorf("year = %d, want %d", got, tt.wantYear)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{
		"1893-13", "1893-02-30", "1967-02-29", "93", "1893-1-1", "abc", "1918~~", "2020~~..", "~..1945", "1932..1930", "1918/1919/1920",
		"26.03.1965", "1893-00", "1893-01-00", "..", "/1918", "1918-01-01T00:00:00Z",
	} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q): want error", in)
		}
	}
}

func TestSlugYear(t *testing.T) {
	for in, want := range map[string]int{
		"1893-01-01": 1893, "1918~": 1918, "1918/1919": 1918,
		"..1945": 0, "1945..": 0, "1891-05-02..1911-05-18": 0, "2020~..": 0, "": 0,
	} {
		d, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if got := d.SlugYear(); got != want {
			t.Errorf("SlugYear(%q) = %d, want %d", in, got, want)
		}
	}
}
