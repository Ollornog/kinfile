package check

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Ollornog/kinfile/internal/load"
)

const p1 = `---
id: P0001
name: {given: Karl, surname: Muster}
sex: m
living: false
events:
  - {type: birth, date: 1900-01-02, place: Adorf, sources: ["Q0001: S. 1"]}
  - {type: death, date: 1970, place: Adorf, sources: [Q0001]}
---
Text about [P0002] and [F0001], see [Q0001: S. 2].
`

const maxAlt = "---\nid: P0004\nname: {given: Max, surname: Alt}\nliving: false\nparents: [{id: P0001, sources: [Q0001]}]\nevents:\n  - {type: birth, date: 1880, place: Cdorf, sources: [Q0001]}\n  - {type: death, date: 1950, place: Cdorf, sources: [Q0001]}\n---\n"

const p2 = `---
id: P0002
name: {given: Anna, surname: Muster, birth_surname: Beispiel}
sex: f
living: false
events:
  - {type: birth, date: 1902~, place: Bdorf, sources: [Q0001]}
  - {type: death, date: ..1980, place: Adorf, sources: [Q0001]}
---
`

const p3 = `---
id: P0003
name: {given: Max, surname: Muster}
sex: m
living: true
parents: [{id: P0001, sources: [Q0001]}, {id: P0002, type: adoptive, sources: [Q0001], status: probable}]
events:
  - {type: birth, date: 1930/1931, place: Adorf, sources: [Q0001]}
---
`

const f1 = `---
id: F0001
partners: [P0001, P0002]
type: marriage
events:
  - {type: marriage, date: 1925-05-05, place: Adorf, sources: [Q0001]}
---
`

const q1 = `---
id: Q0001
title: Kirchenbuch Adorf
kind: church-record
date: 1925
urls: ["https://example.org/kb"]
quality: {source: original, information: primary}
people: [P0001, P0002, P0003]
---
`

func baseline() map[string]string {
	return map[string]string{
		"kinfile.yaml": "lang: en\nlint:\n  forbidden_chars: [\"\\u2013\"]\n",
		"people/P0001_muster-karl_1900-1970/index.md":         p1,
		"people/P0002_beispiel-anna_1902-x/index.md":          p2,
		"people/P0003_muster-max_1930-/index.md":              p3,
		"families/F0001_muster-beispiel.md":                   f1,
		"sources/Q0001_1925_kirchenbuch-adorf/index.md":       q1,
		"research/diary.md":                                   "# Diary\n\nAsked about [P0001].\n",
		"sources/Q0001_1925_kirchenbuch-adorf/excerpts/a.txt": "excerpt",
	}
}

