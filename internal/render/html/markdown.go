package html

import (
	"bytes"
	"fmt"
	htmlstd "html"
	"html/template"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/Ollornog/kinfile/internal/linked"
	"github.com/Ollornog/kinfile/internal/model"
)

var md = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

const (
	privOpen  = "KINFILEPRIVATEOPEN"
	privClose = "KINFILEPRIVATECLOSE"
)

var privOpenRe = regexp.MustCompile(`<!--\s*private\s*-->`)
var privCloseRe = regexp.MustCompile(`<!--\s*/private\s*-->`)

// markdown renders a Markdown body. base is the archive-relative path of the file the body comes
// from (used to resolve relative links).
func (s *site) markdown(body, base string) template.HTML {
	// Private blocks are already gone in public output; internally they are framed and labelled.
	body = privOpenRe.ReplaceAllString(body, "\n\n"+privOpen+"\n\n")
	body = privCloseRe.ReplaceAllString(body, "\n\n"+privClose+"\n\n")
	var buf bytes.Buffer
	if err := md.Convert([]byte(body), &buf); err != nil {
		return template.HTML("<pre>" + template.HTMLEscapeString(body) + "</pre>")
	}
	out := buf.String()
	out = s.privateFrames(out)
	out = externalImages(out)
	out = s.rewriteURLs(out, base)
	if s.a.Public {
		out = s.withholdPaths(out, base)
	}
	out = s.textRefs(out)
	return template.HTML(out)
}

func (s *site) privateFrames(h string) string {
	po, pc := "<p>"+privOpen+"</p>", "<p>"+privClose+"</p>"
	label := `<div class="private-block"><p class="private-label">🔒 ` + template.HTMLEscapeString(s.t("ui.privblock")) + `</p>`
	if strings.Count(h, po) == strings.Count(h, privOpen) && strings.Count(h, pc) == strings.Count(h, privClose) {
		depth := 0
		var b strings.Builder
		for {
			io, ic := strings.Index(h, po), strings.Index(h, pc)
			if io < 0 && ic < 0 {
				break
			}
			if io >= 0 && (ic < 0 || io < ic) {
				b.WriteString(h[:io])
				b.WriteString(label)
				depth++
				h = h[io+len(po):]
			} else {
				b.WriteString(h[:ic])
				if depth > 0 {
					b.WriteString("</div>")
					depth--
				}
				h = h[ic+len(pc):]
			}
		}
		b.WriteString(h)
		for ; depth > 0; depth-- {
			b.WriteString("</div>")
		}
		return b.String()
	}
	// Markers inside lists or similar: show inline symbols instead of frames.
	mark := `<span class="private-inline">🔒 ` + template.HTMLEscapeString(s.t("ui.privblock")) + `</span>`
	h = strings.ReplaceAll(h, privOpen, mark)
	return strings.ReplaceAll(h, privClose, `<span class="private-inline">🔒</span>`)
}

var extImgRe = regexp.MustCompile(`<img src="([a-zA-Z][a-zA-Z0-9+.-]*:[^"]*)" alt="([^"]*)"[^>]*>`)

// externalImages turns images from other origins into plain links: nothing is loaded from third parties.
func externalImages(h string) string {
	return extImgRe.ReplaceAllString(h, `<a href="$1" rel="noopener noreferrer">🖼 $2</a>`)
}

var attrRe = regexp.MustCompile(`(href|src)="([^"]*)"`)
var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// rewriteURLs maps relative links in rendered Markdown to output pages or archive files and
// turns external images into plain links (nothing is loaded from third parties).
func (s *site) rewriteURLs(h, base string) string {
	h = attrRe.ReplaceAllStringFunc(h, func(m string) string {
		sub := attrRe.FindStringSubmatch(m)
		attr, raw := sub[1], htmlstd.UnescapeString(sub[2])
		// (goldmark already drops file: and other dangerous URLs from rendered links.)
		if schemeRe.MatchString(raw) {
			if attr == "src" && !strings.HasPrefix(raw, "data:") {
				return `data-blocked-src="` + template.HTMLEscapeString(raw) + `"`
			}
			return m
		}
		u, ok := s.linkURL(base, raw)
		if !ok {
			return m
		}
		if u == "" {
			return attr + `="#" data-withheld="1"`
		}
		return attr + `="` + template.HTMLEscapeString(u) + `"`
	})
	return h
}

