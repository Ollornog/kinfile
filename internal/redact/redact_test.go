package redact

import (
	"strings"
	"testing"

	"github.com/Ollornog/kinfile/internal/model"
)

func f(b bool) *bool { return &b }

func archive() *model.Archive {
	a := &model.Archive{
		People: []*model.Person{
			{ID: "P0001", Name: model.Name{Given: "Karl", Surname: "Muster"}, Living: "false",
				Events: []model.Event{{Type: "birth", Date: "1900", Sources: []string{"Q0001"}},
					{Type: "residence", Value: "Secret Street 1", Private: true}},
				Body: "Karl married [P0002] Anna Beispiel (born 01.01.1950, also 1950-01-01). <!-- private -->ILLNESS<!-- /private --> Done.",
				Path: "people/P0001_muster-karl_1900-x/index.md", Photos: []string{"people/P0001_x/photos/a.jpg"}},
			{ID: "P0002", Name: model.Name{Given: "Anna", Call: "Anni", Surname: "Muster", BirthSurname: "Beispiel"},
				Living: "true", Events: []model.Event{{Type: "birth", Date: "1950-01-01"}}, Body: "ANNA-TEXT",
				Photos: []string{"people/P0002_x/photos/b.jpg"}},
			{ID: "P0003", Name: model.Name{Given: "Paul", Surname: "Muster"}, Living: "false", Private: true,
				Parents: []model.ParentRef{{ID: "P0001", Note: "PAUL-PARENT-NOTE"}, {ID: "P0002"}}, Body: "PAUL-TEXT"},
			{ID: "P0004", Name: model.Name{Given: "Lena"}, Body: "no living field"},
			{ID: "P0006", Name: model.Name{Given: "Lena", Surname: "Alt"}, Living: "false",
				Body: "Anni visited Annis aunt. Lena Alt wrote. Brother of Karl."},
			{ID: "P0007", Name: model.Name{Given: "Hugo", Surname: "Alt"}, Living: "false",
				Body: "Hugo met Lena and Anna. Annabelle is someone else, and so is anni. Anna-Weg is a street."},
			{ID: "P0008", Name: model.Name{Given: "Otto", Surname: "Alt"}, Living: "false",
				Body: "Otto knew Lena Alt well; Lena Alt's letters survive."},
			{ID: "P0009", Name: model.Name{Given: "Ida", Surname: "Alt"}, Living: "false",
				Body: "Ida wrote to Lena [P0004]. Later Lena [P0006] answered. Anna Muster [P0002] and [P0001] [P0001] stay apart from [P0006]."},
			{ID: "P0010", Name: model.Name{Given: "Ute", Surname: "Alt"}, Living: "false",
				Body: "Ute and Lena [P0006] met. Then Lena came alone."},
			{ID: "P0011", Name: model.Name{Given: "Eva", Surname: "Alt"}, Living: "false", Names: map[string]string{"Lena": "P0004"},
				Body: "Eva and Lena travelled; Lenas car broke. Lena [P0006] stayed."},
			{ID: "P0012", Name: model.Name{Given: "Kai", Surname: "Alt"}, Living: "false", Names: map[string]string{"Lena": "P0006"},
				Body: "Kai and Lena married."},
			{ID: "P0005", Name: model.Name{Given: "Otto", Surname: "Muster"}, Living: "false",
				Parents: []model.ParentRef{{ID: "P0001", Type: "adoptive", Sources: []string{"Q0001"}, Status: "probable",
					Note: "Raised by Anna Beispiel <!-- private -->PARENT-PRIV<!-- /private -->"}}},
		},
		Families: []*model.Family{
			{ID: "F0001", Partners: []string{"P0001", "P0002"}, Type: "marriage",
				Events: []model.Event{{Type: "marriage", Date: "1970-05-05"}}, Body: "Wedding of Anni Muster. <!-- private -->FIGHT<!-- /private -->"},
			{ID: "F0002", Partners: []string{"P0002", "P0004"}, Body: "BOTH-HIDDEN"},
			{ID: "F0003", Partners: []string{"P0001"}, Private: true, Body: "PRIVATE-FAMILY"},
		},
		Sources: []*model.Source{
			{ID: "Q0001", Title: "Register", Rights: model.Rights{Share: f(true)}, Originals: []string{"sources/Q0001_x/original/a.png"}},
			{ID: "Q0002", Title: "LOCKED", Rights: model.Rights{Share: f(false)}, Body: "LOCKED-BODY"},
			{ID: "Q0003", Title: "PRIVATE-SOURCE", Private: true},
			{ID: "Q0004", Title: "Photo", Kind: "photo", People: []string{"P0001", "P0002"}, Originals: []string{"sources/Q0004_x/original/p.jpg"}},
			{ID: "Q0005", Title: "Photo of Karl", Kind: "photo", People: []string{"P0001"}, Originals: []string{"sources/Q0005_x/original/k.jpg"},
				Repository: "Private collection of Anna Beispiel", Author: "Anni Muster", CallNumber: "box of Anna Muster"},
		},
		Pages: []*model.Page{
			{Section: "research", Path: "research/diary.md", Body: "RESEARCH"},
			{Section: "context", Path: "context/a.md", Body: "Places <!-- private -->CTX-PRIV<!-- /private -->"},
			{Section: "context", Path: "context/b.md", Private: true, Body: "CTX-PRIVATE-PAGE"},
		},
	}
	a.Index()
	return a
}

