package gedcom

import (
	"strings"
	"testing"

	"github.com/Ollornog/kinfile/internal/config"
	"github.com/Ollornog/kinfile/internal/model"
)

func testArchive() *model.Archive {
	a := &model.Archive{Config: config.Default()}
	a.Config.Title = "Test"
	a.People = []*model.Person{
		{ID: "P0001", Name: model.Name{Given: "Karl", Surname: "Muster", Call: "Kalle"}, Sex: "m", Living: "false",
			Events: []model.Event{
				{Type: "birth", Date: "1900-01-02", Place: "Adorf", Sources: []string{"Q0001: S. 4"}},
				{Type: "occupation", Value: "Bäcker", Date: "1930..1932", Sources: []string{"Q0001"}, Status: "hypothesis"},
				{Type: "death", Date: "..1970", Sources: []string{"Q0001"}},
				{Type: "military", Date: "1918~", Sources: []string{"Q0001"}},
			}},
		{ID: "P0002", Name: model.Name{Given: "Anna", Surname: "Muster", BirthSurname: "Beispiel"}, Sex: "f", Living: "false"},
		{ID: "P0003", Name: model.Name{Given: "Max", Surname: "Muster"}, Sex: "m",
			Parents: []model.ParentRef{{ID: "P0001"}, {ID: "P0002"}}},
		{ID: "P0004", Name: model.Name{Given: "Eva", Surname: "Muster"}, Sex: "f",
			Parents: []model.ParentRef{{ID: "P0001", Type: "adoptive"}, {ID: "P0002", Type: "adoptive"}}},
		{ID: "P0005", Name: model.Name{Given: "Ida", Surname: "Beispiel"}, Sex: "f",
			Parents: []model.ParentRef{{ID: "P0002"}}},
	}
	a.Families = []*model.Family{{ID: "F0001", Partners: []string{"P0001", "P0002"}, Type: "marriage",
		Events: []model.Event{{Type: "marriage", Date: "1925-05-05", Place: "Adorf", Sources: []string{"Q0001"}}}}}
	a.Sources = []*model.Source{{ID: "Q0001", Title: "Kirchenbuch Adorf", Repository: "Bistumsarchiv", CallNumber: "KB 12",
		Citation: "Bistumsarchiv, KB 12", URLs: []string{"https://example.org/kb"},
		Quality: model.Quality{Source: "original", Information: "primary"}, Originals: []string{"sources/Q0001_x/original/scan.jpg"}}}
	a.Index()
	return a
}