// linkURL is the one place that decides where a link destination raw, written in the archive file base, leads in
// this edition. The HTML pages and the public GEDCOM (see PublicLinks) both ask it, so they withhold the same
// targets. ok is false for a destination that stays as written (a URL with a scheme, a fragment); u is "" for a
// withheld target. The public edition withholds every target outside the archive, every Markdown file without a
// public page, every file it does not publish, absolute paths and file: URLs (they name places on the author's
// machine).
func (s *site) linkURL(base, raw string) (u string, ok bool) {
	if s.a.Public && (strings.HasPrefix(raw, "/") || isFileURL(raw)) {
		return "", true
	}
	target, frag, ok := linked.Target(base, raw)
	if !ok {
		return "", false
	}
	if linked.Copied(target, s.a.Config.Dirs.Sources, s.a.Config.Dirs.Output) {
		u = s.linkedURL(target)
	}
	if u == "" {
		u = s.urlForArchivePath(target)
	}
	if u != "" && frag != "" {
		u += "#" + frag
	}
	return u, true
}

func isFileURL(raw string) bool { return strings.HasPrefix(strings.ToLower(raw), "file:") }

// PublicLinks returns the link decision of the public edition of a (see linkURL) for texts outside the HTML pages,
// such as the public GEDCOM: base is the archive file a text comes from. It returns nil for an archive that is not
// the public copy; the internal edition keeps its texts as written.
func PublicLinks(a *model.Archive) func(base, dest string) (string, bool) {
	if !a.Public {
		return nil
	}
	s := &site{a: a, lang: a.Config.Lang, copies: map[string]string{}, linked: map[string]string{},
		pageByPath: map[string]string{}, pageURL: map[*model.Page]string{}}
	s.mapPages()
	return s.linkURL
}

// withholdPaths rewrites plain-text paths (./… and ../…) in the text nodes of rendered Markdown by the link decision
// (linkURL), so a path written as text is withheld like a link to it.
func (s *site) withholdPaths(h, base string) string {
	resolve := func(dest string) (string, bool) { return s.linkURL(base, dest) }
	marker := s.t("ui.withheldlink")
	var b strings.Builder
	for len(h) > 0 {
		lt := strings.IndexByte(h, '<')
		if lt < 0 {
			lt = len(h)
		}
		text := htmlstd.UnescapeString(h[:lt])
		if r := linked.RewritePaths(text, resolve, "["+marker+"]"); r != text {
			b.WriteString(template.HTMLEscapeString(r))
		} else {
			b.WriteString(h[:lt])
		}
		h = h[lt:]
		gt := strings.IndexByte(h, '>')
		if gt < 0 {
			b.WriteString(h)
			break
		}
		b.WriteString(h[:gt+1])
		h = h[gt+1:]
	}
	return b.String()
}

// plain applies the link decision to a plain-text field (event value and note, citation, rights note, parent
// note): in the public edition a withheld path written as text becomes the marker. Such fields have no record file
// to resolve from in the public copy, so paths resolve from the archive root.
func (s *site) plain(text string) string {
	if !s.a.Public {
		return text
	}
	resolve := func(dest string) (string, bool) { return s.linkURL("", dest) }
	return linked.RewritePaths(text, resolve, "["+s.t("ui.withheldlink")+"]")
}

