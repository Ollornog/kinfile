package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/kinfile/internal/fsio"
	"github.com/Ollornog/kinfile/internal/version"
)

var update = flag.Bool("update", false, "rewrite golden files")

// neighbour is the folder next to the test archive that holds a file linked from a record (outside the archive).
const neighbour = "nachbarordner"

// copyTestdata copies testdata/archive and the neighbouring folder into a temporary folder (commands write into
// the archive) and returns the archive's copy.
func copyTestdata(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "testdata", neighbour), filepath.Join(tmp, neighbour))
	dst := filepath.Join(tmp, "archive")
	copyTree(t, filepath.Join("..", "..", "testdata", "archive"), dst)
	return dst
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String() + errb.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("..", "..", "testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from golden file (run go test ./internal/cli -update after checking the change)\n--- got ---\n%s", name, got)
	}
}

func TestGoldenCheckReport(t *testing.T) {
	dir := copyTestdata(t)
	code, out := run(t, "check", dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1 (test data contains one error)\n%s", code, out)
	}
	report, err := os.ReadFile(filepath.Join(dir, "MELDUNGEN.md"))
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "MELDUNGEN.md", string(report))
}

func TestGoldenGedcom(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "gedcom", dir); code != 0 {
		t.Fatal(out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "ausgabe", "kinfile.ged"))
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "kinfile.ged", string(b))
}

// secrets are strings from the test data that must never appear in public output: names, birth
// dates and texts of living and private persons, private blocks, locked and private sources,
// research pages and private context pages.
var secrets = []string{
	// P0006 Hannelore Morgenroth (living)
	"Hannelore", "Morgenroth", "Hanne", "1945-06-14", "14.06.1945", "14 JUN 1945", "TEXT-DER-LEBENDEN", "LIVINGJOB", "Bibliothekarin",
	// P0007 Jasper (living) and his photo
	"Jasper", "1968-02-29", "29.02.1968", "29 FEB 1968", "JASPERTEXT-QWE", "jasper-portrait",
	// P0008 Wiebke Sturmfels (private)
	"Wiebke", "Sturmfels", "PRIVATTEXT-WIEBKE", "Ferndorf",
	// places that only occur in events of hidden persons (they have coordinates, so a leak would draw them on the map)
	// (Lindenau is left out: the prose of F0003 names it and prose is not the map's business)
	"Hafenstadt",
	// P0011 Mareike Ostendorf (living) and the family of two living partners
	"Mareike", "Ostendorf", "1970-11-11", "11.11.1970", "PAARTEXT-LEBENDE",
	// private blocks and events
	"GEHEIMDIAGNOSE-XYZ", "FAMILIENKONFLIKT-ABC", "Pflegeheim", "Sonnenhang",
	// locked source (rights.share: false) and private source
	"GESPERRTE-QUELLE-TITEL", "GESPERRTER-QUELLENTEXT-TURNFOTO", "Nur zur privaten Nutzung", "turnfoto",
	"PRIVATQUELLE-TITEL", "PRIVATQUELLE-INHALT", "example.org/private",
	// photo source that shows a living person
	"verlobung.png",
	// research and private context pages
	"RECHERCHE-INTERN", "Recherchetagebuch", "KONTEXT-PRIVATBLOCK", "KONTEXT-GEHEIMSEITE",
	// folder names (contain names and years)
	"morgenroth-hannelore", "broemmel-jasper",
	// content of a file outside the archive that a visible record links (only the internal edition copies it)
	"NACHBARDATEI-INHALT-7Q2",
	// folder and file name of that link: withheld in HTML and GEDCOM, so they appear nowhere
	"nachbarordner", "brief-vom-onkel",
	// file name and content of a file in the research folder that a public context page links (only the internal
	// edition copies it; the research folder is internal only)
	"abschrift-taufbuch", "RECHERCHE-ABSCHRIFT-4M9",
}

type outFile struct {
	name string
	data []byte
}

