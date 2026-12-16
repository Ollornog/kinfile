package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Ollornog/kinfile/internal/load"
	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/slug"
)

// Rename is one planned rename (paths relative to the archive root).
type Rename struct {
	From, To string
}

// PlanRenames computes the renames that bring all records to <ID>_<slug>.
func PlanRenames(a *model.Archive) []Rename {
	var out []Rename
	for _, p := range a.People {
		if p.ID == "" {
			continue
		}
		want := path.Join(path.Dir(p.Dir), p.ID+"_"+slug.Person(p))
		if want != p.Dir {
			out = append(out, Rename{p.Dir, want})
		}
	}
	for _, f := range a.Families {
		if f.ID == "" {
			continue
		}
		name := f.ID + "_" + slug.Family(f, a)
		from, want := f.Path, path.Join(path.Dir(f.Path), name+".md")
		if path.Base(f.Path) == "index.md" {
			from = path.Dir(f.Path)
			want = path.Join(path.Dir(from), name)
		}
		if want != from {
			out = append(out, Rename{from, want})
		}
	}
	for _, s := range a.Sources {
		if s.ID == "" {
			continue
		}
		want := path.Join(path.Dir(s.Dir), s.ID+"_"+slug.Source(s, path.Base(s.Dir)))
		if want != s.Dir {
			out = append(out, Rename{s.Dir, want})
		}
	}
	return out
}

func runFixNames(args []string, out io.Writer) error {
	var dry bool
	dir, err := parse("fix-names", args, func(fs *flag.FlagSet) { fs.BoolVar(&dry, "dry-run", false, "") })
	if err != nil {
		return err
	}
	r, err := load.Load(dir)
	if err != nil {
		return err
	}
	a := r.Archive
	renames := PlanRenames(a)
	if len(renames) == 0 {
		fmt.Fprintln(out, "all names are up to date")
		return nil
	}
	failed := 0
	for _, rn := range renames {
		from := filepath.Join(a.Root, filepath.FromSlash(rn.From))
		to := filepath.Join(a.Root, filepath.FromSlash(rn.To))
		if _, err := os.Lstat(to); err == nil {
			fmt.Fprintf(out, "❌ skipped %s -> %s: target exists\n", rn.From, rn.To)
			failed++
			continue
		}
		if dry {
			fmt.Fprintf(out, "would rename %s -> %s\n", rn.From, rn.To)
			continue
		}
		if err := os.Rename(from, to); err != nil {
			fmt.Fprintf(out, "❌ %s -> %s: %v\n", rn.From, rn.To, err)
			failed++
			continue
		}
		fmt.Fprintf(out, "✅ renamed %s -> %s\n", rn.From, rn.To)
	}
	if failed > 0 {
		return fmt.Errorf("%d rename(s) failed", failed)
	}
	return nil
}

var idInName = regexp.MustCompile(`^([PFQ])(\d{4})(?:[_.]|$)`)

// NextID returns the next free ID for a prefix (P, F or Q): one above the highest ID found in
// loaded records and in folder or file names, so deleted IDs are never handed out again
// as long as a higher one exists.
func NextID(a *model.Archive, prefix string) string {
	maxN := 0
	note := func(id string) {
		if strings.HasPrefix(id, prefix) && len(id) == 5 {
			if n, err := strconv.Atoi(id[1:]); err == nil && n > maxN {
				maxN = n
			}
		}
	}
	for _, p := range a.People {
		note(p.ID)
	}
	for _, f := range a.Families {
		note(f.ID)
	}
	for _, s := range a.Sources {
		note(s.ID)
	}
	for _, d := range []string{a.Config.Dirs.People, a.Config.Dirs.Families, a.Config.Dirs.Sources} {
		es, _ := os.ReadDir(filepath.Join(a.Root, d))
		for _, e := range es {
			if m := idInName.FindStringSubmatch(e.Name()); m != nil {
				note(m[1] + m[2])
			}
		}
	}
	return fmt.Sprintf("%s%04d", prefix, maxN+1)
}

const personSkeleton = `---
id: %s
name:
  given:
  call:
  surname:
  birth_surname:
  aka: []
sex: u
living: unknown
private: false
parents: []
events:
  - type: birth
    date:
    place:
    sources: []
---

## %s
`

const familySkeleton = `---
id: %s
partners: []
type: marriage
private: false
events:
  - type: marriage
    date:
    place:
    sources: []
---
`

const sourceSkeleton = `---
id: %s
title:
kind:
date:
repository:
call_number:
citation:
urls: []
quality:
  source:
  information:
people: []
rights:
  share: true
  note: ""
private: false
received:
---

## %s

## %s

## %s
`

func runNew(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("new: expected person, family or source")
	}
	kind := args[0]
	dir, err := parse("new", args[1:], func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	r, err := load.Load(dir)
	if err != nil {
		return err
	}
	a := r.Archive
	de := a.Config.Lang == "de"
	pick := func(en, ger string) string {
		if de {
			return ger
		}
		return en
	}
	var rel, content string
	switch kind {
	case "person":
		id := NextID(a, "P")
		rel = path.Join(a.Config.Dirs.People, id+"_new", "index.md")
		content = fmt.Sprintf(personSkeleton, id, pick("Life", "Leben"))
	case "family":
		id := NextID(a, "F")
		rel = path.Join(a.Config.Dirs.Families, id+"_new.md")
		content = fmt.Sprintf(familySkeleton, id)
	case "source":
		id := NextID(a, "Q")
		sdir := path.Join(a.Config.Dirs.Sources, id+"_x_new")
		rel = path.Join(sdir, "index.md")
		content = fmt.Sprintf(sourceSkeleton, id, pick("Content", "Inhalt"), pick("Transcription", "Abschrift"),
			pick("Evaluation", "Auswertung"))
		if err := os.MkdirAll(filepath.Join(a.Root, filepath.FromSlash(sdir), a.Config.OriginalDir), 0o755); err != nil {
			return err
		}
	default:
		return fmt.Errorf("new: unknown kind %q (expected person, family or source)", kind)
	}
	full := filepath.Join(a.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(out, "created %s\nfill in the front matter, then run kinfile fix-names\n", full)
	return nil
}
