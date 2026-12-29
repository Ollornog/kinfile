<p align="center"><img src="docs/kinfile.png" width="250" height="250" alt="kinfile logo"></p>
<h1 align="center">kinfile</h1>

<p align="center"><b>English</b> · <a href="i18n/README.de.md">Deutsch</a></p>

`kinfile` keeps a family history archive in plain Markdown files with YAML front matter and turns it into
a checked, browsable, shareable family tree.

- One **record** per person, family and source; sources live once and are cited by ID.
- `kinfile check` finds broken data, missing evidence and contradictions and writes a findings report.
- `kinfile build` renders a static website that works offline (double-click `index.html`), with an
  interactive tree (parents, children and siblings of every person open and close on their own, all at once, or the
  main line only; every partner stands beside the person, children and half siblings stand under the couple they
  descend from), person pages,
  sources with image viewer, timeline, places and open questions.
- `kinfile build --public` writes a **redacted** edition plus zip: living and private persons become
  placeholders, private passages, private events and locked sources are removed.
- `kinfile gedcom` exports GEDCOM 5.5.1 for other genealogy programs.

No database, no server, no network access. Everything the site needs is embedded; nothing is loaded
from third parties.

## Build

```sh
go build -o kinfile ./cmd/kinfile      # or: make build  (writes bin/kinfile)
make test lint                         # go test, gofmt, go vet
```

Dependencies: `gopkg.in/yaml.v3`, `github.com/yuin/goldmark`, the Go standard library.

## Commands

| Command | What it does |
|---|---|
| `kinfile check [dir] [--full]` | Load and check everything, write the report (`report_file`, default `FINDINGS.md`) into the archive root. Exit code 1 if there are errors. `--full` reads every sealed original instead of trusting the checksum cache. |
| `kinfile build [dir] [--public]` | Render HTML to `<output>/<output_internal>/` or `<output>/<output_public>/` (+ `.zip`). The internal edition copies linked files from outside the archive and from folders it does not render (such as research) into `linked/` (see Linked files). |
| `kinfile gedcom [dir] [--public]` | Write `<output>/kinfile.ged` or `<output>/kinfile-public.ged`. |
| `kinfile seal [dir] [--force] [--dry-run] [--full]` | Write `original/SHA256SUMS` per source. New files are added; changed or missing files are reported and only re-sealed with `--force`. `--full` reads every original instead of trusting the checksum cache. |
| `kinfile fix-names [dir] [--dry-run]` | Rename folders and files to `<ID>_<slug>`. |
| `kinfile new person\|family\|source [dir]` | Create the next free ID with a skeleton. |

`dir` defaults to the current directory. Flags may come before or after it.

## Archive layout

```
kinfile.yaml                      settings
people/P0016_<slug>/index.md      person record (+ photos/ or fotos/)
families/F0010_<slug>.md          couple: partners, marriage, divorce, story
sources/Q0101_<year>_<title>/     index.md, original/ (unchanged files + SHA256SUMS), excerpts/ or ausschnitt/
research/  context/               free Markdown pages (rendered; research is internal only)
output/                           generated
```

All folder names are configurable:

```yaml
title: Family archive
lang: en                 # en | de  (UI texts, report, date format)
root_person: P0016       # start of the tree
report_file: FINDINGS.md
output_internal: internal
output_public: public
dirs: {people: people, families: families, sources: sources, research: research,
       context: context, output: output, archive: archive}
lint:
  forbidden_chars: ["–", "—"]
places:                  # gazetteer for the map page, see "Map"
  Kleinweiler: {lat: 49.12, lon: 8.05}
```

### Person

```yaml
---
id: P0003
name: {given: Friedrich August, call: Fritz, surname: Brömmel, birth_surname: , aka: []}
                         # birth_surname, when given, is the name shown and sorted by (married name: surname)
sex: m                   # m | f | u
living: false            # false | true | unknown  (anything but false counts as living)
private: false
familysearch: ABCD-123
parents:                 # every link needs a source, like an event
  - id: P0007
    sources: ["Q0102: no. 12"]
    status: confirmed
  - id: P0100
    type: adoptive         # biological (default) | social | adoptive | foster | step
    sources: [Q0010]
    status: probable
    note: Raised her from 1912; a formal adoption is not on record.
events:
  - type: birth
    date: 1891-04-12
    place: Talheim
    sources: ["Q0001: no. 17"]
---
## Life / ## Hypotheses / ## Open questions / ## Research / ## Notes
```