func writeArchive(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		if content == "\x00delete" {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runCheck(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	r, err := load.Load(writeArchive(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return Run(r)
}

func codes(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	sort.Strings(out)
	return out
}

func TestBaselineIsClean(t *testing.T) {
	if fs := runCheck(t, baseline()); len(fs) != 0 {
		for _, f := range fs {
			t.Errorf("unexpected finding %s %s: %s", f.Code, f.Path, f.Message)
		}
	}
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Each case changes the clean baseline so that exactly the named rule fires.
func TestRules(t *testing.T) {
	rep := func(s, old, new string) string {
		if !strings.Contains(s, old) {
			panic("fixture does not contain " + old)
		}
		return strings.Replace(s, old, new, 1)
	}
	origDir := "sources/Q0001_1925_kirchenbuch-adorf/original/"
	tests := []struct {
		name     string
		change   map[string]string
		want     string
		severity Severity
	}{
		{"broken yaml", map[string]string{"people/P0003_muster-max_1930-/index.md": "---\nid: [P0003\n---\n",
			"sources/Q0001_1925_kirchenbuch-adorf/index.md": rep(q1, "P0002, P0003", "P0002")}, "yaml_invalid", Error},
		{"duplicate id", map[string]string{"sources/Q0002_1925_kirchenbuch-adorf/index.md": q1}, "duplicate_id", Error},
		{"unknown parent", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "{id: P0002,", "{id: P0009,")}, "unknown_ref", Error},
		{"parent without source", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "{id: P0001, sources: [Q0001]}", "P0001")}, "parent_no_source", Evidence},
		{"unknown source in parent link", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "{id: P0001, sources: [Q0001]}", "{id: P0001, sources: [Q0042]}")}, "unknown_ref", Error},
		{"invalid parent status", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "status: probable", "status: proven")}, "invalid_value", Error},
		{"unknown partner", map[string]string{"families/F0001_muster-x.md": rep(f1, "P0001, P0002", "P0001, P0008"),
			"families/F0001_muster-beispiel.md": "\x00delete"}, "unknown_ref", Error},
		{"unknown source in event", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "sources: [Q0001]", "sources: [Q0001, Q0042]")}, "unknown_ref", Error},
		{"unknown person in source", map[string]string{"sources/Q0001_1925_kirchenbuch-adorf/index.md": rep(q1, "P0003]", "P0003, P0077]")}, "unknown_ref", Error},
		{"unknown ref in text", map[string]string{"research/diary.md": "Asked about [Q0099: p. 3].\n"}, "unknown_ref_text", Error},
		{"missing index", map[string]string{"people/P0004_empty/notes.txt": "x"}, "missing_index", Error},
		{"invalid citation", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "sources: [Q0001]", "sources: [Q0001, Kirchenbuch]")}, "bad_citation", Error},
		{"unknown event type", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: graduation, sources: [Q0001]}")}, "unknown_event_type", Error},
		{"family event in person", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: marriage, sources: [Q0001]}")}, "family_event_person", Error},
		{"invalid date", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "{type: birth,", "{type: residence, date: 1950-02-30, sources: [Q0001]}\n  - {type: birth,")}, "invalid_date", Error},
		{"invalid value", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "sex: m", "sex: male")}, "invalid_value", Error},
		{"original modified", map[string]string{origDir + "scan.png": "changed", origDir + "SHA256SUMS": sha("original") + "  scan.png\n"}, "original_modified", Error},
		{"original missing", map[string]string{origDir + "scan.png": "original", origDir + "SHA256SUMS": sha("original") + "  scan.png\n" + sha("gone") + "  gone.png\n"}, "original_missing", Error},
		{"no birth", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "{type: birth, date: 1930/1931, place: Adorf, sources: [Q0001]}", "{type: baptism, date: 1931, sources: [Q0001]}"),
			"people/P0003_muster-max_x-/index.md": "\x00delete"}, "missing_event", Evidence},
		{"no death although deceased", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "living: true", "living: false"),
			"people/P0003_muster-max_1930-x/index.md": "\x00delete"}, "missing_event", Evidence},
		{"no marriage", map[string]string{"families/F0001_muster-beispiel.md": rep(f1, "type: marriage, date", "type: engagement, date")}, "missing_event", Evidence},
		{"event without source", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: occupation, value: Baker}")}, "no_source", Evidence},
		{"required event without source", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "place: Adorf, sources: [Q0001]}", "place: Adorf}"),
			"sources/Q0001_1925_kirchenbuch-adorf/index.md": rep(q1, "P0002, P0003", "P0002")}, "no_source", Evidence},
		{"birth without date", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "date: 1930/1931, ", "")}, "missing_date", Evidence},
		{"birth without place", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "place: Adorf, ", "")}, "missing_place", Evidence},
		{"conflict without preferred", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: birth, date: 1932, place: Bdorf, sources: [Q0001]}")}, "conflict", Notice},
		{"two preferred", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:\n  - {type: birth, date: 1930/1931, place: Adorf, sources: [Q0001]}",
			"events:\n  - {type: birth, date: 1930/1931, place: Adorf, sources: [Q0001], preferred: true}\n  - {type: birth, date: 1930, place: Adorf, sources: [Q0001], preferred: true}")}, "multiple_preferred", Notice},
		{"folder name outdated", map[string]string{"people/P0003_max_1930-/index.md": p3, "people/P0003_muster-max_1930-/index.md": "\x00delete"}, "name_mismatch", Notice},
		{"source without file or url", map[string]string{"sources/Q0001_1925_kirchenbuch-adorf/index.md": rep(q1, `urls: ["https://example.org/kb"]`, ""),
			"sources/Q0001_1925_kirchenbuch-adorf/excerpts/a.txt": "\x00delete"}, "source_no_file", Notice},
		{"orphan", map[string]string{"people/P0004_waise-otto_1950-/index.md": "---\nid: P0004\nname: {given: Otto, surname: Waise}\nliving: true\nevents:\n  - {type: birth, date: 1950, place: Cdorf, sources: [Q0001]}\n---\n"}, "orphan", Notice},
		{"listed but not cited", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "sources: [Q0001]", "sources: [Q0002]"),
			"sources/Q0002_1930_taufe/index.md": "---\nid: Q0002\ntitle: Taufe\nkind: church-record\ndate: 1930\nurls: [\"https://example.org\"]\npeople: [P0003]\n---\n"}, "not_cited", Notice},
		{"forbidden char", map[string]string{"research/diary.md": "# Diary\n\n1900 – 1970\n"}, "forbidden_char", Notice},
		{"originals without checksums", map[string]string{origDir + "scan.png": "original"}, "no_sums", Notice},
		{"new original not sealed", map[string]string{origDir + "scan.png": "original", origDir + "new.png": "new", origDir + "SHA256SUMS": sha("original") + "  scan.png\n"}, "unsealed", Notice},
		{"other without label", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: other, sources: [Q0001]}")}, "other_no_label", Notice},
		{"first name shared with visible person", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": rep(p1, "Text about", "Max visited. Text about"),
			"people/P0004_alt-max_1880-1950/index.md": maxAlt}, "first_name_public", Notice},
		{"names map with unknown person", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": rep(p1, "living: false", "living: false\nnames: {Max: P0099}")}, "unknown_ref", Error},
		{"name next to visible namesake's reference elsewhere is no excuse", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": rep(p1, "Text about", "Max [P0004] came. Later Max left. Text about"),
			"people/P0004_alt-max_1880-1950/index.md": maxAlt}, "first_name_public", Notice},
		{"root person missing", map[string]string{"kinfile.yaml": "root_person: P0999\n"}, "root_person", Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := baseline()
			for k, v := range tt.change {
				files[k] = v
			}
			fs := runCheck(t, files)
			found := false
			for _, f := range fs {
				if f.Code == tt.want {
					found = true
					if f.Severity != tt.severity {
						t.Errorf("severity = %v, want %v", f.Severity, tt.severity)
					}
				}
			}
			if !found {
				t.Errorf("rule %s did not fire; got %v", tt.want, codes(fs))
			}
		})
	}
}

