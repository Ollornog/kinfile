// Package cli implements the kinfile command line.
package cli

import (
	"archive/zip"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/check"
	"github.com/Ollornog/kinfile/internal/gedcom"
	"github.com/Ollornog/kinfile/internal/linked"
	"github.com/Ollornog/kinfile/internal/load"
	"github.com/Ollornog/kinfile/internal/model"
	"github.com/Ollornog/kinfile/internal/redact"
	"github.com/Ollornog/kinfile/internal/render/html"
	"github.com/Ollornog/kinfile/internal/seal"
	"github.com/Ollornog/kinfile/internal/version"
)

// Version is the program version, defined once in internal/version.
var Version = version.Version

const usage = `kinfile - genealogy archive of Markdown files with YAML front matter

Usage:
  kinfile check [dir] [--full]            check the archive, write the findings report
  kinfile build [dir] [--public]          render the static HTML site
  kinfile gedcom [dir] [--public]         export GEDCOM 5.5.1
  kinfile seal [dir] [--force] [--dry-run] [--full]
                                          record checksums of source originals
  kinfile fix-names [dir] [--dry-run]     rename folders and files to <ID>_<slug>
  kinfile new person|family|source [dir]  create the next free ID with a skeleton
  kinfile version

dir defaults to the current directory.

Checksums of originals are cached in .kinfile-hashcache.json: a file whose size and
modification time are unchanged is not read again. --full reads and verifies every file.
`

// errFindings signals exit code 1 without an extra message.
var errFindings = errors.New("check found errors")

// Run executes the command line and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "check":
		err = runCheck(rest, stdout)
	case "build":
		err = runBuild(rest, stdout)
	case "gedcom":
		err = runGedcom(rest, stdout)
	case "seal":
		err = runSeal(rest, stdout)
	case "fix-names":
		err = runFixNames(rest, stdout)
	case "new":
		err = runNew(rest, stdout)
	case "version", "--version":
		fmt.Fprintln(stdout, "kinfile", Version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if errors.Is(err, errFindings) {
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "kinfile:", err)
		return 1
	}
	return 0
}

// parse parses flags that may appear before or after the directory argument.
func parse(name string, args []string, setup func(fs *flag.FlagSet)) (string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	setup(fs)
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return "", err
		}
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	if len(pos) > 1 {
		return "", fmt.Errorf("%s: too many arguments: %s", name, strings.Join(pos, " "))
	}
	if len(pos) == 1 {
		return pos[0], nil
	}
	return ".", nil
}

// loadChecked loads and checks the archive. Checksums of originals come from the cache unless full is set; the
// cache is refreshed afterwards.
func loadChecked(dir string, full bool) (*load.Result, []check.Finding, *seal.Hasher, error) {
	r, err := load.Load(dir)
	if err != nil {
		return nil, nil, nil, err
	}
	h := seal.NewHasher(r.Archive.Root, full)
	fs := check.RunWith(r, h)
	if err := h.Save(); err != nil {
		return nil, nil, nil, err
	}
	return r, fs, h, nil
}

// hashSummary tells how many originals were read and how many were taken from the cache.
func hashSummary(out io.Writer, h *seal.Hasher, cmd string) {
	if h.Reused == 0 {
		fmt.Fprintf(out, "checksums: %d original(s) read\n", h.Read)
		return
	}
	fmt.Fprintf(out, "checksums: %d original(s) read, %d unchanged by size and time (not read; kinfile %s --full reads all)\n",
		h.Read, h.Reused, cmd)
}

func runCheck(args []string, out io.Writer) error {
	var full bool
	dir, err := parse("check", args, func(fs *flag.FlagSet) { fs.BoolVar(&full, "full", false, "") })
	if err != nil {
		return err
	}
	r, fs, h, err := loadChecked(dir, full)
	if err != nil {
		return err
	}
	a := r.Archive
	report := filepath.Join(a.Root, a.Config.ReportFile)
	if err := os.WriteFile(report, []byte(check.Report(a, fs)), 0o644); err != nil {
		return err
	}
	n := check.Count(fs)
	fmt.Fprintf(out, "%d people, %d families, %d sources, %d pages\n", len(a.People), len(a.Families), len(a.Sources), len(a.Pages))
	fmt.Fprintf(out, "❌ errors: %d · ⚠️ evidence missing: %d · ℹ️ notices: %d\nreport: %s\n", n[0], n[1], n[2], report)
	hashSummary(out, h, "check")
	if check.HasErrors(fs) {
		return errFindings
	}
	return nil
}

func outputDir(a *model.Archive, public bool) string {
	sub := a.Config.OutputInternal
	if public {
		sub = a.Config.OutputPublic
	}
	return filepath.Join(a.Root, a.Config.Dirs.Output, sub)
}