func TestWrite(t *testing.T) {
	var b strings.Builder
	err := Write(&b, testArchive(), Options{FilePath: func(rel string) string { return "../" + rel }, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(b.String(), "\r\n", "\n")
	for _, want := range []string{
		"0 HEAD\n1 SOUR KINFILE\n2 VERS test\n",
		"1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n1 CHAR UTF-8\n",
		"0 @P0001@ INDI\n1 NAME Karl /Muster/\n2 GIVN Karl\n2 SURN Muster\n2 NICK Kalle\n1 SEX M\n",
		"1 BIRT\n2 DATE 2 JAN 1900\n2 PLAC Adorf\n2 SOUR @Q0001@\n3 PAGE S. 4\n3 QUAY 3\n",
		"1 OCCU Bäcker\n2 DATE BET 1930 AND 1932\n2 SOUR @Q0001@\n3 QUAY 0\n2 NOTE Status: hypothesis\n",
		"1 DEAT\n2 DATE BEF 1970\n",
		"1 EVEN\n2 TYPE Military\n2 DATE ABT 1918\n",
		"1 NAME Anna /Muster/\n2 GIVN Anna\n2 SURN Muster\n2 TYPE married\n1 NAME Anna /Beispiel/\n2 TYPE birth\n",
		"0 @P0003@ INDI", "1 FAMC @F0001@\n2 PEDI birth\n",
		"0 @P0004@ INDI\n1 NAME Eva /Muster/\n2 GIVN Eva\n2 SURN Muster\n1 SEX F\n1 FAMC @F0001@\n2 PEDI adopted\n",
		"0 @P0005@ INDI\n1 NAME Ida /Beispiel/\n2 GIVN Ida\n2 SURN Beispiel\n1 SEX F\n1 FAMC @FX0001@\n2 PEDI birth\n",
		"0 @F0001@ FAM\n1 HUSB @P0001@\n1 WIFE @P0002@\n1 CHIL @P0003@\n1 CHIL @P0004@\n1 MARR\n2 DATE 5 MAY 1925\n",
		"0 @FX0001@ FAM\n1 WIFE @P0002@\n1 CHIL @P0005@\n",
		"0 @Q0001@ SOUR\n1 TITL Kirchenbuch Adorf\n1 REPO @R1@\n2 CALN KB 12\n",
		"1 NOTE Bistumsarchiv, KB 12\n2 CONT https://example.org/kb\n",
		"1 OBJE\n2 FILE ../sources/Q0001_x/original/scan.jpg\n3 FORM jpg\n",
		"0 @R1@ REPO\n1 NAME Bistumsarchiv\n",
		"0 TRLR\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("GEDCOM lacks:\n%s\n--- got ---\n%s", want, out)
		}
	}
	if !strings.Contains(b.String(), "\r\n") {
		t.Error("lines must end with CRLF")
	}
}

func TestLongLinesUseConc(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Wörter und Sätze ", 40))
	var b strings.Builder
	w := &writer{w: &b}
	w.line(1, "NOTE", long+"\nzweite Zeile")
	out := b.String()
	for _, l := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(l) > 255 {
			t.Errorf("line too long (%d)", len(l))
		}
		if strings.HasSuffix(l, " ") {
			t.Errorf("line ends with a space: %q", l)
		}
	}
	if !strings.Contains(out, "2 CONC ") || !strings.Contains(out, "2 CONT zweite Zeile") {
		t.Errorf("missing CONC/CONT:\n%s", out)
	}
	// Reassemble and compare.
	var re strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		switch {
		case strings.HasPrefix(l, "1 NOTE "):
			re.WriteString(strings.TrimPrefix(l, "1 NOTE "))
		case strings.HasPrefix(l, "2 CONC "):
			re.WriteString(strings.TrimPrefix(l, "2 CONC "))
		case strings.HasPrefix(l, "2 CONT "):
			re.WriteString("\n" + strings.TrimPrefix(l, "2 CONT "))
		}
	}
	if re.String() != long+"\nzweite Zeile" {
		t.Errorf("round trip failed:\n%q", re.String())
	}
}

func TestRedactedPersonHasNoName(t *testing.T) {
	a := testArchive()
	a.People[2] = &model.Person{ID: "P0003", Redacted: "living", Parents: a.People[2].Parents}
	a.Config.Lang = "de"
	a.Index()
	var b strings.Builder
	if err := Write(&b, a, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "0 @P0003@ INDI\r\n1 NAME Lebende Person\r\n1 SEX U\r\n1 FAMC @F0001@") {
		t.Errorf("placeholder not written:\n%s", b.String())
	}
}

// With Options.Link (the public edition's decision), every free text goes through it; without, nothing changes.
func TestWriteLinks(t *testing.T) {
	a := testArchive()
	a.People[0].Body = "A [letter](../../../folder/letter-name.pdf) and [P0002]."
	a.People[0].Events[0].Note = "see ../../../folder/note-name.pdf"
	a.Sources[0].Citation = "[scan](scan-name.jpg)"
	a.Sources[0].URLs = append(a.Sources[0].URLs, "../folder/url-name.pdf")
	a.Sources[0].Body = "![photo](keep.jpg)"
	link := func(base, dest string) (string, bool) {
		if strings.HasPrefix(dest, "https:") {
			return "", false
		}
		if dest == "keep.jpg" {
			return "files/Q0001/keep.jpg", true
		}
		return "", true
	}
	var b strings.Builder
	if err := Write(&b, a, Options{Link: link}); err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(b.String(), "\r\n", "\n")
	for _, want := range []string{"1 NOTE A letter [not public] and [P0002].", "see [not public]", "1 NOTE scan [not public]",
		"2 CONT https://example.org/kb\n", "2 CONT [not public]\n", "1 TEXT ![photo](files/Q0001/keep.jpg)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, n := range []string{"letter-name", "note-name", "scan-name", "url-name"} {
		if strings.Contains(out, n) {
			t.Errorf("output contains %q", n)
		}
	}
	b.Reset()
	if err := Write(&b, a, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"(../../../folder/letter-name.pdf)", "note-name", "(scan-name.jpg)", "url-name", "(keep.jpg)"} {
		if !strings.Contains(b.String(), n) {
			t.Errorf("without Link the text should stay as written: %q missing", n)
		}
	}
}