func readTree(t *testing.T, root string) []outFile {
	t.Helper()
	var out []outFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, outFile{rel, b})
		if strings.HasSuffix(p, ".zip") {
			zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if err != nil {
				return err
			}
			for _, f := range zr.File {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				data, _ := io.ReadAll(rc)
				rc.Close()
				out = append(out, outFile{rel + "!" + f.Name, data})
				out = append(out, outFile{rel + "!name", []byte(f.Name)})
			}
		}
		out = append(out, outFile{rel + "!name", []byte(rel)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPublicBuildLeaksNothing(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, dir) // so the checksum cache (it lists folder names) is filled and could leak
	if code, out := run(t, "build", dir, "--public"); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, "gedcom", "--public", dir); code != 0 {
		t.Fatal(out)
	}
	pubDir := filepath.Join(dir, "ausgabe", "oeffentlich")
	files := readTree(t, filepath.Join(dir, "ausgabe"))
	if len(files) < 20 {
		t.Fatalf("too few output files: %d", len(files))
	}
	sawZip, sawJSON := false, false
	for _, f := range files {
		if strings.Contains(f.name, "oeffentlich.zip!") {
			sawZip = true
		}
		if strings.Contains(f.name, ".kinfile-hashcache") {
			t.Errorf("checksum cache in the output: %s", f.name)
		}
		if bytes.Contains(f.data, []byte(`id="kf-data"`)) {
			sawJSON = true
		}
		for _, s := range secrets {
			if bytes.Contains(bytes.ToLower(f.data), bytes.ToLower([]byte(s))) {
				t.Errorf("public output %s contains %q", f.name, s)
			}
		}
	}
	if !sawZip || !sawJSON {
		t.Errorf("zip content checked: %v, embedded JSON checked: %v", sawZip, sawJSON)
	}
	// Placeholders must be there instead.
	idx, _ := os.ReadFile(filepath.Join(pubDir, "index.html"))
	if !bytes.Contains(idx, []byte("Lebende Person")) || !bytes.Contains(idx, []byte("Private Person")) {
		t.Error("placeholders missing in tree data")
	}
	// No record page for hidden persons, none for withheld sources and families.
	for _, name := range []string{"P0006.html", "P0007.html", "P0008.html", "P0011.html", "Q0004.html", "Q0006.html", "F0004.html", "findings.html"} {
		if _, err := os.Stat(filepath.Join(pubDir, name)); err == nil {
			t.Errorf("public output has %s", name)
		}
	}
	p5, _ := os.ReadFile(filepath.Join(pubDir, "P0005.html"))
	if !bytes.Contains(p5, []byte("Lebende Person")) || !bytes.Contains(p5, []byte("Klaus")) {
		t.Error("P0005 page should name Klaus and show placeholders for living relatives")
	}
	p1, _ := os.ReadFile(filepath.Join(pubDir, "P0001.html"))
	if !bytes.Contains(p1, []byte("nicht öffentliche Quelle")) {
		t.Error("reference to locked source should read 'nicht öffentliche Quelle'")
	}
	assertSelfContained(t, pubDir, true)
}

// The leak test must not pass vacuously: the internal build does contain the secrets.
func TestInternalBuildContainsEverything(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "build", dir); code != 0 {
		t.Fatal(out)
	}
	files := readTree(t, filepath.Join(dir, "ausgabe", "intern"))
	var all []byte
	for _, f := range files {
		all = append(all, f.data...)
	}
	for _, s := range []string{"Hannelore", "Jasper", "Wiebke", "Mareike", "GEHEIMDIAGNOSE-XYZ", "FAMILIENKONFLIKT-ABC",
		"GESPERRTER-QUELLENTEXT-TURNFOTO", "PRIVATQUELLE-INHALT", "RECHERCHE-INTERN", "KONTEXT-GEHEIMSEITE", "turnfoto", "jasper-portrait",
		"NACHBARDATEI-INHALT-7Q2", "abschrift-taufbuch", "RECHERCHE-ABSCHRIFT-4M9"} {
		if !bytes.Contains(all, []byte(s)) {
			t.Errorf("internal output lacks %q", s)
		}
	}
	assertSelfContained(t, filepath.Join(dir, "ausgabe", "intern"), false)
}

