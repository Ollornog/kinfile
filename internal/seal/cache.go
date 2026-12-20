package seal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// CacheFile is the checksum cache in the archive root. It is a plain cache: deleting it only costs one full read
// of every original. The leading dot keeps it out of every folder scan and out of both editions.
const CacheFile = ".kinfile-hashcache.json"

// cacheVersion is bumped when the format or the meaning of an entry changes; other versions are ignored.
const cacheVersion = 1

// racyWindow: a file modified this close to (or after) the start of its hashing is not cached. On file systems with
// coarse timestamps (whole seconds on many network and FUSE mounts) a second write in the same tick would leave
// size and mtime unchanged, so such a hash is never trusted later.
const racyWindow = 2 * time.Second

type cacheEntry struct {
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime_ns"`
	SHA256 string `json:"sha256"`
}

type cacheFile struct {
	Version int                   `json:"version"`
	Files   map[string]cacheEntry `json:"files"`
}

// Hasher computes SHA-256 checksums of archive files and remembers them with the file's size and modification time.
//
// Without Full, a file whose size and mtime match its cache entry is not read again: its cached checksum is used.
// This finds every change that alters size or mtime (edits, replaced scans, files overwritten by a sync), but not a
// change that keeps both (silent corruption on disk, or an edit whose mtime was put back). Full reads every file.
type Hasher struct {
	root string
	full bool
	old  map[string]cacheEntry
	used map[string]cacheEntry
	now  func() time.Time
	// Read counts the files whose content was read, Reused the files answered from the cache.
	Read, Reused int
}

// NewHasher opens the cache of the archive at root. A missing, unreadable or foreign cache counts as empty, so every
// file is read. With full the cache is not consulted, but it is refreshed by Save.
func NewHasher(root string, full bool) *Hasher {
	h := &Hasher{root: root, full: full, old: map[string]cacheEntry{}, used: map[string]cacheEntry{}, now: time.Now}
	if full {
		return h
	}
	b, err := os.ReadFile(filepath.Join(root, CacheFile))
	if err != nil {
		return h
	}
	var cf cacheFile
	if json.Unmarshal(b, &cf) != nil || cf.Version != cacheVersion {
		return h
	}
	for name, e := range cf.Files {
		if len(e.SHA256) == 64 {
			h.old[name] = e
		}
	}
	return h
}

// Hash returns the hex SHA-256 of the archive file rel (slash separated, relative to the root).
func (h *Hasher) Hash(rel string) (string, error) {
	file := filepath.Join(h.root, filepath.FromSlash(rel))
	before, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if e, ok := h.old[rel]; ok && !h.full && e.Size == before.Size() && e.MTime == before.ModTime().UnixNano() {
		h.used[rel] = e
		h.Reused++
		return e.SHA256, nil
	}
	start := h.now()
	sum, err := HashFile(file)
	if err != nil {
		return "", err
	}
	h.Read++
	// The entry carries the size and mtime from before the read: a write during the read that changes either is
	// caught by the next run. Only a file last written well before the read is remembered.
	if before.ModTime().Before(start.Add(-racyWindow)) {
		h.used[rel] = cacheEntry{Size: before.Size(), MTime: before.ModTime().UnixNano(), SHA256: sum}
	}
	return sum, nil
}

// Save writes the cache with the files hashed since NewHasher; entries of files not asked for are dropped (the
// callers ask for every original of the archive). Nothing is written if the cache would not change.
func (h *Hasher) Save() error {
	if !h.full && len(h.used) == len(h.old) {
		same := true
		for k, v := range h.used {
			if h.old[k] != v {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	b, err := json.MarshalIndent(cacheFile{Version: cacheVersion, Files: h.used}, "", " ")
	if err != nil {
		return err
	}
	file := filepath.Join(h.root, CacheFile)
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}
