package linked

import (
	"strings"
	"testing"
)

// resolveFor is a stand-in for the public edition's decision: URLs stay, "keep/…" is published under "out/…",
// everything else relative is withheld.
func resolveFor(dest string) (string, bool) {
	if schemeRe.MatchString(dest) || dest == "" || dest[0] == '#' {
		return "", false
	}
	if rest, ok := strings.CutPrefix(strings.TrimPrefix(dest, "./"), "keep/"); ok {
		return "out/" + rest, true
	}
	return "", true
}

func TestRewriteMarkdown(t *testing.T) {
	const m = "[withheld]"
	for _, c := range []struct{ in, want string }{
		{"A [letter](../../../folder/talking-name.pdf) here.", "A letter [withheld] here."},
		{"A [letter](<../../../folder/with space.pdf> \"title\") here.", "A letter [withheld] here."},
		{"![a photo](../../folder/photo.jpg)", "a photo [withheld]"},
		{"![](../../folder/photo.jpg)", "[withheld]"},
		{"[![photo](../x/a.jpg)](../x/b.pdf)", "photo [withheld] [withheld]"},
		{"[a (b) c](../x/f(1).pdf)", "a (b) c [withheld]"},
		{"[kept](keep/a.pdf#p2 'title')", "[kept](out/a.pdf#p2 'title')"},
		{"![kept](keep/a.jpg)", "![kept](out/a.jpg)"},
		{"[web](https://example.org/../a.pdf) and [top](#top)", "[web](https://example.org/../a.pdf) and [top](#top)"},
		{"[ref][1]\n\n[1]: ../folder/talking-name.pdf \"t\"", "[ref][1]\n\n[1]: [withheld]"},
		{"[1]: <keep/a.pdf>", "[1]: out/a.pdf"},
		{`<a href="../folder/talking-name.pdf">x</a> <img src='keep/a.jpg'>`, `<a href="#">x</a> <img src="out/a.jpg">`},
		{"see ../../../folder/talking-name.pdf, or (./talking-name.pdf)", "see [withheld], or ([withheld])"},
		{"see <../folder/talking-name.pdf> and ./keep/a.pdf", "see [withheld] and out/a.pdf"},
		{"plain text, and/or a/b, no path", "plain text, and/or a/b, no path"},
		{`\[not a link](../x.pdf)`, `\[not a link]([withheld])`},
	} {
		if got := RewriteMarkdown(c.in, resolveFor, m); got != c.want {
			t.Errorf("RewriteMarkdown(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}
