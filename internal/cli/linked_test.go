package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/kinfile/internal/linked"
)

// The test archive's P0001 links a file and a folder in the neighbouring folder testdata/nachbarordner, the context
// page kontext/orte.md links the same file.
const (
	linkedRel    = "../" + neighbour + "/briefe/brief-vom-onkel.txt" // archive-relative
	linkedMarker = "NACHBARDATEI-INHALT-7Q2"                         // only in that file
	p0001        = "personen/P0001_broemmel-friedrich-wilhelm_1880-1950/index.md"
	orte         = "kontext/orte.md" // a public context page that links the same file
	// The context page also links a transcript in the research folder (copied), the research folder itself (not
	// copied) and an original of a source (never copied); the research page links the transcript too.
	researchRel    = "recherche/abschrift-taufbuch.txt"
	researchMarker = "RECHERCHE-ABSCHRIFT-4M9" // only in that file
	researchPage   = "recherche/tagebuch.md"
	sourceRel      = "quellen/Q0001_1906_geburtsregister-kleinweiler-17/original/scan-seite-1.png"
)

func internalDir(dir string) string { return filepath.Join(dir, "ausgabe", "intern") }

func readFile(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func buildInternal(t *testing.T, dir string) string {
	t.Helper()
	code, out := run(t, "build", dir)
	if code != 0 {
		t.Fatal(out)
	}
	return out
}

func replaceText(t *testing.T, dir, rel, old, new string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(rel))
	b := readFile(t, file)
	if !strings.Contains(b, old) {
		t.Fatalf("%s lacks %q", rel, old)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(b, old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendText(t *testing.T, dir, rel, text string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.WriteFile(file, []byte(readFile(t, file)+text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInternalBuildCopiesLinkedFile(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, filepath.Dir(dir)) // archive and neighbour, outside the window in which fresh files are not trusted
	out := buildInternal(t, dir)
	copyRel := linked.CopyPath(linkedRel)
	if !strings.HasPrefix(copyRel, "linked/") || !strings.HasSuffix(copyRel, "/brief-vom-onkel.txt") {
		t.Fatalf("copy path %q: want linked/<hash>/<original name>", copyRel)
	}
	copyFile := filepath.Join(internalDir(dir), filepath.FromSlash(copyRel))
	orig := readFile(t, filepath.Join(filepath.Dir(dir), neighbour, "briefe", "brief-vom-onkel.txt"))
	if got := readFile(t, copyFile); got != orig {
		t.Fatalf("copy differs from the original: %q", got)
	}
	for _, name := range []string{"P0001.html", "page-kontext-orte.html"} {
		if !strings.Contains(readFile(t, filepath.Join(internalDir(dir), name)), `href="`+copyRel+`"`) {
			t.Errorf("%s does not link the copy %s", name, copyRel)
		}
	}
	page := readFile(t, filepath.Join(internalDir(dir), "P0001.html"))
	if strings.Contains(page, `href="../../../nachbarordner/briefe/brief-vom-onkel.txt"`) {
		t.Error("P0001.html still links the original outside the archive")
	}
	// The folder link is not copied and keeps pointing at the folder next to the archive.
	if !strings.Contains(page, `href="../../../nachbarordner/briefe"`) {
		t.Error("folder link outside the archive should stay as written")
	}
	if !strings.Contains(out, "linked files: 2 copied, 0 unchanged, 0 removed") { // the neighbour file and the transcript
		t.Errorf("build output: %s", out)
	}
	assertSelfContained(t, internalDir(dir), false)
}

// A link inside the archive to a file the edition does not render or copy itself (a transcript in the research
// folder) is copied like a file outside the archive. A link to an original of a source keeps pointing into the
// archive (the originals are provided next to the edition), and a link to the research folder is not copied.
func TestInternalBuildCopiesLinkedFileInsideTheArchive(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, filepath.Dir(dir))
	buildInternal(t, dir)
	copyRel := linked.CopyPath(researchRel)
	if !strings.HasPrefix(copyRel, "linked/") || !strings.HasSuffix(copyRel, "/abschrift-taufbuch.txt") {
		t.Fatalf("copy path %q: want linked/<hash>/<original name>", copyRel)
	}
	orig := readFile(t, filepath.Join(dir, filepath.FromSlash(researchRel)))
	if !strings.Contains(orig, researchMarker) {
		t.Fatalf("%s lacks its marker", researchRel)
	}
	if got := readFile(t, filepath.Join(internalDir(dir), filepath.FromSlash(copyRel))); got != orig {
		t.Fatalf("copy differs from the original: %q", got)
	}
	for _, name := range []string{"page-kontext-orte.html", "page-recherche-tagebuch.html", "P0001.html"} {
		page := readFile(t, filepath.Join(internalDir(dir), name))
		if !strings.Contains(page, `href="`+copyRel+`"`) {
			t.Errorf("%s does not link the copy %s", name, copyRel)
		}
		if strings.Contains(page, `recherche/abschrift-taufbuch.txt"`) || strings.Contains(page, `href="abschrift-taufbuch.txt"`) {
			t.Errorf("%s still links the transcript in the archive", name)
		}
	}
	page := readFile(t, filepath.Join(internalDir(dir), "page-kontext-orte.html"))
	// The source original: linked relatively into the archive as before, no copy.
	if !strings.Contains(page, `href="../../`+sourceRel+`"`) {
		t.Errorf("source link should point into the archive: want href=\"../../%s\"", sourceRel)
	}
	if _, err := os.Stat(filepath.Join(internalDir(dir), filepath.FromSlash(linked.CopyPath(sourceRel)))); err == nil {
		t.Error("an original of a source was copied")
	}
	// The research folder: no copy, no listing, the link points at the folder in the archive.
	if !strings.Contains(page, `href="../../recherche"`) {
		t.Error("folder link into the archive should point at the folder")
	}
	if _, err := os.Stat(filepath.Join(internalDir(dir), filepath.FromSlash(linked.CopyPath("recherche")))); err == nil {
		t.Error("the research folder was copied")
	}
	assertSelfContained(t, internalDir(dir), false)
}

// An unchanged original is not copied again: a copy changed behind kinfile's back (same size) survives the second
// build. A changed original (other mtime) is copied again.
func TestInternalBuildCopiesOnlyChangedLinkedFiles(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, filepath.Dir(dir))
	buildInternal(t, dir)
	copyFile := filepath.Join(internalDir(dir), filepath.FromSlash(linked.CopyPath(linkedRel)))
	orig := readFile(t, copyFile)
	tampered := strings.Repeat("x", len(orig))
	if err := os.WriteFile(copyFile, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	out := buildInternal(t, dir)
	if !strings.Contains(out, "0 copied, 2 unchanged") || readFile(t, copyFile) != tampered {
		t.Errorf("unchanged original was copied again\n%s", out)
	}
	src := filepath.Join(filepath.Dir(dir), filepath.FromSlash(strings.TrimPrefix(linkedRel, "../")))
	when := time.Now().Add(-30 * time.Minute)
	if err := os.Chtimes(src, when, when); err != nil {
		t.Fatal(err)
	}
	out = buildInternal(t, dir)
	if !strings.Contains(out, "1 copied, 1 unchanged") || readFile(t, copyFile) != orig {
		t.Errorf("changed original was not copied again\n%s", out)
	}
}

// Copies no record links any more are removed, and so is anything else in linked/; nothing outside linked/ is kept.
func TestInternalBuildRemovesStaleLinkedCopies(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, filepath.Dir(dir))
	buildInternal(t, dir)
	stray := filepath.Join(internalDir(dir), "linked", "0123456789ab", "alt.txt")
	if err := os.MkdirAll(filepath.Dir(stray), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := buildInternal(t, dir)
	if _, err := os.Stat(filepath.Dir(stray)); err == nil {
		t.Errorf("stale copy kept\n%s", out)
	}
	copyFile := filepath.Join(internalDir(dir), filepath.FromSlash(linked.CopyPath(linkedRel)))
	if _, err := os.Stat(copyFile); err != nil {
		t.Errorf("linked copy removed: %v", err)
	}
	// Without the links (a record and a context page link the neighbour file, the context and the research page the
	// transcript), the copies and the folder go.
	for _, rel := range []string{p0001, orte, researchPage} {
		file := filepath.Join(dir, filepath.FromSlash(rel))
		var keep []string
		for _, line := range strings.Split(readFile(t, file), "\n") {
			if !strings.Contains(line, "brief-vom-onkel.txt") && !strings.Contains(line, "abschrift-taufbuch.txt") {
				keep = append(keep, line)
			}
		}
		if err := os.WriteFile(file, []byte(strings.Join(keep, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out = buildInternal(t, dir)
	if _, err := os.Stat(filepath.Join(internalDir(dir), "linked")); err == nil {
		t.Errorf("linked/ kept without any link\n%s", out)
	}
	if !strings.Contains(out, "2 removed") {
		t.Errorf("build output: %s", out)
	}
}

// Folder links, missing targets and symbolic links outside the archive are notices of kinfile check (never errors)
// and stay as written in the build.
func TestLinksOutsideTheArchiveThatAreNotCopied(t *testing.T) {
	dir := copyTestdata(t)
	nb := filepath.Join(filepath.Dir(dir), neighbour)
	if err := os.Symlink(filepath.Join(nb, "briefe", "brief-vom-onkel.txt"), filepath.Join(nb, "verweis.txt")); err != nil {
		t.Fatal(err)
	}
	appendText(t, dir, p0001, "Verloren: [Brief](../../../nachbarordner/fehlt.txt), "+
		"verknüpft: [Verweis](../../../nachbarordner/verweis.txt).\n")
	code, out := run(t, "check", dir)
	if code != 1 {
		t.Fatalf("exit code %d (the test data has errors of its own)\n%s", code, out)
	}
	report := readFile(t, filepath.Join(dir, "MELDUNGEN.md"))
	for _, want := range []string{
		"- ℹ️ Verweis auf einen Ordner wird nicht in die interne Ausgabe kopiert: ../../../nachbarordner/briefe/",
		"- ℹ️ Verlinkte Datei nicht gefunden, der Verweis bleibt wie geschrieben: ../../../nachbarordner/fehlt.txt",
		"- ℹ️ Verlinkte Datei ist ein symbolischer Link oder keine reguläre Datei und wird nicht kopiert: ../../../nachbarordner/verweis.txt",
	} {
		if !strings.Contains(report, want+"\n") {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(report, "brief-vom-onkel") {
		t.Error("a copied file is no finding")
	}
	ageFiles(t, filepath.Dir(dir))
	buildInternal(t, dir)
	page := readFile(t, filepath.Join(internalDir(dir), "P0001.html"))
	for _, want := range []string{`href="../../../nachbarordner/fehlt.txt"`, `href="../../../nachbarordner/verweis.txt"`} {
		if !strings.Contains(page, want) {
			t.Errorf("P0001.html lacks %s", want)
		}
	}
	if _, err := os.Stat(filepath.Join(internalDir(dir), filepath.FromSlash(linked.CopyPath("../nachbarordner/verweis.txt")))); err == nil {
		t.Error("symbolic link was copied")
	}
}

// The public edition never copies a linked file from outside the archive, also when the internal edition was
// built before; the leak test (TestPublicBuildLeaksNothing) searches for its marker text as well.
func TestPublicBuildCopiesNoLinkedFile(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, filepath.Dir(dir))
	buildInternal(t, dir)
	if code, out := run(t, "build", dir, "--public"); code != 0 {
		t.Fatal(out)
	}
	pub := filepath.Join(dir, "ausgabe", "oeffentlich")
	if _, err := os.Stat(filepath.Join(pub, "linked")); err == nil {
		t.Error("public edition has linked/")
	}
	for _, f := range readTree(t, filepath.Join(dir, "ausgabe")) {
		if !strings.Contains(f.name, "oeffentlich") {
			continue
		}
		if bytes.Contains(f.data, []byte(linkedMarker)) || strings.Contains(f.name, "brief-vom-onkel") ||
			bytes.Contains(f.data, []byte(researchMarker)) || strings.Contains(f.name, "abschrift-taufbuch") {
			t.Errorf("public output %s carries the linked file", f.name)
		}
	}
	for _, c := range [][2]string{{"P0001.html", "Brief vom Onkel"}, {"page-kontext-orte.html", "Brief über den Ort"},
		{"page-kontext-orte.html", "Abschrift aus dem Taufbuch"}} {
		name, text := c[0], c[1]
		page := readFile(t, filepath.Join(pub, name))
		if !strings.Contains(page, `<a href="#" data-withheld="1">`+text+`</a>`) {
			t.Errorf("public %s should keep the link text %q and withhold the target", name, text)
		}
	}
}

// The public GEDCOM withholds the same links as the public HTML (one decision, html.PublicLinks): the link text
// stays, the path goes and "[nicht öffentlich]" marks the place. Paths written as text, absolute paths and file:
// URLs are withheld too; external URLs stay. The internal GEDCOM keeps every text as written.
func TestPublicGedcomWithholdsLinks(t *testing.T) {
	dir := copyTestdata(t)
	appendText(t, dir, p0001, "\nPlain path ../../../geheimordner/plain-path-name.pdf, an ![image](../../../geheimordner/image-name.jpg),\n"+
		"a [local file](file:///somewhere/file-url-name.pdf), an [absolute path](/somewhere/absolute-name.pdf)\n"+
		"and the [project page](https://example.org/project).\n")
	// Plain-text fields: an event note and a source URL.
	replaceText(t, dir, p0001, "    value: Schmied\n", "    value: Schmied\n    note: see ../../../geheimordner/event-note-name.pdf\n")
	replaceText(t, dir, "quellen/Q0001_1906_geburtsregister-kleinweiler-17/index.md", "rights:\n",
		"urls: [\"../../../geheimordner/source-url-name.pdf\", \"https://example.org/register\"]\nrights:\n")
	if code, out := run(t, "build", dir, "--public"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, "gedcom", "--public", dir); code != 0 {
		t.Fatal(out)
	}
	names := []string{"geheimordner", "event-note-name", "source-url-name", "plain-path-name", "image-name", "file-url-name", "absolute-name", "brief-vom-onkel", "nachbarordner", "abschrift-taufbuch", "recherche/"}
	for _, ged := range []string{filepath.Join(dir, "ausgabe", "oeffentlich", "kinfile-public.ged"), filepath.Join(dir, "ausgabe", "kinfile-public.ged")} {
		g := readFile(t, ged)
		for _, want := range []string{"Ein Brief vom Onkel [nicht öffentlich] liegt neben dem Archiv,", "weitere Briefe im Ordner [nicht öffentlich].", "Die Abschrift seiner Taufe [nicht öffentlich] liegt in der Recherche.",
			"Plain path [nicht öffentlich], an image [nicht öffentlich],", "a local file [nicht öffentlich], an absolute path [nicht öffentlich]",
			"[project page](https://example.org/project)"} {
			if !strings.Contains(g, want) {
				t.Errorf("%s lacks %q", ged, want)
			}
		}
		for _, n := range names {
			if strings.Contains(g, n) {
				t.Errorf("%s contains %q", ged, n)
			}
		}
	}
	page := readFile(t, filepath.Join(dir, "ausgabe", "oeffentlich", "P0001.html"))
	for _, n := range names {
		if strings.Contains(page, n) {
			t.Errorf("public P0001.html contains %q", n)
		}
	}
	if !strings.Contains(page, "Plain path [nicht öffentlich],") || !strings.Contains(page, `href="https://example.org/project"`) ||
		!strings.Contains(page, "see [nicht öffentlich]") {
		t.Error("public P0001.html should withhold the plain paths and keep the external link")
	}
	q1 := readFile(t, filepath.Join(dir, "ausgabe", "oeffentlich", "Q0001.html"))
	if strings.Contains(q1, "geheimordner") || !strings.Contains(q1, `href="https://example.org/register"`) {
		t.Error("public Q0001.html should leave out the withheld URL and keep the external one")
	}
	// The internal GEDCOM is unchanged: every text as written.
	if code, out := run(t, "gedcom", dir); code != 0 {
		t.Fatal(out)
	}
	g := readFile(t, filepath.Join(dir, "ausgabe", "kinfile.ged"))
	if !strings.Contains(g, "[Abschrift seiner Taufe](../../recherche/abschrift-taufbuch.txt)") ||
		!strings.Contains(g, "[Brief vom Onkel](../../../nachbarordner/briefe/brief-vom-onkel.txt)") || !strings.Contains(g, "../../../geheimordner/plain-path-name.pdf") {
		t.Error("internal GEDCOM should keep the links as written")
	}
}
