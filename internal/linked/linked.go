// Package linked handles Markdown links from archive texts to files the edition does not render itself.
//
// Records may link an original that lives in a folder next to the archive instead of keeping a copy in it, for
// example `[letter](../../../letters/1923.pdf)`, and pages may link a file inside the archive that is no page, such as
// a transcript in the research folder. The internal edition copies such files into its own folder (Dir), so it is
// complete on its own: offline by double click and on a web server without the neighbouring folders or the archive
// (see Copied for which targets). The public edition never copies them; its renderer withholds the link like any
// file it does not publish.
package linked

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Dir is the folder of the internal edition that holds the copies of linked files (see Copied).
const Dir = "linked"

// State tells what a link target points at.
type State int

// States of a link target.
const (
	// File is a regular file: it is copied.
	File State = iota
	// Folder is a directory: it is not copied, the link stays as written.
	Folder
	// Missing does not exist: the link stays as written.
	Missing
	// Special is a symbolic link, device, socket or pipe: it is not copied, the link stays as written.
	Special
)

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// Target resolves the link destination dest, written in the archive file base (archive-relative, slash form), to
// an archive-relative, cleaned path without fragment. ok is false for destinations that are no relative file link:
// empty, a fragment only, an absolute path or a URL with a scheme (http:, mailto:, file: …).
func Target(base, dest string) (rel, frag string, ok bool) {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") || schemeRe.MatchString(dest) {
		return "", "", false
	}
	target, frag, _ := strings.Cut(dest, "#")
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	return path.Clean(path.Join(path.Dir(base), target)), frag, true
}

// Outside reports whether an archive-relative, cleaned path leaves the archive root.
func Outside(rel string) bool { return rel == ".." || strings.HasPrefix(rel, "../") }

// Copied reports whether the internal edition copies the target of a link into Dir if it is a regular file (see
// Stat). rel is archive-relative and cleaned (see Target); stay are archive-relative folders whose files are never
// copied (the sources folder, whose originals are large and are provided next to the edition, and the output
// folder). Copied are every target outside the archive root and every target inside it that is no Markdown file
// (those are pages or withheld) and not below a folder in stay. Links to the other files keep pointing into the
// archive.
func Copied(rel string, stay ...string) bool {
	if Outside(rel) {
		return true
	}
	if rel == "." || strings.HasSuffix(rel, ".md") {
		return false
	}
	for _, d := range stay {
		if d = path.Clean(d); rel == d || strings.HasPrefix(rel, d+"/") {
			return false
		}
	}
	return true
}

// Stat tells what the archive-relative path rel points at. It does not follow a symbolic link at the end of the path:
// a linked symlink is Special and never copied, so a file can only be published by linking it under its real path.
// Folders on the way (including the archive root and the neighbouring folder) may be symbolic links; they are part
// of the path the author wrote.
func Stat(root, rel string) (State, os.FileInfo) {
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	switch {
	case err != nil:
		return Missing, nil
	case fi.IsDir():
		return Folder, fi
	case fi.Mode().IsRegular():
		return File, fi
	}
	return Special, fi
}

// CopyPath returns the output-relative path of the copy of the linked file rel: "linked/<hash>/<file name>". The hash
// is the first 12 hex digits of the SHA-256 of rel, so two files of the same name from different folders do not
// collide, the same file always gets the same path, and the original name stays readable (also as download name).
// rel is relative to the archive root, so the path does not depend on where the archive is stored.
func CopyPath(rel string) string {
	sum := sha256.Sum256([]byte(rel))
	return Dir + "/" + hex.EncodeToString(sum[:])[:12] + "/" + path.Base(rel)
}

var md = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

// Destinations returns the destinations of all Markdown links and images in body, in order.
func Destinations(body []byte) []string {
	var out []string
	doc := md.Parser().Parse(text.NewReader(body))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			out = append(out, string(v.Destination))
		case *ast.Image:
			out = append(out, string(v.Destination))
		}
		return ast.WalkContinue, nil
	})
	return out
}
