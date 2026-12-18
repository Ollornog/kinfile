package html

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/redact"
)

// treeArchive: Arno has a child with Xenia (no family file) and is married to Berit; their son has a
// hypothetical father link. Lena and Olaf (both living) share a child without a family file, Rosa and Viktor
// share one whose family is private.
func treeArchive() *model.Archive {
	dead := func(id, given string, parents ...model.ParentRef) *model.Person {
		return &model.Person{ID: id, Name: model.Name{Given: given, Surname: "Invented"}, Living: "false", Parents: parents}
	}
	alive := func(id, given string, parents ...model.ParentRef) *model.Person {
		return &model.Person{ID: id, Name: model.Name{Given: given, Surname: "Invented"}, Living: "true", Parents: parents}
	}
	a := &model.Archive{
		People: []*model.Person{
			dead("P0001", "Arno"), dead("P0002", "Berit"), dead("P0003", "Xenia"),
			dead("P0004", "Carla", model.ParentRef{ID: "P0001"}, model.ParentRef{ID: "P0003", Type: "biological"}),
			dead("P0005", "Felix", model.ParentRef{ID: "P0001", Status: "hypothesis", Note: "Same name in the register"},
				model.ParentRef{ID: "P0002", Status: "confirmed", Note: "not shown"}),
			dead("P0006", "Frieda", model.ParentRef{ID: "P0001"}, model.ParentRef{ID: "P0003"}),
			alive("P0010", "Lena"), alive("P0011", "Olaf"),
			alive("P0012", "Pia", model.ParentRef{ID: "P0010", Status: "hypothesis", Note: "HIDDEN-NOTE"}, model.ParentRef{ID: "P0011"}),
			dead("P0020", "Rosa"), dead("P0021", "Viktor"),
			dead("P0022", "Walter", model.ParentRef{ID: "P0020"}, model.ParentRef{ID: "P0021"}),
			dead("P0023", "Tilo", model.ParentRef{ID: "P0020", Type: "adoptive"}, model.ParentRef{ID: "P0021"}),
		},
		Families: []*model.Family{
			{ID: "F0001", Partners: []string{"P0001", "P0002"}, Type: "marriage"},
			{ID: "F0002", Partners: []string{"P0020", "P0021"}, Type: "partnership", Private: true},
		},
	}
	a.Index()
	return a
}

func implicit(td treeData) []string {
	var out []string
	for _, f := range td.Families {
		if f.Implicit {
			if f.Type != "unknown" || f.ID != "" || f.URL != "" {
				t := "implicit couple " + strings.Join(f.Partners, "+") + " has type " + f.Type + ", id " + f.ID + ", url " + f.URL
				out = append(out, "BAD:"+t)
				continue
			}
			out = append(out, model.CoupleKey(f.Partners))
		}
	}
	return out
}

func TestTreeDataCouplesAndParentLinks(t *testing.T) {
	s := &site{a: treeArchive(), lang: "en"}
	td := s.treeData()
	// Arno+Xenia: two children, one couple; "" and "biological" are one group. Arno+Berit have a family file.
	// Rosa+Viktor have a family file in the internal edition. Tilo's adoptive link is a group of its own.
	if got := strings.Join(implicit(td), " "); got != "P0001+P0003 P0010+P0011" {
		t.Errorf("implicit couples = %q, want P0001+P0003 P0010+P0011", got)
	}
	types := map[string]string{}
	for _, f := range td.Families {
		if !f.Implicit {
			types[f.ID] = f.Type
		}
	}
	if types["F0001"] != "marriage" || types["F0002"] != "partnership" {
		t.Errorf("family types = %v", types)
	}
	felix := td.People["P0005"].Parents
	if len(felix) != 2 || strings.Join(felix[0], "|") != "P0001||hypothesis|Same name in the register" ||
		strings.Join(felix[1], "|") != "P0002||confirmed" {
		t.Errorf("parent links of P0005 = %q", felix)
	}
	if got := td.People["P0004"].Parents; strings.Join(got[0], "|") != "P0001|" {
		t.Errorf("a link without status stays short: %q", got)
	}
	for _, k := range []string{"ftmarriage", "ftpartnership", "ftunknown", "sthypothesis", "implicitcouple"} {
		if td.Text[k] == "" || td.Text[k] == k {
			t.Errorf("tree text %q missing", k)
		}
	}
	if (&site{a: treeArchive(), lang: "de"}).treeData().Text["sthypothesis"] != "Hypothese" {
		t.Error("German tree text for a hypothesis missing")
	}
}