func TestHidden(t *testing.T) {
	tests := []struct {
		p    model.Person
		want string
	}{
		{model.Person{Living: "false"}, ""},
		{model.Person{Living: "true"}, ReasonLiving},
		{model.Person{Living: "unknown"}, ReasonLiving},
		{model.Person{Living: ""}, ReasonLiving},
		{model.Person{Living: "false", Private: true}, ReasonPrivate},
		{model.Person{Living: "true", Private: true}, ReasonPrivate},
	}
	for _, tt := range tests {
		if got := Hidden(&tt.p); got != tt.want {
			t.Errorf("Hidden(living=%q private=%v) = %q, want %q", tt.p.Living, tt.p.Private, got, tt.want)
		}
	}
}

func TestStripPrivate(t *testing.T) {
	tests := map[string]string{
		"a <!-- private -->b<!-- /private --> c":                                    "a  c",
		"a\n<!--private-->\nb\n<!-- /private -->\nc":                                "a\n\nc",
		"a <!-- private -->x<!-- /private --> b <!-- private -->y<!-- /private -->": "a  b ",
		"a <!-- private --> unclosed secret":                                        "a ",
		"nothing private":                                                           "nothing private",
	}
	for in, want := range tests {
		if got := StripPrivate(in); got != want {
			t.Errorf("StripPrivate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPublic(t *testing.T) {
	pub := Public(archive())
	p2 := pub.Person("P0002")
	if p2 == nil || p2.Redacted != ReasonLiving || p2.Name.Given != "" || len(p2.Events) != 0 || p2.Body != "" || len(p2.Photos) != 0 {
		t.Errorf("living person not redacted: %+v", p2)
	}
	if p3 := pub.Person("P0003"); p3.Redacted != ReasonPrivate || len(p3.Parents) != 2 || p3.Body != "" {
		t.Errorf("private person: %+v", p3)
	}
	if p4 := pub.Person("P0004"); p4.Redacted != ReasonLiving {
		t.Errorf("person without living field must be treated as living: %+v", p4)
	}
	if p3 := pub.Person("P0003"); p3.Parents[0].Note != "" {
		t.Errorf("parent note of hidden person kept: %+v", p3.Parents)
	}
	if pr := pub.Person("P0005").Parents[0]; pr.Type != "adoptive" || pr.Status != "probable" || len(pr.Sources) != 1 ||
		strings.Contains(pr.Note, "Anna Beispiel") || strings.Contains(pr.Note, "PARENT-PRIV") || !strings.Contains(pr.Note, "Raised by") {
		t.Errorf("parent evidence: %+v", pr)
	}
	p1 := pub.Person("P0001")
	if len(p1.Events) != 1 || p1.Path != "" {
		t.Errorf("private event or path kept: %+v", p1)
	}
	if strings.Contains(p1.Body, "ILLNESS") || !strings.Contains(p1.Body, "Done.") {
		t.Errorf("private block: %q", p1.Body)
	}
	if strings.Contains(p1.Body, "Anna Beispiel") || !strings.Contains(p1.Body, "[P0002]") {
		t.Errorf("full name of living person not scrubbed: %q", p1.Body)
	}
	fam := pub.Family("F0001")
	if fam == nil || strings.Contains(fam.Body, "FIGHT") || strings.Contains(fam.Body, "Anni Muster") || len(fam.Events) != 0 {
		t.Errorf("family with living partner: %+v", fam)
	}
	if pub.Family("F0002") != nil || !pub.WithheldFamilies["F0002"] {
		t.Error("family of two hidden partners must be withheld")
	}
	if pub.Family("F0003") != nil {
		t.Error("private family kept")
	}
	// Withheld couples are remembered, so they do not come back as implicit couples (tree, parent links).
	if !pub.WithheldCouples["P0002+P0004"] || !pub.WithheldCouples["P0001"] || pub.WithheldCouples["P0001+P0002"] {
		t.Errorf("withheld couples: %v", pub.WithheldCouples)
	}
	if pub.Source("Q0002") != nil || !pub.WithheldSources["Q0002"] || pub.Source("Q0003") != nil {
		t.Error("locked or private source kept")
	}
	if q := pub.Source("Q0004"); q == nil || len(q.Originals) != 0 {
		t.Errorf("photo showing a living person keeps files: %+v", q)
	}
	if q := pub.Source("Q0005"); q == nil || len(q.Originals) != 1 {
		t.Errorf("photo of deceased person lost files: %+v", q)
	} else if strings.Contains(q.Repository+q.Author+q.CallNumber, "Anna") || strings.Contains(q.Author, "Anni") {
		t.Errorf("name of living person kept in source metadata: %q / %q / %q", q.Repository, q.Author, q.CallNumber)
	}
	if strings.Contains(p1.Body, "01.01.1950") || strings.Contains(p1.Body, "1950-01-01") || !strings.Contains(p1.Body, DateMark) {
		t.Errorf("exact date of living person kept in text: %q", p1.Body)
	}
	if len(pub.Pages) != 1 || strings.Contains(pub.Pages[0].Body, "CTX-PRIV") {
		t.Errorf("pages: %+v", pub.Pages)
	}
	// The original archive must stay untouched.
	if a := archive(); a.Person("P0002").Name.Given != "Anna" {
		t.Error("original changed")
	}
}

func TestPublicDoesNotModifyInput(t *testing.T) {
	a := archive()
	_ = Public(a)
	if a.Person("P0002").Body != "ANNA-TEXT" || len(a.Person("P0001").Events) != 2 || !strings.Contains(a.Person("P0001").Body, "ILLNESS") {
		t.Error("Public modified its input")
	}
}

func TestFirstNames(t *testing.T) {
	pub := Public(archive())
	// Anna/Anni name only the living P0002: replaced, also with a genitive s.
	if b := pub.Person("P0006").Body; strings.Contains(b, "Anni") || !strings.Contains(b, "[P0002] visited [P0002] aunt") {
		t.Errorf("call name of hidden person kept: %q", b)
	}
	b := pub.Person("P0007").Body
	if strings.Contains(b, "Anna ") || !strings.Contains(b, "[P0002]") {
		t.Errorf("given name of hidden person kept: %q", b)
	}
	// Whole words only, and case matters.
	if !strings.Contains(b, "Annabelle") || !strings.Contains(b, "anni.") || !strings.Contains(b, "Anna-Weg") {
		t.Errorf("other words touched: %q", b)
	}
	// "Lena" is also the visible P0006: kept, never replaced.
	if !strings.Contains(b, "met Lena") {
		t.Errorf("name shared with a visible person replaced: %q", b)
	}
	// The visible person's own name stays.
	if p := pub.Person("P0006"); p.Name.Given != "Lena" {
		t.Errorf("visible person lost name: %+v", p.Name)
	}
}

func TestAmbiguous(t *testing.T) {
	var got []string
	for _, m := range Ambiguous(archive()) {
		got = append(got, m.Word+"@"+m.ID+"="+strings.Join(m.Hidden, ","))
	}
	// P0007 mentions Lena without referring to the visible Lena: reported. P0006 is Lena herself: not.
	// P0008 writes "Lena Alt" each time, which is the visible Lena: not reported.
	// P0009 writes a reference after each Lena; P0010 does once, but its second Lena is bare: reported.
	// P0011 and P0012 say in their names map whom Lena means.
	want := []string{"Lena@P0007=P0004", "Lena@P0010=P0004"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("Ambiguous = %v, want %v", got, want)
	}
}

func TestNamesNextToReferenceAndNamesMap(t *testing.T) {
	pub := Public(archive())
	if b := pub.Person("P0009").Body; b != "Ida wrote to [P0004]. Later Lena [P0006] answered. [P0002] and [P0001] stay apart from [P0006]." {
		t.Errorf("name before the hidden person's reference: %q", b)
	}
	if b := pub.Person("P0011").Body; b != "Eva and [P0004] travelled; [P0004] car broke. Lena [P0006] stayed." {
		t.Errorf("names map to a hidden person: %q", b)
	}
	if b := pub.Person("P0012").Body; b != "Kai and Lena married." {
		t.Errorf("names map to a visible person: %q", b)
	}
}

func TestNamesMapToNobody(t *testing.T) {
	a := archive()
	a.Person("P0007").Names = map[string]string{"Anna": Nobody}
	pub := Public(a)
	// Nobody keeps the word in this record: "Anna" here is someone outside the archive.
	if b := pub.Person("P0007").Body; !strings.Contains(b, "and Anna.") {
		t.Errorf("name given to nobody replaced: %q", b)
	}
	// Other records still replace it.
	if b := pub.Person("P0006").Body; strings.Contains(b, "Anni") {
		t.Errorf("names map leaked into another record: %q", b)
	}
	// It also settles the shared name: no mention left to report for this record.
	a.Person("P0007").Names = map[string]string{"Lena": Nobody}
	for _, m := range Ambiguous(a) {
		if m.ID == "P0007" {
			t.Errorf("mention given to nobody still reported: %+v", m)
		}
	}
}