Event types: `birth baptism confirmation death burial residence occupation education military religion
emigration immigration other` (persons), `engagement marriage separation divorce` (families).
Event fields: `type date place value sources status note preferred private label`.

Dates: `1893-01-01`, `1893-01`, `1893`, `1918~` (about), `..1945` (before), `1945..` (after),
`1918/1919` (one of), `1930..1932` (between). A range end may be approximate: `2020~..` (after about 2020).
Folder names only carry exact, about and one-of years; open or bounded ranges give `x`.

Status: `confirmed` (a source states it), `probable` (sources agree, none states it outright), `reported`
(family tradition, secondary), `hypothesis`, `uncertain`; derived from the sources if missing. The same fields
apply to parent links; a link without a source is reported as missing evidence.
Contradicting facts are separate events; one gets `preferred: true`.

`names` (person, family, source or page front matter) maps a bare first name in that record's texts to a
person, for names that several persons share: `names: {Klaus: P0049, Helga: P0071}`. The value `"-"` means nobody in the
archive (an archivist, a street, a saint): the word stays as written, also in the public edition, so use it
only where that is safe: `names: {Martin: "-"}`.

Text references: `[P0016]`, `[F0010]`, `[Q0101]`, `[Q0101: p. 4]`; markers `[H]` (hypothesis) and `[?]` (open).
Private passages: `<!-- private -->` … `<!-- /private -->`.

### Family and source

```yaml
---
id: F0010
partners: [P0003, P0004]
type: marriage           # marriage | partnership | unknown
events: [{type: marriage, date: 1919-05-17, place: Talheim, sources: [Q0002]}]
---
```

```yaml
---
id: Q0101
title: Marriage record Talheim no. 512/1884
kind: civil-record       # civil-record church-record directory archive-file military newspaper gravestone
                         # photo letter message oral manuscript index book website tree
date: 1884-06-24
author:                  # optional, exported as GEDCOM AUTH
repository: State archive
call_number: Civil register 1884, vol. 3
citation: "…"
urls: ["https://…"]
quality: {source: original, information: primary}
people: [P0007, P0008]
rights: {share: true, note: ""}   # share: false = never in the public edition
private: false
received: 2026-12-15
---
```

## Map

`map.html` (nav entry "Map") draws the places of all events on a base map. Like the tree, the map and the tree
page use the whole window; the navigation opens from the "Menu" button in a compact top bar and closes with
Escape or a click outside. The map has markers per place (shape and colour tell the dominant event type, the
number counts the events), a filter by event type and by year range, and a panel that lists the persons and
events of the clicked place with links to their pages.

Every event with a place is a station of the map, whatever its type (birth, baptism, residence, occupation,
education, military, emigration, immigration, religion, death, burial, family events, other); the filter groups
them. **Play** runs the year from the earliest to the latest event: a marker appears when its first event is
reached and stays, the latest decade is ringed and new events pop out once; the year is shown large in the
corner, the slider scrubs, three speeds. Undated events show at the end or after "Stop". Nothing starts on its
own, and with `prefers-reduced-motion` Play jumps from event year to event year without effects. **Show paths**
(off by default) draws an arrow for every move of a person: consecutive dated events at different places, sorted
by date, a stay at the same place counts once; a family event (marriage) counts for both partners. Paths of
everyone are dashed with an open arrow head, the path of the person chosen in the person field (or with the
"Path" button in a marker panel) is solid, thicker, with a filled head, so nothing depends on colour. During
Play an arrow appears when its move is reached. The public edition lists and draws only visible persons.

The top bar of the map is one compact row: menu, title, Play/Pause with the year slider and the year, zoom and
fit, a "Filters" button with the number of active filter groups (event types, year range, paths), and an
"i" button with the notes (places without coordinates, places outside the view). Event types, year range,
speed, paths with the person search and "Show all places" sit in the filter panel, which opens over the map
without moving it; it is closed at first, the state is remembered in the browser, and Escape closes it (also
the notes). While paths are on, a chip "Path: <name> ✕" in the bar shows it even with the panel closed and
switches the paths off. The panel and the notes are `<details>` elements, so they work from the keyboard and by
touch; on a phone the slider wraps into a second row.

kinfile has no coordinates of its own. The archive owner keeps a gazetteer under `places:` in `kinfile.yaml`:
the key is the place as written in the events, `lat` and `lon` are decimal degrees, `aliases` are further
spellings of the same place. Names are compared without case, accents and punctuation (`Köln` = `koeln`).

