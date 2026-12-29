package linked

import (
	"regexp"
	"strings"
)

// Resolve tells where a link destination leads in an edition: ok is false for a destination the edition keeps as
// written (an external URL, a fragment); otherwise out is the destination to write, or "" if the target is withheld.
type Resolve func(dest string) (out string, ok bool)

// inlineDest matches the destination part "](dest "title")" of an inline Markdown link or image.
var inlineDest = regexp.MustCompile(`\]\([ \t]*(<[^<>\n]*>|[^\s()<>]*(?:\([^\s()]*\)[^\s()<>]*)*)((?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'|\([^)\n]*\)))?[ \t]*)\)`)

// refDef matches a Markdown link reference definition "[label]: dest".
var refDef = regexp.MustCompile(`(?m)^( {0,3}\[[^\]\n]+\]:)[ \t]*(<[^<>\n]*>|\S+)(.*)$`)

// htmlAttr matches href and src attributes of raw HTML in a Markdown text.
var htmlAttr = regexp.MustCompile(`(?i)\b(href|src)\s*=\s*("[^"]*"|'[^']*')`)

// angled matches a path written in angle brackets: <../letters/a.pdf>.
var angled = regexp.MustCompile(`<(\.\.?/[^\s<>]*)>`)

// bare matches a path written as plain text that starts with ./ or ../ (the only plain-text paths that can be told
// from prose).
var bare = regexp.MustCompile(`(^|[\s(\["'])(\.\.?/[^\s)\]"'<>]*)`)

// RewriteMarkdown rewrites the destinations of all inline links and images, reference definitions, href and src
// attributes of raw HTML and plain-text paths (./… and ../…, also in angle brackets) in the Markdown source text by
// resolve. A withheld link or image keeps its text (an image its alt text), loses its destination and gets the
// marker; a withheld plain path becomes the marker. Destinations resolve keeps as written stay as they are.
func RewriteMarkdown(text string, resolve Resolve, marker string) string {
	text = rewriteInline(text, resolve, marker)
	text = refDef.ReplaceAllStringFunc(text, func(m string) string {
		sub := refDef.FindStringSubmatch(m)
		out, ok := resolve(unangle(sub[2]))
		switch {
		case !ok:
			return m
		case out == "":
			return sub[1] + " " + marker
		}
		return sub[1] + " " + out + sub[3]
	})
	text = htmlAttr.ReplaceAllStringFunc(text, func(m string) string {
		sub := htmlAttr.FindStringSubmatch(m)
		out, ok := resolve(sub[2][1 : len(sub[2])-1])
		switch {
		case !ok:
			return m
		case out == "":
			out = "#"
		}
		return sub[1] + `="` + out + `"`
	})
	return RewritePaths(text, resolve, marker)
}

// RewritePaths rewrites plain-text paths that start with ./ or ../ (also in angle brackets) by resolve: a withheld
// one becomes the marker, a published one its destination in the edition.
func RewritePaths(text string, resolve Resolve, marker string) string {
	text = angled.ReplaceAllStringFunc(text, func(m string) string {
		out, ok := resolve(m[1 : len(m)-1])
		switch {
		case !ok:
			return m
		case out == "":
			return marker
		}
		return "<" + out + ">"
	})
	return bare.ReplaceAllStringFunc(text, func(m string) string {
		sub := bare.FindStringSubmatch(m)
		// Punctuation at the end belongs to the sentence, not to the path.
		p := strings.TrimRight(sub[2], ".,;:!?")
		tail := sub[2][len(p):]
		if p == "" || p == "." || p == ".." {
			return m
		}
		out, ok := resolve(p)
		switch {
		case !ok:
			return m
		case out == "":
			return sub[1] + marker + tail
		}
		return sub[1] + out + tail
	})
}

func unangle(dest string) string {
	if strings.HasPrefix(dest, "<") && strings.HasSuffix(dest, ">") {
		return dest[1 : len(dest)-1]
	}
	return dest
}

// rewriteInline handles inline links and images. Nested ones (an image inside a link) are rewritten inside out.
func rewriteInline(text string, resolve Resolve, marker string) string {
	from := 0
	for {
		loc := inlineDest.FindStringSubmatchIndex(text[from:])
		if loc == nil {
			return text
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += from
			}
		}
		closeAt := loc[0]
		open := openBracket(text, closeAt)
		if open < 0 {
			from = loc[1]
			continue
		}
		start := open
		image := open > 0 && text[open-1] == '!'
		if image {
			start--
		}
		label := text[open+1 : closeAt]
		out, ok := resolve(unangle(text[loc[2]:loc[3]]))
		var repl string
		switch {
		case !ok:
			from = loc[1]
			continue
		case out == "":
			repl = strings.TrimSpace(label + " " + marker)
		default:
			repl = text[start:open] + "[" + label + "](" + out + text[loc[4]:loc[5]] + ")"
		}
		text = text[:start] + repl + text[loc[1]:]
		from = start + len(repl)
	}
}

// openBracket finds the "[" that the "]" at closeAt closes, or -1. Escaped brackets do not count.
func openBracket(text string, closeAt int) int {
	depth := 0
	for i := closeAt - 1; i >= 0; i-- {
		if i > 0 && text[i-1] == '\\' {
			continue
		}
		switch text[i] {
		case ']':
			depth++
		case '[':
			if depth == 0 {
				return i
			}
			depth--
		case '\n':
			if i > 0 && text[i-1] == '\n' { // a link does not span a blank line
				return -1
			}
		}
	}
	return -1
}
