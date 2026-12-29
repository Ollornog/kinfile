package linked

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTarget(t *testing.T) {
	base := "people/P0001_x/index.md"
	for _, c := range []struct {
		dest, rel, frag string
		ok              bool
	}{
		{"../../../letters/a.pdf", "../letters/a.pdf", "", true},
		{"../../../letters/a%20b.pdf#page=2", "../letters/a b.pdf", "page=2", true},
		{"photos/a.png", "people/P0001_x/photos/a.png", "", true},
		{"../../../../../x", "../../../x", "", true},
		{"https://example.org/a.pdf", "", "", false},
		{"mailto:someone@example.org", "", "", false},
		{"file:///tmp/a.pdf", "", "", false},
		{"/abs/a.pdf", "", "", false},
		{"#top", "", "", false},
		{"", "", "", false},
	} {
		rel, frag, ok := Target(base, c.dest)
		if rel != c.rel || frag != c.frag || ok != c.ok {
			t.Errorf("Target(%q) = %q %q %v, want %q %q %v", c.dest, rel, frag, ok, c.rel, c.frag, c.ok)
		}
	}
}

func TestOutside(t *testing.T) {
	for rel, want := range map[string]bool{"..": true, "../a": true, "../../a/b": true, "a/../b": false, "..a/b": false, "people/x": false} {
		if Outside(rel) != want {
			t.Errorf("Outside(%q) = %v", rel, !want)
		}
	}
}

func TestCopyPath(t *testing.T) {
	a, b := CopyPath("../letters/1923.pdf"), CopyPath("../other/1923.pdf")
	if a == b {
		t.Errorf("same name in two folders collides: %s", a)
	}
	if a != CopyPath("../letters/1923.pdf") {
		t.Error("copy path is not stable")
	}
	for _, p := range []string{a, b} {
		parts := strings.Split(p, "/")
		if len(parts) != 3 || parts[0] != Dir || len(parts[1]) != 12 || parts[2] != "1923.pdf" {
			t.Errorf("copy path %q: want %s/<12 hex>/<name>", p, Dir)
		}
	}
}

func TestDestinations(t *testing.T) {
	body := "A [letter](../a.pdf \"t\"), an ![image](../b.png), <https://example.org>, `[code](../c)`.\n\n" +
		"[ref]: ../d.pdf\n\nSee [ref].\n"
	want := []string{"../a.pdf", "../b.png", "../d.pdf"} // autolinks are URLs, never files
	if got := Destinations([]byte(body)); !reflect.DeepEqual(got, want) {
		t.Errorf("Destinations = %q, want %q", got, want)
	}
}

func TestStat(t *testing.T) {
	root := filepath.Join(t.TempDir(), "archive")
	nb := filepath.Join(filepath.Dir(root), "nb")
	for _, d := range []string{root, nb} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(nb, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(nb, "f.txt"), filepath.Join(nb, "l.txt")); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]State{"../nb/f.txt": File, "../nb": Folder, "../nb/none": Missing, "../nb/l.txt": Special} {
		if got, _ := Stat(root, rel); got != want {
			t.Errorf("Stat(%q) = %v, want %v", rel, got, want)
		}
	}
}

// Sync copies new and changed files, keeps unchanged ones, removes stale ones and never touches anything outside Dir.
func TestSync(t *testing.T) {
	tmp := t.TempDir()
	root, out := filepath.Join(tmp, "archive"), filepath.Join(tmp, "archive", "output")
	nb := filepath.Join(tmp, "nb")
	for _, d := range []string{out, nb} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, old, old); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(nb, "a.txt"), "aaa")
	write(filepath.Join(out, "index.html"), "page")
	files := map[string]string{"../nb/a.txt": CopyPath("../nb/a.txt")}
	dst := filepath.Join(out, filepath.FromSlash(files["../nb/a.txt"]))
	if st, err := Sync(root, out, files); err != nil || st != (Stats{Copied: 1}) {
		t.Fatalf("first sync: %+v %v", st, err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "aaa" {
		t.Fatalf("copy = %q", b)
	}
	if err := os.WriteFile(dst, []byte("zzz"), 0o644); err != nil { // same size, changed behind kinfile's back
		t.Fatal(err)
	}
	if st, err := Sync(root, out, files); err != nil || st != (Stats{Unchanged: 1}) {
		t.Fatalf("second sync: %+v %v", st, err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "zzz" {
		t.Error("unchanged original was copied again")
	}
	write(filepath.Join(nb, "a.txt"), "aaaa") // other size
	if st, err := Sync(root, out, files); err != nil || st != (Stats{Copied: 1}) {
		t.Fatalf("sync after change: %+v %v", st, err)
	}
	if err := os.Remove(dst); err != nil { // copy gone: copied again
		t.Fatal(err)
	}
	if st, err := Sync(root, out, files); err != nil || st != (Stats{Copied: 1}) {
		t.Fatalf("sync after losing the copy: %+v %v", st, err)
	}
	if st, err := Sync(root, out, nil); err != nil || st != (Stats{Removed: 1}) {
		t.Fatalf("sync without links: %+v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(out, Dir)); err == nil {
		t.Error("empty linked folder kept")
	}
	if b, _ := os.ReadFile(filepath.Join(out, "index.html")); string(b) != "page" {
		t.Error("Sync touched a file outside its folder")
	}
}

// A file modified within the racy window is copied but not remembered, so the next build copies it again.
func TestSyncDistrustsFreshFiles(t *testing.T) {
	tmp := t.TempDir()
	root, out, nb := filepath.Join(tmp, "archive"), filepath.Join(tmp, "out"), filepath.Join(tmp, "nb")
	for _, d := range []string{root, out, nb} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(nb, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"../nb/a.txt": CopyPath("../nb/a.txt")}
	for i := 0; i < 2; i++ {
		if st, err := Sync(root, out, files); err != nil || st != (Stats{Copied: 1}) {
			t.Fatalf("sync %d: %+v %v", i, st, err)
		}
	}
}

func TestCopied(t *testing.T) {
	for rel, want := range map[string]bool{
		"../letters/a.pdf":                  true,  // outside the archive
		"../letters/a.md":                   true,  // outside the archive, also Markdown
		"research/transcript.txt":           true,  // inside, no page, not in a folder that stays
		"people/P0001_x/photos/a.png":       true,  // inside, linked from a text
		"research":                          true,  // a folder: Stat tells, Sync never sees it
		"research/notes.md":                 false, // Markdown inside: a page or withheld
		"sources/Q0001_x/original/scan.png": false, // sources stay in the archive
		"sources":                           false,
		"output/internal/index.html":        false, // the output never copies itself
		"sources-old/a.txt":                 true,  // only the folder itself stays, not a name prefix
		".":                                 false, // the archive root
	} {
		if got := Copied(rel, "sources", "output/"); got != want {
			t.Errorf("Copied(%q) = %v, want %v", rel, got, want)
		}
	}
}