// The public edition must not show a couple the archive keeps private, nor a couple of two hidden persons,
// nor the evidence of a hidden person's parent link.
func TestTreeDataPublicHidesPrivateCouples(t *testing.T) {
	pub := redact.Public(treeArchive())
	s := &site{a: pub, lang: "en"}
	td := s.treeData()
	if got := strings.Join(implicit(td), " "); got != "P0001+P0003" {
		t.Errorf("public implicit couples = %q, want only P0001+P0003", got)
	}
	for _, f := range td.Families {
		if f.ID == "F0002" {
			t.Error("private family in the public tree")
		}
	}
	raw, err := json.Marshal(td)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"HIDDEN-NOTE", "Lena", "Olaf", `"P0020","P0021"`, `"P0021","P0020"`} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("public tree data contains %q", leak)
		}
	}
	if got := td.People["P0012"].Parents; len(got) != 2 || len(got[0]) != 2 {
		t.Errorf("hidden person's parent link keeps its evidence: %q", got)
	}
	if got := td.People["P0005"].Parents[0]; len(got) != 4 || got[2] != "hypothesis" {
		t.Errorf("visible person's hypothesis lost in the public edition: %q", got)
	}
}

// partnerOrder lists, in tree data order, the partners of id.
func partnerOrder(td treeData, id string) string {
	var out []string
	for _, f := range td.Families {
		for k, p := range f.Partners {
			if p == id {
				out = append(out, f.Partners[1-k])
			}
		}
	}
	return strings.Join(out, " ")
}

// The tree places partners in the order of the families, so the families go in the order the couples began:
// by engagement or marriage date, else by the eldest child's birth, couples without any date last. Implicit
// couples take their place among them.
func TestTreeDataFamiliesInCoupleOrder(t *testing.T) {
	born := func(year string) []model.Event { return []model.Event{{Type: "birth", Date: year}} }
	person := func(id, living string, ev []model.Event, parents ...string) *model.Person {
		p := &model.Person{ID: id, Name: model.Name{Given: "Alex", Surname: "Example"}, Living: living, Events: ev}
		for _, pa := range parents {
			p.Parents = append(p.Parents, model.ParentRef{ID: pa})
		}
		return p
	}
	a := &model.Archive{
		People: []*model.Person{
			person("P0001", "false", born("1920")), // the person with many partners
			person("P0002", "false", nil), person("P0003", "false", nil), person("P0004", "false", nil),
			person("P0005", "false", nil), person("P0006", "false", nil),
			person("P0011", "false", born("1960"), "P0001", "P0002"),
			person("P0012", "false", born("1962"), "P0001", "P0003"),
			person("P0013", "false", born("1945"), "P0001", "P0004"),
			person("P0014", "true", born("1941"), "P0001", "P0006"),
		},
		Families: []*model.Family{
			{ID: "F0001", Partners: []string{"P0001", "P0002"}, Type: "partnership"},
			// Married in 1955, the child came in 1962: the marriage date counts, not the child.
			{ID: "F0002", Partners: []string{"P0001", "P0003"}, Type: "marriage",
				Events: []model.Event{{Type: "divorce", Date: "1940"}, {Type: "marriage", Date: "1955"}}},
			{ID: "F0003", Partners: []string{"P0001", "P0005"}, Type: "unknown"},
			{ID: "F0004", Partners: []string{"P0001", "P0006"}, Type: "marriage"},
		},
	}
	a.Index()
	// P0004: implicit couple, child 1945. P0006: only child 1941 (living). P0003: married 1955. P0002: child 1960.
	// P0005: nothing dated.
	if got := partnerOrder((&site{a: a, lang: "en"}).treeData(), "P0001"); got != "P0006 P0004 P0003 P0002 P0005" {
		t.Errorf("internal partner order = %q, want P0006 P0004 P0003 P0002 P0005", got)
	}
	// In the public edition the living child is a placeholder without dates, so that couple has no date and its
	// order gives nothing away.
	if got := partnerOrder((&site{a: redact.Public(a), lang: "en"}).treeData(), "P0001"); got != "P0004 P0003 P0002 P0005 P0006" {
		t.Errorf("public partner order = %q, want P0004 P0003 P0002 P0005 P0006", got)
	}
}
