package check

import (
	"fmt"
	"strings"

	"github.com/Ollornog/kinfile/internal/i18n"
	"github.com/Ollornog/kinfile/internal/model"
)

// Report renders findings as Markdown, grouped by severity, then by kind and record.
// The output is deterministic (no timestamps) so it can be kept under version control.
func Report(a *model.Archive, fs []Finding) string {
	lang := a.Config.Lang
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s\n\n", i18n.T(lang, "report.title"), a.Config.Title)
	fmt.Fprintf(&b, "%s\n\n", i18n.T(lang, "report.intro"))
	n := Count(fs)
	fmt.Fprintf(&b, "**%s:** ", i18n.T(lang, "report.total"))
	for s := Error; s <= Notice; s++ {
		if s > Error {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "%s %s: %d", s.Symbol(), i18n.T(lang, "sev."+s.Key()), n[s])
	}
	b.WriteString("\n")
	if len(fs) == 0 {
		fmt.Fprintf(&b, "\n%s\n", i18n.T(lang, "report.none"))
		return b.String()
	}
	for s := Error; s <= Notice; s++ {
		if n[s] == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s %s (%d)\n", s.Symbol(), i18n.T(lang, "sev."+s.Key()), n[s])
		lastKind, lastRec := "", "-"
		for _, f := range fs {
			if f.Severity != s {
				continue
			}
			if f.Kind != lastKind {
				fmt.Fprintf(&b, "\n### %s\n", i18n.T(lang, "group."+f.Kind))
				lastKind, lastRec = f.Kind, "-"
			}
			rec := f.ID + "|" + f.Path
			if rec != lastRec {
				fmt.Fprintf(&b, "\n#### %s\n\n", recordHeading(a, f))
				lastRec = rec
			}
			fmt.Fprintf(&b, "- %s %s\n", s.Symbol(), mdEscape(f.Message))
		}
	}
	return b.String()
}

func recordHeading(a *model.Archive, f Finding) string {
	label := f.Path
	switch f.Kind {
	case "person":
		if p := a.Person(f.ID); p != nil {
			label = f.ID + " " + p.SortName()
		}
	case "family":
		if fam := a.Family(f.ID); fam != nil {
			names := make([]string, 0, 2)
			for _, id := range fam.Partners {
				if p := a.Person(id); p != nil {
					names = append(names, p.DisplayName())
				} else {
					names = append(names, id)
				}
			}
			label = f.ID + " " + strings.Join(names, " & ")
		}
	case "source":
		if s := a.Source(f.ID); s != nil {
			label = f.ID + " " + s.Title
		}
	}
	if f.Path == "" {
		return mdEscape(label)
	}
	return fmt.Sprintf("[%s](<%s>)", mdEscape(label), f.Path)
}

// mdEscape escapes characters that would start Markdown links or emphasis in report lines.
func mdEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "*", `\*`, "<", `\<`, "`", "\\`")
	return r.Replace(s)
}
