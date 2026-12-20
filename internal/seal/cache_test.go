package seal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const rel = "sources/Q0001_1900_record/original/scan.jpg"

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// put writes an archive file and dates it an hour back, well outside the racy window.
func put(t *testing.T, root, name, content string, age time.Duration) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(file, when, when); err != nil {
		t.Fatal(err)
	}
}

// setMTime gives a file a fixed modification time.
func setMTime(t *testing.T, root, name string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), when, when); err != nil {
		t.Fatal(err)
	}
}

func mtime(t *testing.T, root, name string) time.Time {
	t.Helper()
	fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime()
}

// hashOnce opens the cache, hashes the files, saves and returns the hasher.
func hashOnce(t *testing.T, root string, full bool, names ...string) (*Hasher, []string) {
	t.Helper()
	h := NewHasher(root, full)
	var sums []string
	for _, n := range names {
		s, err := h.Hash(n)
		if err != nil {
			t.Fatal(err)
		}
		sums = append(sums, s)
	}
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	return h, sums
}

func readCache(t *testing.T, root string) cacheFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, CacheFile))
	if err != nil {
		t.Fatal(err)
	}
	var cf cacheFile
	if err := json.Unmarshal(b, &cf); err != nil {
		t.Fatal(err)
	}
	return cf
}

func TestCacheReusesUnchangedFile(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", time.Hour)
	h, s := hashOnce(t, root, false, rel)
	if h.Read != 1 || h.Reused != 0 || s[0] != sum("scan") {
		t.Fatalf("first run: read %d reused %d sum %s", h.Read, h.Reused, s[0])
	}
	h, s = hashOnce(t, root, false, rel)
	if h.Read != 0 || h.Reused != 1 || s[0] != sum("scan") {
		t.Errorf("second run: read %d reused %d sum %s, want the cached checksum without reading", h.Read, h.Reused, s[0])
	}
}

// The documented limit of the fast path: same size and same mtime is taken as unchanged, without reading.
func TestCacheTrustsSizeAndMTime(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", time.Hour)
	before := mtime(t, root, rel)
	hashOnce(t, root, false, rel)
	put(t, root, rel, "SCAN", 0)
	setMTime(t, root, rel, before)
	if _, s := hashOnce(t, root, false, rel); s[0] != sum("scan") {
		t.Errorf("fast path read the file although size and mtime are unchanged")
	}
	if h, s := hashOnce(t, root, true, rel); s[0] != sum("SCAN") || h.Read != 1 {
		t.Errorf("full: sum %s read %d, want the new content", s[0], h.Read)
	}
	// --full refreshed the cache: the next fast run knows the new content.
	if _, s := hashOnce(t, root, false, rel); s[0] != sum("SCAN") {
		t.Errorf("cache not refreshed by a full run")
	}
}

func TestCacheDetectsChangedSize(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", time.Hour)
	before := mtime(t, root, rel)
	hashOnce(t, root, false, rel)
	put(t, root, rel, "scan, longer", 0)
	setMTime(t, root, rel, before)
	if h, s := hashOnce(t, root, false, rel); s[0] != sum("scan, longer") || h.Read != 1 {
		t.Errorf("changed size: sum %s read %d, want the file read again", s[0], h.Read)
	}
}

func TestCacheDetectsChangedMTime(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", 2*time.Hour)
	hashOnce(t, root, false, rel)
	put(t, root, rel, "SCAN", time.Hour) // same size, other content, other mtime
	if h, s := hashOnce(t, root, false, rel); s[0] != sum("SCAN") || h.Read != 1 {
		t.Errorf("changed mtime: sum %s read %d, want the file read again", s[0], h.Read)
	}
}

func TestCacheNewAndDeletedFiles(t *testing.T) {
	root := t.TempDir()
	other := "sources/Q0002_1900_other/original/page.tif"
	put(t, root, rel, "scan", time.Hour)
	hashOnce(t, root, false, rel)
	put(t, root, other, "page", time.Hour)
	h, s := hashOnce(t, root, false, rel, other)
	if h.Read != 1 || h.Reused != 1 || s[1] != sum("page") {
		t.Errorf("new file: read %d reused %d sum %s", h.Read, h.Reused, s[1])
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
	h = NewHasher(root, false)
	if _, err := h.Hash(rel); err == nil {
		t.Error("deleted file answered from the cache")
	}
	if _, err := h.Hash(other); err != nil {
		t.Fatal(err)
	}
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	cf := readCache(t, root)
	if _, ok := cf.Files[rel]; ok || len(cf.Files) != 1 {
		t.Errorf("cache keeps the deleted file: %v", cf.Files)
	}
}

func TestCacheBrokenOrMissingReadsEverything(t *testing.T) {
	for name, content := range map[string]string{
		"missing":       "",
		"not json":      "{broken",
		"other version": `{"version": 99, "files": {"` + rel + `": {"size": 4, "mtime_ns": MTIME, "sha256": "` + sum("x") + `"}}}`,
		"bad checksum":  `{"version": 1, "files": {"` + rel + `": {"size": 4, "mtime_ns": MTIME, "sha256": "abc"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			put(t, root, rel, "scan", time.Hour)
			if content != "" {
				content = strings.Replace(content, "MTIME", strconv.FormatInt(mtime(t, root, rel).UnixNano(), 10), 1)
				if err := os.WriteFile(filepath.Join(root, CacheFile), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			h, s := hashOnce(t, root, false, rel)
			if h.Read != 1 || s[0] != sum("scan") {
				t.Errorf("read %d sum %s, want a full read", h.Read, s[0])
			}
			if cf := readCache(t, root); cf.Version != cacheVersion || cf.Files[rel].SHA256 != sum("scan") {
				t.Errorf("cache not rewritten: %+v", cf)
			}
		})
	}
}

// A file written just now could change again within the same timestamp tick: it is hashed but not remembered.
func TestCacheSkipsRecentlyModifiedFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", 0)
	hashOnce(t, root, false, rel)
	if h, _ := hashOnce(t, root, false, rel); h.Read != 1 {
		t.Errorf("a file modified within the racy window was taken from the cache")
	}
	if _, err := os.Stat(filepath.Join(root, CacheFile)); err == nil {
		if cf := readCache(t, root); len(cf.Files) != 0 {
			t.Errorf("recently modified file cached: %v", cf.Files)
		}
	}
}

func TestCacheSaveWritesOnlyChanges(t *testing.T) {
	root := t.TempDir()
	put(t, root, rel, "scan", time.Hour)
	hashOnce(t, root, false, rel)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(root, CacheFile), old, old); err != nil {
		t.Fatal(err)
	}
	hashOnce(t, root, false, rel)
	if !mtime(t, root, CacheFile).Equal(old) {
		t.Error("unchanged cache written again")
	}
}