var refRe = regexp.MustCompile(`(?:href|src)="([^"]*)"`)
var forbiddenRe = regexp.MustCompile(`(?i)(<script[^>]+src="https?:|<link[^>]+href="https?:|<img[^>]+src="https?:|url\(\s*['"]?https?:|@import|fetch\(|XMLHttpRequest)`)

// assertSelfContained checks that every relative link resolves to an existing file and that
// nothing is loaded from third parties. Public builds must not link outside their folder.
func assertSelfContained(t *testing.T, dir string, public bool) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := filepath.Ext(p)
		if ext != ".html" && ext != ".css" && ext != ".js" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if m := forbiddenRe.Find(b); m != nil {
			t.Errorf("%s loads external or dynamic content: %s", p, m)
		}
		for _, m := range refRe.FindAllSubmatch(b, -1) {
			ref := string(m[1])
			if ref == "" || ref == "#" || strings.HasPrefix(ref, "#") || regexp.MustCompile(`^[a-z]+:`).MatchString(ref) {
				continue
			}
			ref, _, _ = strings.Cut(ref, "#")
			un, err := url.PathUnescape(ref)
			if err != nil {
				t.Errorf("%s: bad link %q", p, ref)
				continue
			}
			target := filepath.Clean(filepath.Join(filepath.Dir(p), filepath.FromSlash(un)))
			if public && !strings.HasPrefix(target, dir+string(filepath.Separator)) {
				t.Errorf("%s links outside the public folder: %s", p, ref)
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: broken link %s", filepath.Base(p), ref)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBuildRefusesForeignFolder(t *testing.T) {
	dir := copyTestdata(t)
	out := filepath.Join(dir, "ausgabe", "intern")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "important.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := run(t, "build", dir); code == 0 {
		t.Error("build cleared a folder it did not create")
	}
	if _, err := os.Stat(filepath.Join(out, "important.txt")); err != nil {
		t.Error("foreign file deleted")
	}
}