// Negative cases: situations that look similar but must not produce the finding.
func TestRulesNegative(t *testing.T) {
	rep := strings.Replace
	tests := []struct {
		name   string
		change map[string]string
		absent string
	}{
		{"living person needs no death", nil, "missing_event"},
		{"unknown living needs no death", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "living: true", "living: unknown", 1)}, "missing_event"},
		{"partnership needs no marriage", map[string]string{"families/F0001_muster-beispiel.md": rep(rep(f1, "type: marriage\n", "type: partnership\n", 1), "type: marriage,", "type: engagement,", 1)}, "missing_event"},
		{"conflict resolved by preferred", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: birth, date: 1932, place: Bdorf, sources: [Q0001], preferred: true}", 1)}, "conflict"},
		{"two residences are no conflict", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "events:", "events:\n  - {type: residence, date: 1950, sources: [Q0001]}\n  - {type: residence, date: 1960, sources: [Q0001]}", 1)}, "conflict"},
		{"parent link with source", nil, "parent_no_source"},
		{"first name only of hidden person (redacted, no notice)", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": strings.Replace(p1, "Text about", "Max visited. Text about", 1)}, "first_name_public"},
		{"names map to nobody", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": rep(p1, "living: false", "living: false\nnames: {Max: \"-\"}", 1)}, "unknown_ref"},
		{"names map decides", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": strings.Replace(strings.Replace(p1, "Text about", "Max visited. Text about", 1), "living: false", "living: false\nnames: {Max: P0004}", 1),
			"people/P0004_alt-max_1880-1950/index.md": maxAlt}, "first_name_public"},
		{"text refers to visible namesake", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": strings.Replace(p1, "Text about", "Max [P0004] visited. Text about", 1),
			"people/P0004_alt-max_1880-1950/index.md": maxAlt}, "first_name_public"},
		{"citation with page is valid", map[string]string{"people/P0003_muster-max_1930-/index.md": rep(p3, "sources: [Q0001]", `sources: ["Q0001: Taufbuch S. 4, Nr. 7"]`, 1)}, "bad_citation"},
		{"source cited only via family event", map[string]string{"people/P0001_muster-karl_1900-1970/index.md": rep(rep(p1, `"Q0001: S. 1"`, `"Q0002"`, 1), "sources: [Q0001]", "sources: [Q0002]", 1),
			"sources/Q0002_1950_x/index.md": "---\nid: Q0002\ntitle: X\nkind: index\ndate: 1950\nurls: [\"https://example.org\"]\npeople: [P0001]\n---\n"}, "not_cited"},
		{"en dash only in config", map[string]string{"kinfile.yaml": "lang: en\ntitle: \"A – B\"\nlint:\n  forbidden_chars: [\"\\u2013\"]\n"}, "forbidden_char"},
		{"sealed originals ok", map[string]string{"sources/Q0001_1925_kirchenbuch-adorf/original/scan.png": "original",
			"sources/Q0001_1925_kirchenbuch-adorf/original/SHA256SUMS": sha("original") + "  scan.png\n"}, "original_modified"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := baseline()
			for k, v := range tt.change {
				files[k] = v
			}
			for _, f := range runCheck(t, files) {
				if f.Code == tt.absent {
					t.Errorf("unexpected %s: %s", f.Code, f.Message)
				}
			}
		})
	}
}

