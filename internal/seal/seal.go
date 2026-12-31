// Package seal maintains original/SHA256SUMS files that protect source originals against change.
package seal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Ollornog/kinfile/internal/fsio"
	"github.com/Ollornog/kinfile/internal/load"
	"github.com/Ollornog/kinfile/internal/model"
)

// HashFile returns the hex SHA-256 of a file.
func HashFile(file string) (string, error) {
	f, err := fsio.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Change describes one file that differs from its recorded checksum.
type Change struct {
	Source string
	File   string
	// Kind is "added", "changed", "missing" or "resealed".
	Kind string
}

// Options control sealing.
type Options struct {
	// Force re-seals changed files and drops entries of missing files.
	Force bool
	// DryRun computes the changes without writing.
	DryRun bool
	// Hasher answers unchanged files from the checksum cache. Nil reads every file.
	Hasher *Hasher
}

func (o Options) hash(a *model.Archive, rel string) (string, error) {
	if o.Hasher == nil {
		return HashFile(filepath.Join(a.Root, filepath.FromSlash(rel)))
	}
	return o.Hasher.Hash(rel)
}

// Archive seals every source with an original folder. It returns all changes; changed and missing
// files are only re-sealed with Force.
func Archive(a *model.Archive, opt Options) ([]Change, error) {
	var all []Change
	for _, s := range a.Sources {
		ch, err := Source(a, s, opt)
		if err != nil {
			return all, err
		}
		all = append(all, ch...)
	}
	return all, nil
}

// Source seals one source.
func Source(a *model.Archive, s *model.Source, opt Options) ([]Change, error) {
	origDir := filepath.Join(a.Root, filepath.FromSlash(s.Dir), a.Config.OriginalDir)
	if len(s.Originals) == 0 {
		return nil, nil
	}
	sumsPath := filepath.Join(origDir, load.SumsFile)
	sums, err := load.ReadSums(sumsPath)
	if errors.Is(err, os.ErrNotExist) {
		sums, err = map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	prefix := path.Join(s.Dir, a.Config.OriginalDir) + "/"
	present := map[string]bool{}
	var changes []Change
	dirty := false
	for _, f := range s.Originals {
		name := strings.TrimPrefix(f, prefix)
		present[name] = true
		h, err := opt.hash(a, f)
		if err != nil {
			return nil, err
		}
		old, known := sums[name]
		switch {
		case !known:
			sums[name] = h
			dirty = true
			changes = append(changes, Change{Source: s.ID, File: f, Kind: "added"})
		case old != h && opt.Force:
			sums[name] = h
			dirty = true
			changes = append(changes, Change{Source: s.ID, File: f, Kind: "resealed"})
		case old != h:
			changes = append(changes, Change{Source: s.ID, File: f, Kind: "changed"})
		}
	}
	for name := range sums {
		if present[name] {
			continue
		}
		if opt.Force {
			delete(sums, name)
			dirty = true
		}
		changes = append(changes, Change{Source: s.ID, File: prefix + name, Kind: "missing"})
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].File < changes[j].File })
	if dirty && !opt.DryRun {
		if err := writeSums(sumsPath, sums); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

func writeSums(file string, sums map[string]string) error {
	names := make([]string, 0, len(sums))
	for n := range sums {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%s  %s\n", sums[n], n)
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