// urls returns the URLs of a source the edition shows: the public edition leaves out relative and absolute paths it
// withholds (a URL with a scheme stays).
func (s *site) urls(in []string) []string {
	if !s.a.Public {
		return in
	}
	var out []string
	for _, u := range in {
		if v, ok := s.linkURL("", u); !ok {
			out = append(out, u)
		} else if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// urlForArchivePath returns the output URL for an archive-relative path: a generated page for
// record and page files, a file link otherwise ("" if not available in this edition).
func (s *site) urlForArchivePath(rel string) string {
	if u, ok := s.pageByPath[rel]; ok {
		return u
	}
	if strings.HasSuffix(rel, ".md") {
		return ""
	}
	return s.fileURL(rel)
}

// textRefs replaces [P…]/[F…]/[Q…] references and [H]/[?] markers in text nodes.
func (s *site) textRefs(h string) string {
	var b strings.Builder
	skip := 0 // inside <a>, <code> or <pre>
	for len(h) > 0 {
		lt := strings.IndexByte(h, '<')
		if lt < 0 {
			lt = len(h)
		}
		text := h[:lt]
		if skip == 0 {
			text = s.replaceRefs(text)
		}
		b.WriteString(text)
		h = h[lt:]
		if h == "" {
			break
		}
		gt := strings.IndexByte(h, '>')
		if gt < 0 {
			b.WriteString(h)
			break
		}
		tag := h[:gt+1]
		lower := strings.ToLower(tag)
		switch {
		case strings.HasPrefix(lower, "<a ") || lower == "<a>" || strings.HasPrefix(lower, "<code") || strings.HasPrefix(lower, "<pre"):
			skip++
		case lower == "</a>" || lower == "</code>" || lower == "</pre>":
			if skip > 0 {
				skip--
			}
		}
		b.WriteString(tag)
		h = h[gt+1:]
	}
	return b.String()
}

var htmlRefRe = regexp.MustCompile(`\[([PFQ])(\d{4})(?::\s*([^\]<\n]*))?\]|\[H\]|\[\?\]`)

func (s *site) replaceRefs(text string) string {
	return htmlRefRe.ReplaceAllStringFunc(text, func(m string) string {
		switch m {
		case "[H]":
			return `<mark class="m-h" title="` + template.HTMLEscapeString(s.t("ui.mark.h")) + `">[H]</mark>`
		case "[?]":
			return `<mark class="m-q" title="` + template.HTMLEscapeString(s.t("ui.mark.q")) + `">[?]</mark>`
		}
		sub := htmlRefRe.FindStringSubmatch(m)
		id := sub[1] + sub[2]
		// The fragment was already HTML-escaped by the Markdown renderer.
		page := htmlstd.UnescapeString(sub[3])
		switch sub[1] {
		case "P":
			return string(s.personLink(id))
		case "F":
			return string(s.familyLink(id))
		default:
			return string(s.sourceLink(id, page))
		}
	})
}

// personLink renders a link to a person, or a placeholder for redacted persons.
func (s *site) personLink(id string) template.HTML {
	p := s.a.Person(id)
	if p == nil {
		return template.HTML(`<span class="ref-missing">` + template.HTMLEscapeString(s.t("ui.unknownref")+" "+id) + `</span>`)
	}
	if p.Redacted != "" {
		return template.HTML(`<span class="ref-redacted">` + template.HTMLEscapeString(s.t("ui."+p.Redacted)) + `</span>`)
	}
	years := s.lifeYears(p)
	label := p.DisplayName()
	if years != "" {
		label += " (" + years + ")"
	}
	return template.HTML(fmt.Sprintf(`<a class="ref-p" href="%s.html" title="%s">%s</a>`, id, id,
		template.HTMLEscapeString(label)))
}

func (s *site) familyLink(id string) template.HTML {
	f := s.a.Family(id)
	if f == nil {
		key := "ui.unknownref"
		if s.a.WithheldFamilies[id] {
			key = "ui.withheldfam"
			return template.HTML(`<span class="ref-redacted">` + template.HTMLEscapeString(s.t(key)) + `</span>`)
		}
		return template.HTML(`<span class="ref-missing">` + template.HTMLEscapeString(s.t(key)+" "+id) + `</span>`)
	}
	return template.HTML(fmt.Sprintf(`<a class="ref-f" href="%s.html" title="%s">%s</a>`, id, id,
		template.HTMLEscapeString(s.familyName(f))))
}

func (s *site) sourceLink(id, page string) template.HTML {
	src := s.a.Source(id)
	if src == nil {
		if s.a.WithheldSources[id] {
			return template.HTML(`<span class="ref-redacted">` + template.HTMLEscapeString(s.t("ui.withheld")) + `</span>`)
		}
		return template.HTML(`<span class="ref-missing">` + template.HTMLEscapeString(s.t("ui.unknownref")+" "+id) + `</span>`)
	}
	label := id
	if page != "" {
		label += ": " + page
	}
	return template.HTML(fmt.Sprintf(`<a class="ref-q" href="%s.html" title="%s">%s</a>`, id,
		template.HTMLEscapeString(src.Title), template.HTMLEscapeString(label)))
}

// sections extracts the bodies of "## <heading>" sections whose heading is one of names.
func sections(body string, names ...string) string {
	var b strings.Builder
	in := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ") {
			h := strings.ToLower(strings.TrimSpace(strings.TrimLeft(line, "#")))
			in = false
			for _, n := range names {
				if h == n {
					in = true
				}
			}
			continue
		}
		if in {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}
