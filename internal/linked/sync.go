package linked

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Ollornog/kinfile/internal/fsio"
)

// ManifestFile lists, inside Dir, the size and modification time each copy's original had when it was copied.
const ManifestFile = ".kinfile-linked.json"

// manifestVersion is bumped when the format or the meaning of an entry changes; other versions are ignored.
const manifestVersion = 1

// racyWindow: an original modified this close to (or after) the start of the build is copied, but not remembered,
// so the next build copies it again. Coarse timestamps (whole seconds on many network and FUSE mounts) could
// otherwise hide a second write in the same tick. Same rule as the checksum cache.
const racyWindow = 2 * time.Second

type entry struct {
	Source string `json:"source"`
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime_ns"`
}

type manifest struct {
	Version int              `json:"version"`
	Files   map[string]entry `json:"files"`
}

// Stats counts what Sync did.
type Stats struct {
	Copied, Unchanged, Removed int
}

// Sync makes outDir/Dir hold exactly the copies listed in files (archive-relative original -> output-relative copy
// path from CopyPath). An original is copied only if its size or modification time differs from the last copy (or
// the copy is gone); everything else in outDir/Dir is removed. Nothing outside outDir/Dir is touched. An empty files
// map removes the folder.
func Sync(root, outDir string, files map[string]string) (Stats, error) {
	var st Stats
	dir := filepath.Join(outDir, Dir)
	if len(files) == 0 {
		if _, err := os.Lstat(dir); err == nil {
			st.Removed = countFiles(dir)
			return st, os.RemoveAll(dir)
		}
		return st, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return st, err
	}
	old := readManifest(dir)
	now := time.Now()
	next := manifest{Version: manifestVersion, Files: map[string]entry{}}
	keep := map[string]bool{ManifestFile: true}
	srcs := make([]string, 0, len(files))
	for src := range files {
		srcs = append(srcs, src)
	}
	sort.Strings(srcs)
	for _, src := range srcs {
		out := files[src]
		keep[filepath.FromSlash(out[len(Dir)+1:])] = true
		state, fi := Stat(root, src)
		if state != File {
			return st, &os.PathError{Op: "copy", Path: src, Err: errors.New("no longer a regular file")}
		}
		dst := filepath.Join(outDir, filepath.FromSlash(out))
		e := entry{Source: src, Size: fi.Size(), MTime: fi.ModTime().UnixNano()}
		if o, ok := old.Files[out]; ok && o == e && sameSize(dst, e.Size) {
			st.Unchanged++
			next.Files[out] = e
			continue
		}
		if err := copyFile(filepath.Join(root, filepath.FromSlash(src)), dst); err != nil {
			return st, err
		}
		st.Copied++
		if now.Sub(fi.ModTime()) >= racyWindow {
			next.Files[out] = e
		}
	}
	removed, err := prune(dir, keep)
	st.Removed = removed
	if err != nil {
		return st, err
	}
	b, err := json.Marshal(next)
	if err != nil {
		return st, err
	}
	return st, fsio.WriteFile(filepath.Join(dir, ManifestFile), b)
}

func readManifest(dir string) manifest {
	m := manifest{Files: map[string]entry{}}
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return m
	}
	var f manifest
	if json.Unmarshal(b, &f) != nil || f.Version != manifestVersion || f.Files == nil {
		return m
	}
	return f
}

func sameSize(file string, size int64) bool {
	fi, err := os.Lstat(file)
	return err == nil && fi.Mode().IsRegular() && fi.Size() == size
}

// prune removes every file below dir whose dir-relative path is not in keep, then the folders left empty.
func prune(dir string, keep map[string]bool) (int, error) {
	removed := 0
	var dirs []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if !keep[rel] {
			removed++
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		return removed, err
	}
	// Deepest first; a folder that still holds a kept copy stays.
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, d := range dirs {
		if es, err := os.ReadDir(d); err == nil && len(es) == 0 {
			if err := os.Remove(d); err != nil {
				return removed, err
			}
		}
	}
	return removed, nil
}

func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != ManifestFile {
			n++
		}
		return nil
	})
	return n
}

// copyFile copies src to dst through a temporary file in the same folder, so an interrupted build never leaves a
// half-written copy under the final name.
func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".kinfile-copy-*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
