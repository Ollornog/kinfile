package fsio

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func inode(t *testing.T, p string) uint64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Sys().(*syscall.Stat_t).Ino
}

func TestWriteFileOnlyWhenChanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "f.txt")
	cases := []struct {
		data    string
		changed bool
	}{
		{"hello world", true},    // new file
		{"hello world", false},   // same
		{"hello there", true},    // differs at the end
		{"hello", true},          // shorter
		{"hello and more", true}, // longer
		{"", true},               // empty
		{"", false},
		{"x", true},
	}
	for i, c := range cases {
		before := uint64(0)
		if _, err := os.Stat(p); err == nil {
			before = inode(t, p)
		}
		w := Written
		if err := WriteFile(p, []byte(c.data)); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(p)
		if err != nil || string(got) != c.data {
			t.Fatalf("case %d: content %q, %v", i, got, err)
		}
		if moved := inode(t, p) != before; moved != c.changed {
			t.Errorf("case %d (%q): replaced=%v, want %v", i, c.data, moved, c.changed)
		}
		if !c.changed && Written != w {
			t.Errorf("case %d: wrote %d bytes for unchanged content", i, Written-w)
		}
	}
	es, _ := os.ReadDir(filepath.Dir(p))
	if len(es) != 1 {
		t.Errorf("temporary files left behind: %v", es)
	}
}

// The content arrives in several chunks, the difference lies in a later one: the matching prefix is kept.
func TestCreateChunkedDifferenceAndAbort(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := WriteFile(p, []byte("aaaabbbbcccc")); err != nil {
		t.Fatal(err)
	}
	ino := inode(t, p)
	w, err := Create(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"aaaa", "bbXb", "cccc"} {
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	w.Abort()
	if b, _ := os.ReadFile(p); string(b) != "aaaabbbbcccc" || inode(t, p) != ino {
		t.Fatalf("abort changed the file: %q", b)
	}
	w, _ = Create(p)
	for _, c := range []string{"aaaa", "bbXb", "cccc"} {
		w.Write([]byte(c))
	}
	if err := w.Close(); err != nil || !w.Changed {
		t.Fatal(err, w.Changed)
	}
	if b, _ := os.ReadFile(p); string(b) != "aaaabbXbcccc" {
		t.Fatalf("content %q", b)
	}
	if es, _ := os.ReadDir(filepath.Dir(p)); len(es) != 1 {
		t.Errorf("temporary files left behind: %v", es)
	}
}