func runBuild(args []string, out io.Writer) error {
	var public bool
	dir, err := parse("build", args, func(fs *flag.FlagSet) { fs.BoolVar(&public, "public", false, "") })
	if err != nil {
		return err
	}
	r, fs, _, err := loadChecked(dir, false)
	if err != nil {
		return err
	}
	a := r.Archive
	if public {
		a = redact.Public(a)
	}
	outDir := outputDir(a, public)
	// The internal edition keeps its copies of linked files outside the archive, so unchanged ones are not
	// written again; the public edition is cleared completely and never holds such copies.
	var keep []string
	if !public {
		keep = []string{linked.Dir}
	}
	if err := html.PrepareDir(outDir, keep...); err != nil {
		return err
	}
	res, err := html.Build(a, html.Options{OutDir: outDir, Findings: fs, Version: Version})
	if err != nil {
		return err
	}
	files := res.Files
	if public {
		// The public GEDCOM sits inside the public folder so the folder and zip stay self-contained.
		ged := filepath.Join(outDir, "kinfile-public.ged")
		copied := map[string]bool{}
		for _, f := range files {
			copied[f] = true
		}
		if err := writeGedcom(a, ged, func(rel string) string {
			p := html.PublicFilePath(rel)
			if !copied[p] {
				return ""
			}
			return p
		}, html.PublicLinks(a)); err != nil {
			return err
		}
		zipPath := outDir + ".zip"
		if err := zipDir(outDir, zipPath); err != nil {
			return err
		}
		fmt.Fprintf(out, "public edition: %s (%d files)\nzip: %s\n", outDir, len(files)+1, zipPath)
		return nil
	}
	fmt.Fprintf(out, "internal edition: %s (%d files)\nopen %s\n", outDir, len(files), filepath.Join(outDir, "index.html"))
	if st := res.Linked; st.Copied+st.Unchanged+st.Removed > 0 {
		fmt.Fprintf(out, "linked files outside the archive: %d copied, %d unchanged, %d removed (%s/)\n",
			st.Copied, st.Unchanged, st.Removed, linked.Dir)
	}
	return nil
}

// writeGedcom writes the GEDCOM file. link is the public edition's link decision (nil for the internal GEDCOM).
func writeGedcom(a *model.Archive, file string, filePath func(string) string, link func(base, dest string) (string, bool)) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err := gedcom.Write(f, a, gedcom.Options{FilePath: filePath, Version: Version, Link: link}); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func runGedcom(args []string, out io.Writer) error {
	var public bool
	dir, err := parse("gedcom", args, func(fs *flag.FlagSet) { fs.BoolVar(&public, "public", false, "") })
	if err != nil {
		return err
	}
	r, err := load.Load(dir)
	if err != nil {
		return err
	}
	a := r.Archive
	base := filepath.Join(a.Root, a.Config.Dirs.Output)
	name := "kinfile.ged"
	var fp func(string) string
	var link func(base, dest string) (string, bool)
	if public {
		a = redact.Public(a)
		name = "kinfile-public.ged"
		// Files are referenced where kinfile build --public copies them.
		allowed := map[string]bool{}
		for _, s := range a.Sources {
			for _, f := range s.Files() {
				allowed[f] = true
			}
		}
		for _, p := range a.People {
			for _, f := range p.Photos {
				allowed[f] = true
			}
		}
		fp = func(rel string) string {
			if !allowed[rel] {
				return ""
			}
			return a.Config.OutputPublic + "/" + html.PublicFilePath(rel)
		}
		// Links lead where kinfile build --public puts their targets, seen from the GEDCOM next to that folder.
		pub := html.PublicLinks(a)
		link = func(base, dest string) (string, bool) {
			out, ok := pub(base, dest)
			if ok && out != "" {
				out = a.Config.OutputPublic + "/" + out
			}
			return out, ok
		}
	} else {
		fp = func(rel string) string {
			p, err := filepath.Rel(base, filepath.Join(a.Root, filepath.FromSlash(rel)))
			if err != nil {
				return ""
			}
			return filepath.ToSlash(p)
		}
	}
	file := filepath.Join(base, name)
	if err := writeGedcom(a, file, fp, link); err != nil {
		return err
	}
	fmt.Fprintf(out, "GEDCOM: %s (%d people, %d families, %d sources)\n", file, len(a.People), len(a.Families), len(a.Sources))
	return nil
}

func zipDir(dir, zipPath string) error {
	tmp := zipPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	prefix := filepath.Base(dir)
	var files []string
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() != html.MarkerFile {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		f.Close()
		return err
	}
	sort.Strings(files)
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		w, err := zw.Create(prefix + "/" + filepath.ToSlash(rel))
		if err != nil {
			f.Close()
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			f.Close()
			return err
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, zipPath)
}

func runSeal(args []string, out io.Writer) error {
	var force, dry, full bool
	dir, err := parse("seal", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&force, "force", false, "")
		fs.BoolVar(&dry, "dry-run", false, "")
		fs.BoolVar(&full, "full", false, "")
	})
	if err != nil {
		return err
	}
	r, err := load.Load(dir)
	if err != nil {
		return err
	}
	h := seal.NewHasher(r.Archive.Root, full)
	changes, err := seal.Archive(r.Archive, seal.Options{Force: force, DryRun: dry, Hasher: h})
	if err != nil {
		return err
	}
	if !dry {
		if err := h.Save(); err != nil {
			return err
		}
	}
	hashSummary(out, h, "seal")
	problems := 0
	for _, c := range changes {
		sym := "✅"
		switch c.Kind {
		case "changed", "missing":
			sym = "❌"
			problems++
		case "resealed":
			sym = "⚠️"
		}
		fmt.Fprintf(out, "%s %s %s %s\n", sym, c.Kind, c.Source, c.File)
	}
	if len(changes) == 0 {
		fmt.Fprintln(out, "all originals sealed, nothing changed")
	}
	if problems > 0 {
		fmt.Fprintf(out, "%d original(s) changed or missing; not re-sealed. Restore them, or run kinfile seal --force if the change is intended.\n", problems)
		return errFindings
	}
	return nil
}
