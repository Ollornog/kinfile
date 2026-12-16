// Package load reads an archive from disk into the model.
package load

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/config"
	"github.com/Ollornog/kinfile/internal/model"
	"gopkg.in/yaml.v3"
)

// Problem is an error found while loading (broken YAML, missing index file …).
type Problem struct {
	// Code is "yaml" or "missing-index".
	Code    string
	Path    string
	Message string
}

// Result is a loaded archive plus everything that could not be loaded.
type Result struct {
	Archive  *model.Archive
	Problems []Problem
	// Texts maps every loaded Markdown file (relative path) to its full content, for text checks.
	Texts map[string]string
}

// SplitFrontMatter separates YAML front matter ("---" lines) from the Markdown body.
// ok is false if the file does not start with front matter.
func SplitFrontMatter(b []byte) (front, body []byte, ok bool) {
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return nil, []byte(s), false
	}
	rest := s[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			return []byte(rest[:len(rest)-4]), nil, true
		}
		if strings.HasPrefix(rest, "---\n") || rest == "---" {
			return nil, []byte(strings.TrimPrefix(rest, "---\n")), true
		}
		return []byte(rest), nil, false
	}
	return []byte(rest[:end+1]), []byte(rest[end+5:]), true
}

// Load reads the archive at root.
func Load(root string) (*Result, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	r := &Result{Archive: &model.Archive{Root: abs, Config: cfg}, Texts: map[string]string{}}
	if err := r.loadPeople(); err != nil {
		return nil, err
	}
	if err := r.loadFamilies(); err != nil {
		return nil, err
	}
	if err := r.loadSources(); err != nil {
		return nil, err
	}
	if err := r.loadPages(cfg.Dirs.Research, "research"); err != nil {
		return nil, err
	}
	if err := r.loadPages(cfg.Dirs.Context, "context"); err != nil {
		return nil, err
	}
	r.Archive.Index()
	return r, nil
}

func (r *Result) abs(rel string) string {
	return filepath.Join(r.Archive.Root, filepath.FromSlash(rel))
}

// readRecord reads a Markdown file with front matter into v and returns the body.
func (r *Result) readRecord(rel string, v any) (string, bool) {
	b, err := os.ReadFile(r.abs(rel))
	if err != nil {
		r.Problems = append(r.Problems, Problem{Code: "missing-index", Path: rel, Message: err.Error()})
		return "", false
	}
	r.Texts[rel] = string(b)
	front, body, ok := SplitFrontMatter(b)
	if !ok {
		r.Problems = append(r.Problems, Problem{Code: "yaml", Path: rel, Message: "no front matter (--- … ---)"})
		return "", false
	}
	if err := yaml.Unmarshal(front, v); err != nil {
		r.Problems = append(r.Problems, Problem{Code: "yaml", Path: rel, Message: err.Error()})
		return "", false
	}
	return string(body), true
}

func listDir(dir string) ([]os.DirEntry, error) {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return es, err
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") }

func (r *Result) loadPeople() error {
	dir := r.Archive.Config.Dirs.People
	es, err := listDir(r.abs(dir))
	if err != nil {
		return err
	}
	for _, e := range es {
		if !e.IsDir() || hidden(e.Name()) {
			continue
		}
		pdir := path.Join(dir, e.Name())
		rel := path.Join(pdir, "index.md")
		var p model.Person
		body, ok := r.readRecord(rel, &p)
		if !ok {
			continue
		}
		p.Body, p.Path, p.Dir = body, rel, pdir
		for _, ph := range r.Archive.Config.PhotoDirs {
			p.Photos = append(p.Photos, r.files(path.Join(pdir, ph))...)
		}
		r.Archive.People = append(r.Archive.People, &p)
	}
	return nil
}

func (r *Result) loadFamilies() error {
	dir := r.Archive.Config.Dirs.Families
	es, err := listDir(r.abs(dir))
	if err != nil {
		return err
	}
	for _, e := range es {
		if hidden(e.Name()) {
			continue
		}
		rel := path.Join(dir, e.Name())
		if e.IsDir() {
			rel = path.Join(rel, "index.md")
		} else if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		var f model.Family
		body, ok := r.readRecord(rel, &f)
		if !ok {
			continue
		}
		f.Body, f.Path = body, rel
		r.Archive.Families = append(r.Archive.Families, &f)
	}
	return nil
}

func (r *Result) loadSources() error {
	cfg := r.Archive.Config
	dir := cfg.Dirs.Sources
	es, err := listDir(r.abs(dir))
	if err != nil {
		return err
	}
	for _, e := range es {
		if !e.IsDir() || hidden(e.Name()) {
			continue
		}
		sdir := path.Join(dir, e.Name())
		rel := path.Join(sdir, "index.md")
		var s model.Source
		body, ok := r.readRecord(rel, &s)
		if !ok {
			continue
		}
		s.Body, s.Path, s.Dir = body, rel, sdir
		for _, f := range r.files(path.Join(sdir, cfg.OriginalDir)) {
			if path.Base(f) != SumsFile {
				s.Originals = append(s.Originals, f)
			}
		}
		for _, d := range cfg.DerivedDirs {
			s.Derived = append(s.Derived, r.files(path.Join(sdir, d))...)
		}
		r.Archive.Sources = append(r.Archive.Sources, &s)
	}
	return nil
}

// SumsFile is the checksum file inside a source's original folder.
const SumsFile = "SHA256SUMS"

// files lists regular files below dir (recursive, relative to the root, sorted).
func (r *Result) files(dir string) []string {
	var out []string
	base := r.abs(dir)
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != base && hidden(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if hidden(d.Name()) || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(r.Archive.Root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out
}

type pageFront struct {
	Title   string            `yaml:"title"`
	Private bool              `yaml:"private"`
	Names   map[string]string `yaml:"names"`
}

func (r *Result) loadPages(dir, section string) error {
	base := r.abs(dir)
	return filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			if p != base && hidden(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		relp, _ := filepath.Rel(r.Archive.Root, p)
		rel := filepath.ToSlash(relp)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		r.Texts[rel] = string(b)
		pg := &model.Page{Section: section, Path: rel}
		front, body, ok := SplitFrontMatter(b)
		if ok {
			var pf pageFront
			if err := yaml.Unmarshal(front, &pf); err != nil {
				r.Problems = append(r.Problems, Problem{Code: "yaml", Path: rel, Message: err.Error()})
				// Unreadable front matter: treat the page as private so it never leaks.
				pf.Private = true
			}
			pg.Title, pg.Private, pg.Names = pf.Title, pf.Private, pf.Names
		}
		pg.Body = string(body)
		if pg.Title == "" {
			pg.Title = firstHeading(pg.Body)
		}
		if pg.Title == "" {
			pg.Title = strings.TrimSuffix(d.Name(), ".md")
		}
		r.Archive.Pages = append(r.Archive.Pages, pg)
		return nil
	})
}

func firstHeading(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	return ""
}

// ReadSums parses an original/SHA256SUMS file into name → hex hash.
func ReadSums(file string) (map[string]string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		hash, name, ok := strings.Cut(line, " ")
		if !ok || len(hash) != 64 {
			return nil, fmt.Errorf("%s:%d: expected \"<sha256>  <file>\"", file, i+1)
		}
		name = strings.TrimPrefix(strings.TrimPrefix(name, " "), "*")
		out[name] = strings.ToLower(hash)
	}
	return out, nil
}
