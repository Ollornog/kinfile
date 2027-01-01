package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ollornog/kinfile/internal/fsio"
	"github.com/Ollornog/kinfile/internal/render/html"
)

// stamp identifies a file on disk: a file that was written again has a new inode (the writer replaces files through
// a rename) and usually a new modification time.
type stamp struct {
	ino   uint64
	mtime time.Time
	size  int64
}

func snapshot(t *testing.T, root string) map[string]stamp {
	t.Helper()
	out := map[string]stamp{}
	for _, base := range []string{root, root + ".zip"} {
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if d.IsDir() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(filepath.Dir(root), p)
			out[rel] = stamp{fi.Sys().(*syscall.Stat_t).Ino, fi.ModTime(), fi.Size()}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func rewritten(before, after map[string]stamp) (changed, gone []string) {
	for name, a := range after {
		if b, ok := before[name]; !ok || b != a {
			changed = append(changed, name)
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			gone = append(gone, name)
		}
	}
	return changed, gone
}

// M-4: a build of an unchanged archive writes nothing (no file, no byte, no new inode or modification time), in
// both editions; a real change rewrites exactly what it touches; what the edition no longer contains is removed.
func TestBuildWritesNothingUnchanged(t *testing.T) {
	for _, public := range []bool{false, true} {
		name, args, outSub := "internal", []string{"build"}, "intern"
		if public {
			name, args, outSub = "public", []string{"build", "--public"}, "oeffentlich"
		}
		t.Run(name, func(t *testing.T) {
			dir := copyTestdata(t)
			ageFiles(t, filepath.Dir(dir)) // archive and neighbour: originals the caches and the linked copies trust
			build := func() {
				t.Helper()
				if code, out := run(t, append(args, dir)...); code != 0 {
					t.Fatal(out)
				}
			}
			pub := filepath.Join(dir, "ausgabe", outSub)
			build()
			time.Sleep(20 * time.Millisecond) // a rewrite must show as a new modification time
			first := snapshot(t, pub)
			if len(first) < 20 {
				t.Fatalf("only %d files built", len(first))
			}

			written := fsio.Written
			build()
			if n := fsio.Written - written; n != 0 {
				t.Errorf("second build of an unchanged archive wrote %d bytes", n)
			}
			changed, gone := rewritten(first, snapshot(t, pub))
			if len(changed)+len(gone) != 0 {
				t.Errorf("second build touched files: rewritten %v, removed %v", changed, gone)
			}

			// A real change: one context page gets a new sentence. Its page (and, for the public edition, the
			// zip) is rewritten; the originals and all other pages stay as they are.
			appendText(t, dir, "kontext/orte.md", "\nEin neuer Satz fuer den Test NEUSATZ-5K1.\n")
			written = fsio.Written
			build()
			if fsio.Written == written {
				t.Error("a changed archive wrote nothing")
			}
			changed, gone = rewritten(first, snapshot(t, pub))
			if len(gone) != 0 {
				t.Errorf("a change removed files: %v", gone)
			}
			want := []string{filepath.Join(outSub, "page-kontext-orte.html")}
			if public {
				want = append(want, outSub+".zip")
			}
			sort.Strings(changed)
			sort.Strings(want)
			if strings.Join(changed, "|") != strings.Join(want, "|") {
				t.Errorf("a one-sentence change rewrote %v, want exactly %v", changed, want)
			}

			// A stray file and a folder the edition does not contain are removed, the marker and linked copies stay.
			stray := filepath.Join(pub, "alt", "stray.txt")
			if err := os.MkdirAll(filepath.Dir(stray), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			build()
			if _, err := os.Stat(stray); err == nil {
				t.Error("stale folder survived the build")
			}
			if _, err := os.Stat(filepath.Join(pub, html.MarkerFile)); err != nil {
				t.Error("marker is gone:", err)
			}
		})
	}
}