func TestSeal(t *testing.T) {
	dir := copyTestdata(t)
	q3 := filepath.Join(dir, "quellen", "Q0003_1950_stammbuch-broemmel", "original")
	q1 := filepath.Join(dir, "quellen", "Q0001_1906_geburtsregister-kleinweiler-17", "original")
	// New file: sealed.
	code, out := run(t, "seal", dir)
	if code != 0 || !strings.Contains(out, "added Q0003") {
		t.Fatalf("seal: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(q3, "SHA256SUMS")); err != nil {
		t.Fatal("SHA256SUMS not written")
	}
	// Changed file: reported, not re-sealed, check reports an error.
	before, _ := os.ReadFile(filepath.Join(q1, "SHA256SUMS"))
	if err := os.WriteFile(filepath.Join(q1, "scan-seite-1.png"), []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = run(t, "seal", dir)
	if code != 1 || !strings.Contains(out, "changed Q0001") {
		t.Errorf("seal with changed original: %d %s", code, out)
	}
	after, _ := os.ReadFile(filepath.Join(q1, "SHA256SUMS"))
	if !bytes.Equal(before, after) {
		t.Error("changed original was re-sealed without --force")
	}
	run(t, "check", dir)
	report, _ := os.ReadFile(filepath.Join(dir, "MELDUNGEN.md"))
	if !strings.Contains(string(report), "Original seit dem Versiegeln verändert") {
		t.Error("check does not report the changed original")
	}
	// --force re-seals.
	if code, out := run(t, "seal", dir, "--force"); code != 0 || !strings.Contains(out, "resealed") {
		t.Errorf("seal --force: %d %s", code, out)
	}
	if code, out := run(t, "seal", dir); code != 0 || !strings.Contains(out, "nothing changed") {
		t.Errorf("seal after force: %d %s", code, out)
	}
}

// ageFiles dates every file of the archive an hour back, outside the window in which the checksum cache distrusts
// fresh files.
func ageFiles(t *testing.T, dir string) {
	t.Helper()
	when := time.Now().Add(-time.Hour)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.Chtimes(p, when, when)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestChecksumCacheAndFull(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, dir)
	const modified = "Original seit dem Versiegeln verändert"
	report := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "MELDUNGEN.md"))
		return string(b)
	}
	if _, out := run(t, "seal", dir); !strings.Contains(out, "added Q0003") || strings.Contains(out, "unchanged by size") {
		t.Fatalf("first seal: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".kinfile-hashcache.json")); err != nil {
		t.Fatal("seal wrote no checksum cache")
	}
	_, out := run(t, "check", dir)
	if !strings.Contains(out, "checksums: 0 original(s) read") || !strings.Contains(out, "kinfile check --full reads all") {
		t.Errorf("check after seal read originals again: %s", out)
	}

	// Same size, same mtime, other content: the fast path does not see it, --full does.
	scan := filepath.Join(dir, "quellen", "Q0001_1906_geburtsregister-kleinweiler-17", "original", "scan-seite-1.png")
	fi, err := os.Stat(scan)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(scan)
	b[0] ^= 0xff
	if err := os.WriteFile(scan, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(scan, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	run(t, "check", dir)
	if strings.Contains(report(), modified) {
		t.Error("fast check read a file whose size and mtime are unchanged")
	}
	if code, out := run(t, "seal", dir); code != 0 || !strings.Contains(out, "nothing changed") {
		t.Errorf("fast seal: %d %s", code, out)
	}
	if code, out := run(t, "seal", dir, "--full"); code != 1 || !strings.Contains(out, "changed Q0001") {
		t.Errorf("seal --full does not see the changed original: %d %s", code, out)
	}
	if _, out := run(t, "check", "--full", dir); !strings.Contains(report(), modified) || strings.Contains(out, "unchanged by size") {
		t.Errorf("check --full does not see the changed original: %s", out)
	}
	// The full run refreshed the cache, so the fast check keeps reporting the change.
	run(t, "check", dir)
	if !strings.Contains(report(), modified) {
		t.Error("fast check after check --full forgot the changed original")
	}
}

func TestFixNames(t *testing.T) {
	dir := copyTestdata(t)
	code, out := run(t, "fix-names", "--dry-run", dir)
	if code != 0 || !strings.Contains(out, "would rename personen/P0004_zinnober-gertrud_1910-1999 -> personen/P0004_zinnober-gertrud_1910-1990") {
		t.Fatalf("dry run: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "personen", "P0004_zinnober-gertrud_1910-1999")); err != nil {
		t.Fatal("dry run renamed")
	}
	if code, out := run(t, "fix-names", dir); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(dir, "personen", "P0004_zinnober-gertrud_1910-1990", "index.md")); err != nil {
		t.Fatal("not renamed")
	}
	if _, out := run(t, "fix-names", dir); !strings.Contains(out, "up to date") {
		t.Errorf("second run: %s", out)
	}
}

func TestNew(t *testing.T) {
	dir := copyTestdata(t)
	code, out := run(t, "new", "person", dir)
	if code != 0 || !strings.Contains(out, "P0012_new") {
		t.Fatalf("new person: %d %s", code, out)
	}
	if code, out := run(t, "new", "source", dir); code != 0 || !strings.Contains(out, "Q0008_x_new") {
		t.Fatalf("new source: %s", out)
	}
	if code, out := run(t, "new", "family", dir); code != 0 || !strings.Contains(out, "F0005_new.md") {
		t.Fatalf("new family: %s", out)
	}
	// The skeletons must load without YAML errors.
	run(t, "check", dir)
	report, _ := os.ReadFile(filepath.Join(dir, "MELDUNGEN.md"))
	if strings.Contains(string(report), "Frontmatter nicht lesbar") {
		t.Errorf("skeleton does not parse:\n%s", report)
	}
	if code, _ := run(t, "new", "dog", dir); code == 0 {
		t.Error("unknown kind accepted")
	}
}

func TestUsage(t *testing.T) {
	if code, _ := run(t); code != 2 {
		t.Error("no args")
	}
	if code, _ := run(t, "frobnicate"); code != 2 {
		t.Error("unknown command")
	}
	if code, out := run(t, "version"); code != 0 || !strings.HasPrefix(out, "kinfile ") {
		t.Error("version")
	}
}

// The version command and the --version flag both print the single constant of internal/version.
func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		var out, errOut bytes.Buffer
		if code := Run([]string{arg}, &out, &errOut); code != 0 {
			t.Fatalf("%s: exit code %d: %s", arg, code, errOut.String())
		}
		want := "kinfile " + version.Version + "\n"
		if out.String() != want || !regexp.MustCompile(`^kinfile \d+\.\d+\.\d+\n$`).MatchString(out.String()) {
			t.Errorf("%s printed %q, want %q", arg, out.String(), want)
		}
	}
}