func TestReportGroupsAndSummary(t *testing.T) {
	files := baseline()
	files["people/P0003_muster-max_1930-/index.md"] = strings.Replace(p3, "events:", "events:\n  - {type: occupation, value: Baker}\n  - {type: graduation, sources: [Q0001]}", 1)
	r, err := load.Load(writeArchive(t, files))
	if err != nil {
		t.Fatal(err)
	}
	fs := Run(r)
	rep := Report(r.Archive, fs)
	for _, want := range []string{
		"**Summary:** ❌ Error: 1 · ⚠️ Evidence missing: 1 · ℹ️ Notice: 0",
		"## ❌ Error (1)", "## ⚠️ Evidence missing (1)", "### People",
		"#### [P0003 Muster, Max](<people/P0003_muster-max_1930-/index.md>)",
		"- ❌ Unknown event type \"graduation\"", "- ⚠️ Occupation without source",
	} {
		if !strings.Contains(rep, want) {
			t.Errorf("report lacks %q:\n%s", want, rep)
		}
	}
	if !HasErrors(fs) {
		t.Error("HasErrors = false")
	}
}

func TestPlaceCoordsNotice(t *testing.T) {
	// Without a gazetteer the archive does not use the map: no notices.
	for _, f := range runCheck(t, baseline()) {
		if f.Code == "place_no_coords" {
			t.Errorf("notice without gazetteer: %s", f.Message)
		}
	}
	files := baseline()
	files["kinfile.yaml"] += "places:\n  Adorf: {lat: 50, lon: 8}\n"
	var got []Finding
	for _, f := range runCheck(t, files) {
		if f.Code == "place_no_coords" {
			got = append(got, f)
		}
	}
	// Bdorf is named in an event and not in the gazetteer; Adorf is.
	if len(got) != 1 {
		t.Fatalf("want 1 notice, got %d: %+v", len(got), got)
	}
	if f := got[0]; f.Severity != Notice || f.Kind != "other" || !strings.Contains(f.Message, "Bdorf") {
		t.Errorf("unexpected finding: %+v", f)
	}
}