```yaml
places:
  Köln: {lat: 50.9375, lon: 6.9603, aliases: [Cöln, Colonia]}
  Neustadt am Fluss: {lat: 49.35, lon: 8.14}
```

A place without an entry is not drawn; the page says how many places are missing, and once the archive has a
gazetteer `kinfile check` lists each of them as a notice (never an error). The map is drawn by the site script
from a bundled outline of Europe and a coarse world outline (`internal/render/html/assets/mapbase.js`, generated by
`scripts/build_mapbase.py` from Natural Earth, public domain, simplified): no
tiles, no requests, it works from `file://`. Pan and zoom by drag, wheel, pinch, keys and buttons. The first view fits the main cluster of places, so a few far-away ones do not shrink it; a hint and the "Show all places" button reach them. The public
edition builds the map from the redacted copy, so places that only occur in events of hidden persons are neither
drawn nor listed.

## Checks

| Level | Findings |
|---|---|
| ❌ Error | unreadable front matter, missing or duplicate ID, unknown references (front matter and text), missing index file, changed or missing sealed originals, unknown event type, invalid date or value |
| ⚠️ Evidence missing | required event missing (birth; death if `living: false`; marriage for `type: marriage`), any event or parent link without source, required event without date or place |
| ℹ️ Notice | place in an event without coordinates in `places:` (only if the archive keeps a gazetteer), conflicting required events without `preferred`, outdated folder name, source without file and URL, person without any relation, source lists a person whose events do not cite it, forbidden characters, unsealed originals, public text names a hidden person by a first name a visible person shares, link to a folder, a missing file or a symbolic link that the internal edition would copy (not copied, see Linked files) |

The report is grouped by level, then by person, family and source, with links to the files. It contains no
timestamp, so it can live under version control.

**Checksum cache.** `check`, `build` and `seal` compare every sealed original with `original/SHA256SUMS`. So that
slow storage (a network or FUSE mount) is not read in full on every run, the checksums are cached in
`.kinfile-hashcache.json` in the archive root together with each file's size and modification time (mtime): an
original whose size and mtime are unchanged is not read again, its cached checksum is compared instead. This finds
edits, replaced scans and files overwritten by a sync, because they change size or mtime. It does **not** find a
change that keeps both, such as silent corruption on the disk or an edit whose mtime was put back. `kinfile check
--full` and `kinfile seal --full` read and verify every original and refresh the cache; run one of them now and
then and before you rely on the seal, for example before copying the archive. A file written less than two seconds
before it is read is not cached, because coarse timestamps could hide a second write. The inode number is not part
of the key, since network and FUSE mounts may hand out new numbers after a remount. `check` and `seal` print how
many originals they read and how many they took from the cache. Deleting the cache is safe: the next run reads
everything once.

## Linked files

A record or page may link an original that lives in a folder next to the archive instead of keeping a copy in it,
for example `[Letter 1923](../../../letters/1923-letter.pdf)` (relative to the Markdown file, like every link). The
**internal edition** copies every such file into `linked/<hash>/<file name>` in its folder and links the copy, so
the folder is complete on its own: it opens offline by double click and can be put on a web server without the
neighbouring folders. `<hash>` is the first 12 hex digits of the SHA-256 of the link target relative to the archive
root, so two files of the same name do not collide and the original name stays readable.

The same holds for a file **inside** the archive that the edition does not show itself, typically a transcript, a
letter or a PDF in the research folder (`dirs.research`): only the Markdown pages there are rendered, so a link from
a page to `transcript.txt` next to it would lead nowhere once only the output is uploaded. The internal edition copies
such a file into `linked/` too.

- Copied are relative links to **regular files** outside the archive root, and inside it to every file that is no
  Markdown file (those are pages) and does not lie in the **sources** folder (`dirs.sources`) or the output folder.
- **Originals of sources are never copied**: they are large and are provided next to the edition. A link to a file in
  the sources folder keeps pointing into the archive (relative to the output folder, as the source pages and person
  photos do). URLs (`https:`, `mailto:` …) and absolute paths are left as they are.
- A link to a **folder**, a **missing** file or a **symbolic link** (or another special file) is not copied and stays
  as written; `kinfile check` lists each of them as a notice, never as an error. Only the last part of the path is
  checked for a symbolic link: folders on the way, including the archive root and the neighbouring folder, may be
  symbolic links. Link the real file to publish it. A folder is never copied and no listing is built, also not for
  a folder inside the archive such as the research folder.