// mapJSON reads the data of the map page (the kf-map block).
func mapJSON(t *testing.T, dir string) (data struct {
	Places []struct {
		N      string  `json:"n"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Events []struct {
			K string   `json:"k"`
			Y int      `json:"y"`
			L string   `json:"l"`
			W string   `json:"w"`
			U string   `json:"u"`
			O int      `json:"o"`
			P []string `json:"p"`
		} `json:"e"`
	} `json:"places"`
	People []struct {
		ID string `json:"id"`
		N  string `json:"n"`
	} `json:"people"`
	Missing int `json:"missing"`
}, page string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "map.html"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<script type="application/json" id="kf-map">(.*?)</script>`).FindSubmatch(b)
	if m == nil {
		t.Fatal("map.html has no kf-map data")
	}
	if err := json.Unmarshal(m[1], &data); err != nil {
		t.Fatal(err)
	}
	return data, string(b)
}

func TestMapPageInternal(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "build", dir); code != 0 {
		t.Fatal(out)
	}
	out := filepath.Join(dir, "ausgabe", "intern")
	d, page := mapJSON(t, out)
	got := map[string]int{}
	for _, p := range d.Places {
		got[p.N] = len(p.Events)
	}
	for _, want := range []string{"Kleinweiler", "Neustadt am Fluss", "Talheim", "Fernhafen", "Lindenau", "Ferndorf", "Hafenstadt"} {
		if got[want] == 0 {
			t.Errorf("internal map lacks %s: %v", want, got)
		}
	}
	if d.Missing != 1 || got["Oberheide"] != 0 {
		t.Errorf("Oberheide has no coordinates: missing=%d, drawn=%v", d.Missing, got["Oberheide"])
	}
	for _, p := range d.Places {
		if p.N == "Neustadt am Fluss" {
			if p.Lat != 49.35 || p.Lon != 8.14 {
				t.Errorf("coordinates: %v %v", p.Lat, p.Lon)
			}
			linked := false
			for _, e := range p.Events {
				linked = linked || (e.U == "P0005.html" && e.K == "birth" && e.Y == 1940)
			}
			if !linked {
				t.Errorf("no birth of P0005 at Neustadt am Fluss: %+v", p.Events)
			}
		}
	}
	for _, s := range []string{`href="map.html"`, `src="assets/mapbase.js"`, `src="assets/map.js"`, `class="topbar map-bar"`} {
		if !strings.Contains(page, s) {
			t.Errorf("map.html lacks %s", s)
		}
	}
	// The tree uses the whole window too; the other pages keep their header and footer.
	idx, _ := os.ReadFile(filepath.Join(out, "index.html"))
	people, _ := os.ReadFile(filepath.Join(out, "people.html"))
	if !bytes.Contains(idx, []byte(`class="topbar"`)) || bytes.Contains(people, []byte(`class="topbar"`)) {
		t.Error("only the tree and the map page use the full window")
	}
	if bytes.Contains(people, []byte("mapbase.js")) {
		t.Error("the base map is loaded on a page that has no map")
	}
	assertSelfContained(t, out, false)
}

