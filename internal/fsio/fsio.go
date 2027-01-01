// Package fsio opens the files kinfile reads in bulk (originals and their copies). It exists so that a test can
// count the reads: the public edition must read each shared original once, which matters on a slow mount.
package fsio

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
)

// Open opens a file for reading. Tests replace it to count reads; production code never does.
var Open = os.Open

// Create returns a writer for path that writes only if the content differs from what the file already holds.
// It compares the bytes as they arrive; while they are equal nothing is written. At the first difference (or if
// the new content is shorter or longer) the bytes matched so far are copied from the old file into a temporary
// file next to path, the rest follows, and Close renames it over path. So an unchanged file keeps its inode and
// modification time, and a changed one is replaced atomically. A file that does not exist yet is created.
func Create(path string) (*Writer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	w := &Writer{path: path}
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
		if w.old, err = os.Open(path); err != nil {
			return nil, err
		}
	} else if err == nil {
		// A folder or link is in the way: replace it (the rename below fails for a non-empty folder).
		w.diverged = true
	} else {
		w.diverged = true
	}
	if w.diverged {
		if err := w.startTemp(); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// Writer is the result of Create.
type Writer struct {
	path     string
	old      *os.File
	tmp      *os.File
	matched  int64
	diverged bool
	buf      []byte
	// Changed tells after Close whether the file was (re)written.
	Changed bool
}

// Written counts the bytes written to files by this package (for tests and measurements).
var Written int64

func (w *Writer) startTemp() error {
	tmp, err := os.CreateTemp(filepath.Dir(w.path), ".kinfile-tmp-*")
	if err != nil {
		return err
	}
	w.tmp = tmp
	return nil
}

func (w *Writer) diverge() error {
	w.diverged = true
	if err := w.startTemp(); err != nil {
		return err
	}
	if w.old != nil && w.matched > 0 {
		if _, err := w.old.Seek(0, io.SeekStart); err != nil {
			return err
		}
		n, err := io.CopyN(w.tmp, w.old, w.matched)
		Written += n
		if err != nil {
			return err
		}
	}
	return nil
}

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	if !w.diverged {
		if cap(w.buf) < len(p) {
			w.buf = make([]byte, len(p))
		}
		b := w.buf[:len(p)]
		n, err := io.ReadFull(w.old, b)
		if err == nil && bytes.Equal(b, p) {
			w.matched += int64(n)
			return len(p), nil
		}
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return 0, err
		}
		// The matching prefix may end inside this chunk.
		k := 0
		for k < n && b[k] == p[k] {
			k++
		}
		w.matched += int64(k)
		if err := w.diverge(); err != nil {
			return 0, err
		}
		p = p[k:] // the matching head of this chunk was copied from the old file by diverge
		n, err = w.tmp.Write(p)
		Written += int64(n)
		return k + n, err
	}
	n, err := w.tmp.Write(p)
	Written += int64(n)
	return n, err
}

// Close finishes the file: unchanged content leaves it alone, anything else replaces it.
func (w *Writer) Close() error {
	if !w.diverged {
		var one [1]byte
		if n, _ := w.old.Read(one[:]); n == 0 {
			return w.old.Close() // same length, same bytes
		}
		if err := w.diverge(); err != nil { // the old file is longer
			return err
		}
	}
	if w.old != nil {
		w.old.Close()
	}
	if err := w.tmp.Close(); err != nil {
		os.Remove(w.tmp.Name())
		return err
	}
	if err := os.Chmod(w.tmp.Name(), 0o644); err != nil {
		os.Remove(w.tmp.Name())
		return err
	}
	if err := os.Rename(w.tmp.Name(), w.path); err != nil {
		os.Remove(w.tmp.Name())
		return err
	}
	w.Changed = true
	return nil
}

// Abort drops an unfinished file; the old content stays.
func (w *Writer) Abort() {
	if w.old != nil {
		w.old.Close()
	}
	if w.tmp != nil {
		w.tmp.Close()
		os.Remove(w.tmp.Name())
	}
}

// WriteFile is os.WriteFile that leaves an unchanged file alone (see Create).
func WriteFile(path string, data []byte) error {
	w, err := Create(path)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return err
	}
	return w.Close()
}