- A copy is written again only if the original's size or modification time changed or the copy is gone; copies no
  link needs any more are deleted. kinfile touches nothing in the output but `linked/`, and nothing outside the
  output. An original written less than two seconds before the build is copied again next time (coarse
  timestamps). The build prints how many files it copied, kept and removed.
- The neighbouring folders must exist where you build: copy or mount them next to the archive at the same relative
  place, or the links stay as written and point nowhere.
- The **public edition never copies** linked files: links outside the archive and into the research folder are
  withheld like any file it does not publish (the leak test checks the content and the folder and file names of a
  linked file next to the archive and of one in the research folder, in HTML, GEDCOM and zip). The public GEDCOM
  withholds them the same way (see Public edition).

## Public edition

Everything public is derived from one redacted copy of the archive, so HTML, embedded JSON, GEDCOM and the zip
follow the same rules:

- persons with `living` other than `false`, and persons with `private: true`, become "Living person" /
  "Private person" placeholders: relationships stay, names, dates, texts, photos and the record page go;
- private events, families and sources and `<!-- private -->` blocks are removed;
- sources with `rights.share: false` are removed with their files; references read "non-public source";
- research pages and pages with `private: true` are removed;
- a family is shown if at least one partner is visible; its events only if all partners are;
- the tree draws two parents of a shared child without a family file as a couple of unknown kind, but not if their
  family is withheld or both are hidden;
- photo sources that show a hidden person lose their files;
- full names of hidden persons written as plain text are replaced as a safety net, also in source
  metadata (title, author, repository, call number, citation); exact days of their events written in
  free text (`1940-07-11`, `11.07.1940`) become `[…]`;
- single first names, call names and one-word aliases of hidden persons are replaced too (whole words, case
  sensitive, also `Brittas`/`Jim's`; a hyphen binds, so `Klaus-Dieter` stays). A name that a visible person
  also has is kept, because replacing it would hit that person. Such a name is resolved per mention: a name
  right before a reference (`Helga [P0071]`) goes with that reference (and disappears if the person is
  hidden), a name next to another name of the visible namesake (`Klaus Brunthaler`) means that person, and a
  record's `names` map (`names: {Klaus: P0049, Helga: P0071}`) says whom its bare mentions mean. `kinfile
  check` lists every record with a mention none of this resolves;
- files are copied under neutral names (`files/<ID>/…`), so folder names never appear;
- links whose target the edition does not publish are withheld: a target outside the archive, a Markdown file
  without a public page, a file it does not copy, an absolute path or a `file:` URL. One decision serves HTML and
  GEDCOM. The HTML keeps the link text and leads nowhere; the GEDCOM, which carries the texts as Markdown, keeps the
  text and writes `[not public]` (`[nicht öffentlich]`) instead of the path, for inline links and images, reference
  definitions, `href`/`src` of raw HTML, source URLs and paths written as plain text starting with `./` or `../`
  (also in event notes and citations; the HTML withholds those too). Published targets point at their copy in the
  public edition. A path written as plain text without `./` or `../` cannot be told from prose and stays.

A test builds the bundled fictional archive (`testdata/archive`) and searches every output file, including the
zip contents and the public GEDCOM, for names, birth dates and texts of the living and private test persons and for
the folder and file name of a linked file next to the archive, and for the name and content of a linked file in the
research folder.

## Limitations

- A first name that a living and a visible person share is not replaced; `kinfile check` reports where it
  stands, then use `[P…]` references or private blocks. Nicknames that are not in `aka` are not known.
- The tree draws one parent pair per person (biological, otherwise the first given); other parents appear on
  the record page and in the side panel. Siblings are reached through that pair only, so the child of a step or
  social parent is no sibling there. Partners stand beside a person (marriage ⚭, partnership ⚯, unknown kind or no
  family file ?) in the order the couples began (engagement or marriage date, else the eldest child), alternating
  right and left; a partner beyond another one is reached by a line above the nearer partner. Children hang in one
  block per couple under that couple. A parent link with `status: hypothesis` is dotted, only on its own piece of
  the line; the "?" button explains the marks.
- GEDCOM has no "one of" date; `1918/1919` is exported as `BET 1918 AND 1919`.
- Without `--full`, a changed original is only found if its size or modification time changed (see Checks).
- `build --public` copies every shared original into its folder and reads the copies again for the zip; on slow
  storage that is the slowest step of a build.

## License

MIT, see [LICENSE](LICENSE). The bundled base map is derived from Natural Earth (public domain). Contact: mail@ollornog.de