// The map of the public edition is built from the redacted data: places that only occur in events of living
// or private people (they all have coordinates in the gazetteer) must not be drawn, listed or counted.
func TestMapPagePublicHidesHiddenPlaces(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "build", dir, "--public"); code != 0 {
		t.Fatal(out)
	}
	out := filepath.Join(dir, "ausgabe", "oeffentlich")
	d, page := mapJSON(t, out)
	var names []string
	for _, p := range d.Places {
		names = append(names, p.N)
		for _, e := range p.Events {
			for _, hidden := range []string{"P0006", "P0007", "P0008", "P0011", "F0003", "F0004"} {
				if strings.HasPrefix(e.U, hidden) {
					t.Errorf("public map links %s at %s", e.U, p.N)
				}
			}
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "Fernhafen,Kleinweiler,Neustadt am Fluss,Talheim" {
		t.Errorf("public map places: %v", names)
	}
	for _, s := range []string{"Lindenau", "Ferndorf", "Hafenstadt", "50.9", "53.55", "12.3"} {
		if strings.Contains(page, s) {
			t.Errorf("public map.html contains %q", s)
		}
	}
	if d.Missing != 1 {
		t.Errorf("missing count in the public edition: %d", d.Missing)
	}
	assertSelfContained(t, out, true)
}

// mapPeopleIDs lists the persons of the path selection and, per person, the places of their dated events.
func mapPeopleIDs(t *testing.T, dir string) (selection []string, linked map[string]bool) {
	t.Helper()
	d, _ := mapJSON(t, dir)
	linked = map[string]bool{}
	for _, p := range d.People {
		selection = append(selection, p.ID)
	}
	for _, pl := range d.Places {
		for _, e := range pl.Events {
			for _, id := range e.P {
				linked[id+"@"+pl.N] = true
			}
		}
	}
	sort.Strings(selection)
	return selection, linked
}

// The paths need to know who an event belongs to: a person event to the person, a family event to both partners;
// only persons with dated events at two places can have a path. Every event type with a place lands on the map.
func TestMapPagePeopleAndPaths(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "build", dir); code != 0 {
		t.Fatal(out)
	}
	d, _ := mapJSON(t, filepath.Join(dir, "ausgabe", "intern"))
	sel, linked := mapPeopleIDs(t, filepath.Join(dir, "ausgabe", "intern"))
	for _, want := range []string{"P0003", "P0004", "P0010"} {
		if !contains(sel, want) {
			t.Errorf("the selection lacks %s: %v", want, sel)
		}
	}
	if contains(sel, "P0001") || contains(sel, "P0009") {
		t.Errorf("persons with a single place have no path: %v", sel)
	}
	// An event names only persons of the selection (the others have no path, the page needs no ID of them).
	for k := range linked {
		if id := strings.SplitN(k, "@", 2)[0]; !contains(sel, id) {
			t.Errorf("event linked to %s, who is not in the selection", id)
		}
	}
	// F0002 (marriage at Talheim) belongs to both partners.
	if !linked["P0003@Talheim"] || !linked["P0004@Talheim"] {
		t.Errorf("the marriage at Talheim is not linked to both partners: %v", linked)
	}
	// All event types of P0010 with a place are on the map: birth, baptism, residence, occupation, death.
	kinds := map[string]bool{}
	for _, pl := range d.Places {
		for _, e := range pl.Events {
			if e.U == "P0010.html" {
				kinds[e.K+"@"+pl.N] = true
				if e.O == 0 {
					t.Errorf("a dated event has no sort key: %+v", e)
				}
			}
		}
	}
	for _, want := range []string{"birth@Talheim", "residence@Fernhafen", "other@Kleinweiler"} {
		if !kinds[want] {
			t.Errorf("P0010 lacks %s: %v", want, kinds)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Hidden persons are neither selectable nor part of a path in the public edition, and a family event keeps only
// its visible partners.
func TestMapPagePublicHidesHiddenPeople(t *testing.T) {
	dir := copyTestdata(t)
	if code, out := run(t, "build", dir, "--public"); code != 0 {
		t.Fatal(out)
	}
	out := filepath.Join(dir, "ausgabe", "oeffentlich")
	d, page := mapJSON(t, out)
	sel, linked := mapPeopleIDs(t, out)
	if len(sel) == 0 {
		t.Fatal("the public map has no selectable person")
	}
	for _, p := range d.People {
		if strings.Contains(p.N, "Hannelore") || strings.Contains(p.N, "Jasper") || strings.Contains(p.N, "Wiebke") || strings.Contains(p.N, "Mareike") {
			t.Errorf("hidden person in the selection: %+v", p)
		}
	}
	for _, hidden := range []string{"P0006", "P0007", "P0008", "P0011"} {
		if contains(sel, hidden) || strings.Contains(page, `"`+hidden+`"`) {
			t.Errorf("public map mentions %s", hidden)
		}
		for k := range linked {
			if strings.HasPrefix(k, hidden) {
				t.Errorf("public map links an event to %s", hidden)
			}
		}
	}
	// P0005 has a path only through the marriage F0003 with a hidden partner: the internal edition has it,
	// the public one has neither the family event nor the path.
	if code, o := run(t, "build", dir); code != 0 {
		t.Fatal(o)
	}
	isel, _ := mapPeopleIDs(t, filepath.Join(dir, "ausgabe", "intern"))
	if !contains(isel, "P0005") || contains(sel, "P0005") {
		t.Errorf("P0005 internal %v, public %v", isel, sel)
	}
}

// countOpens counts every read-open through fsio while fn runs (fsio is what reads originals and their copies).
func countOpens(t *testing.T, fn func()) map[string]int {
	t.Helper()
	var mu sync.Mutex
	opens := map[string]int{}
	orig := fsio.Open
	fsio.Open = func(name string) (*os.File, error) {
		mu.Lock()
		opens[name]++
		mu.Unlock()
		return orig(name)
	}
	defer func() { fsio.Open = orig }()
	fn()
	return opens
}

// On a slow mount every read counts: the public edition reads each shared original at most once, also when it
// builds the zip, and a second build of an unchanged archive reads no checksum source again (T-6).
func TestPublicBuildReadsEachOriginalOnce(t *testing.T) {
	dir := copyTestdata(t)
	ageFiles(t, dir) // the checksum cache takes the originals only if they are older than two seconds
	if code, out := run(t, "check", dir); code > 1 {
		t.Fatal(out)
	}
	pubDir := filepath.Join(dir, "ausgabe", "oeffentlich")
	for _, round := range []string{"first", "second (unchanged archive)"} {
		opens := countOpens(t, func() {
			if code, out := run(t, "build", dir, "--public"); code != 0 {
				t.Fatal(out)
			}
		})
		// Originals: files of the edition that have a byte-equal twin (same name) in the archive.
		originals := 0
		for _, f := range readTree(t, pubDir) {
			if strings.Contains(f.name, "!") {
				continue
			}
			src := findOriginal(t, dir, f)
			if src == "" {
				continue
			}
			originals++
			if n := opens[src]; n > 1 {
				t.Errorf("%s: original %s read %d times", round, src, n)
			}
			if n := opens[filepath.Join(pubDir, f.name)]; n > 0 {
				t.Errorf("%s: the copy of %s was read again %d times (the zip must not re-read it)", round, src, n)
			}
		}
		if originals == 0 {
			t.Fatalf("%s: no shared original found in the public edition; the test checks nothing", round)
		}
		total := 0
		for _, n := range opens {
			total += n
		}
		t.Logf("%s build: %d originals, %d opens in all", round, originals, total)
	}
}

// findOriginal returns the archive file (outside the output folder) that has the same name and content as f.
func findOriginal(t *testing.T, dir string, f outFile) string {
	t.Helper()
	var hit string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || hit != "" {
			return nil
		}
		if strings.Contains(p, string(filepath.Separator)+"ausgabe"+string(filepath.Separator)) ||
			filepath.Base(p) != filepath.Base(f.name) {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && bytes.Equal(b, f.data) {
			hit = p
		}
		return nil
	})
	return hit
}
