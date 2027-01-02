# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Linked files inside the archive: the internal edition also copies a regular file inside the archive that a record
  or page links and that the edition does not render, typically a transcript or PDF in the research folder, into
  `linked/<hash>/<file name>` (same cache, cleanup and `check` notices as files outside the archive). Markdown files
  and everything in the sources folder (`dirs.sources`) and the output folder are not copied: links to originals of
  sources keep pointing into the archive as before. Folder links are not copied and get no listing. The public
  edition copies nothing; the leak test covers a linked research file's name and content in HTML, GEDCOM and zip.
- Files outside the archive: the internal edition copies every regular file that a record or page links relatively
  outside the archive root into `linked/<hash>/<file name>` and links the copy, so the edition is complete on its own
  (offline and on a web server, without the neighbouring folders). A copy is written only when the original's size or
  modification time changed; copies no link needs any more are removed, nothing else in the output is touched. Links
  to folders, missing files and symbolic links stay as written and are notices of `kinfile check`. The public
  edition never copies such files; the leak test covers a linked file's content.
- Checksum cache: `seal`, `check` and `build` keep each original's size, modification time and SHA-256 in
  `.kinfile-hashcache.json` in the archive root and read an original again only if its size or modification time
  changed (files written less than two seconds before the read are not cached). On a synthetic archive with
  200 MiB of sealed originals, the chain `fix-names, seal, check, build, build --public` now reads 403 MiB instead
  of 1202 MiB. `check` and `seal` print how many originals they read and how many came from the cache. A change
  that keeps size and modification time (silent disk corruption, an edit with its mtime put back) is not found
  without `--full`; see Checks in the README.
- `kinfile check --full` and `kinfile seal --full` read and verify every original and refresh the cache.
- Tree: every partner of every shown person. Ancestors show their other partners on the outer side (father's line
  left, mother's right), descendants stand beside their partners and their children hang from the couple, grouped
  per partner as for the focus person; the layout counts the partner boxes, so nothing overlaps.
- Tree: two parents of a shared child without a family file appear as an implicit couple of unknown kind
  (`?`, dashed). The public edition leaves out such a couple if its family is withheld or both partners are hidden.
- Tree: the kind of a couple is visible: ⚭ marriage, ⚯ partnership, `?` unknown kind or no family file (tooltips),
  also between the two parents of an ancestor. A parent link with `status: hypothesis` is dotted with a tooltip
  naming the hypothesis and its note. The "?" button holds a legend.
- Tree: a "main line only" button (⊡) beside expand and collapse: every ancestor and descendant of the focus person,
  the focus person's and the descendants' partners, but no siblings and no other partners of the ancestors. The
  side button of an ancestor still opens its partners and siblings ("Show partners and siblings"); expand and
  collapse leave the mode, the generation settings keep it.

### Fixed

- Public GEDCOM: links in record texts no longer show their paths. The GEDCOM wrote texts as raw Markdown, so a link
  to a file in a neighbouring folder stood in `NOTE` with its folder and file name. Now the public GEDCOM asks the
  same decision as the public HTML (one function for both): inline links and images, reference definitions,
  `href`/`src` of raw HTML and plain-text paths starting with `./` or `../` keep their text, lose a withheld path and
  read `[not public]` (`[nicht öffentlich]`) instead; published targets point at their copy in the public edition.
  This covers record texts, event values and notes, citations and source URLs. The internal GEDCOM is unchanged.
- Public edition: absolute paths and `file:` URLs in texts are withheld (they name places on the author's machine);
  plain-text paths in record texts, event values and notes, citations and rights notes read `[nicht öffentlich]`;
  withheld source URLs are left out. The leak test covers the neighbouring folder and file name in HTML, GEDCOM and
  zip.
- Tree: a person with several partners no longer looks as if two of the partners were a couple. Partners stand in
  the order the couples began (engagement or marriage date, else the eldest child's birth, undated ones last),
  first right, second left, then alternating further out; a partner beyond another one is reached by a line from
  the top of the person's box on its own lane above the nearer partner, and the couple's mark sits on that line
  next to its partner, never on a line between two partners. Same for an ancestor's other partners.
- Tree: children stand in one block per couple, centred under the couple's point as far as the neighbouring blocks
  allow, in the order of the partners and oldest first within a block; children whose other parent is unknown form
  their own block under the person. Two blocks never share a bar, and a stem never crosses another couple's bar.
- Tree: a child with one hypothetical and one proven parent link no longer looks like a child of two parent pairs.
  Every piece of a line is drawn once: one stem from the couple's point, a dotted leg only where the link is a
  hypothesis (to the child below, to the one parent above), the shared stem dotted only if every link through it
  is one.
- Tree: half siblings stand under the couple they descend from instead of packed beside the person, where their
  lines ran far and crossed each other. Their groups are placed like the children of a couple (as near their
  couple's point as order and room allow), with the person's own boxes (partners, full siblings) as a block that
  does not move; their bars stay above the partner lanes and the full siblings' bar, staggered so that no stem
  crosses another group's bar. A group a few px beside its couple's point moves onto it (no kink in the line).
- Tree: the mother's line moves as close to the father's as their rows allow: per row the boxes and the lines
  above and below of one line stay clear of the other's, instead of the mother's line starting right of the widest
  row of the father's. So the parents no longer stand far apart because a grandparent has a further partner.

- Map: time animation (Play/Pause, year slider, three speeds, large year in the corner). Markers appear when
  their first event is reached and stay; the latest decade is ringed, new events pop out once. Undated events
  show at the end or after "Stop". No autoplay; with `prefers-reduced-motion` Play steps from event year to
  event year without effects. Event type and year range filters apply.
- Map: optional paths ("Show paths", off by default): one arrow per move of a person between consecutive dated
  events at different places, with a person selection (search field and list) and a "Path" button in the
  marker panel. Paths of everyone are dashed with an open head, the chosen person's path is solid with a filled
  head (not told by colour alone). During Play an arrow appears when its move is reached. A family event counts
  for both partners; hidden persons are neither listed nor drawn in the public edition.
- Map data: events carry the persons they belong to (`p`) and a sort key (`o`); every event type with a place is
  a station (tests cover all types).

- Map: a coarse Natural Earth world outline (1:110m, public domain) around the detailed outline of Europe, so
  far-away places sit on land. The first view fits the main cluster (nearest places to the median until they hold
  80 % of the events); a hint names how many places lie outside, and "Show all places" fits everything.
- Map: on a narrow screen (up to 600 px) the filters are collapsed behind a "Filters" button.

- Map page (`map.html`, nav entry "Map"): the places of all events as markers on a bundled, simplified
  Natural Earth outline of Europe (public domain, `scripts/build_mapbase.py`), drawn by the site script
  without tiles or any request. Pan and zoom by drag, wheel, pinch, keys and buttons; filter by event type
  and year range; a click on a marker lists the persons and events there with links. The public edition
  builds the map from the redacted copy, so places of hidden persons are not drawn.
- `places:` in `kinfile.yaml`: the gazetteer (place name to `lat`, `lon`, optional `aliases`). `kinfile check`
  reports places of events without coordinates as a notice (`place_no_coords`) once a gazetteer exists.
- Full-window tree and map: both pages fill the window without the header; a compact top bar has a menu
  button that opens the navigation as an overlay (Escape or a click outside closes it). The tree's help text
  moved into a "?" button, the details of the selected person into a panel over the tree.

- Public edition: single first names, call names and one-word aliases of hidden persons are replaced in
  free text. A name shared with a visible person is kept and reported by `kinfile check`
  (`first_name_public`) unless the text plainly means the visible namesake.
- `names` map in the front matter of persons, families, sources and pages: says whom a bare first name in
  that record means. A hidden person's name right before their own reference (`Helga [P0071]`) is removed
  in the public edition, and a reference repeated right after itself is joined.
- `names` value `"-"`: the bare name means nobody in the archive; the word stays as written in that
  record, also in the public edition, and counts as resolved for `first_name_public`.

- Tree view: round buttons above and below each person open and close their parents and children, two
  buttons open the whole tree or close it; the generation settings gained "all" and 0 for ancestors.
  Keyboard: Enter or Space on a round button.
- Tree view: siblings (half siblings included, oldest first) of every person in the direct line, on the
  outer side of the line; a round arrow beside the person opens and closes them, the expand button opens
  all of them.

### Changed

- `kinfile build` and `build --public` write only what changed (M-4, T-10). They no longer clear the output folder
  and write everything again: every output file (pages, assets, copies of originals, GEDCOM, the public zip, the
  check report, the linked-files manifest) is compared with the file already there while it is produced; if the
  bytes are equal the file is not touched (same inode, same modification time, nothing written), otherwise it is
  replaced atomically through a temporary file in the same folder. Afterwards the build removes what the edition no
  longer contains, so the folder still never keeps a stale file. On a synthetic archive with 200 MiB of shared
  originals a repeated `build --public` wrote 403 MiB before and writes nothing now. Nothing here trusts file
  metadata: the comparison is by content, so there is no shortcut to force around. `TestBuildWritesNothingUnchanged`
  builds twice and checks that no file was rewritten, then that a one-sentence change rewrites exactly its page
  (and the zip).
- `kinfile build --public` reads each shared original once: the zip is filled while the original is copied into
  the public folder, instead of reading every copy again afterwards (a second read and write pass over all
  originals; on a slow mount the largest part of the build). An unfinished zip is removed. The zip lists the
  originals first, then the generated files. `TestPublicBuildReadsEachOriginalOnce` counts the reads through the
  new `internal/fsio` hook (T-6).
- `kinfile check`: the notices `linked_folder`, `linked_missing` and `linked_special` no longer say "outside the
  archive", since they now also cover links inside it; `build` prints `linked files: … copied, … unchanged, …
  removed`. README: the section "Files outside the archive" is now "Linked files".
- Tree: siblings are split by parent couple. Full siblings stay next to the person under both parents; half
  siblings hang from the couple they descend from (the shared parent and their other parent, shown beside that
  parent), paternal ones on the father's side, maternal ones on the mother's, couples in the order of the
  partners, children oldest first. Siblings are reached only through the parents the tree shows (biological,
  otherwise the first group), so a step or social parent's child is no sibling. The same holds for the siblings
  of ancestors. Children in the tree are ordered by birth year.
- Tree data: parent links carry their status (and a hypothesis its note); families may be implicit (`x`).

- Map: the top bar is one compact row (menu, title, Play/Pause, year slider with the year, zoom, "Filters" with
  the number of active groups, an "i" button for the notes about places without coordinates or outside the view).
  Event types, year range, speed, paths with the person search and "Show all places" moved into a panel that
  opens over the map (closed at first, remembered in the browser, Escape closes it, works without script as a
  `<details>`). A chip "Path: name" in the bar shows and resets the paths while they are on. On a phone the
  bar is the same, the slider wraps into a second row.

- Persons are named and sorted by their birth surname where one is given (genealogical custom): tree,
  lists, page titles and findings show "Gertrud Zinnober", the married name follows as "married Brömmel"
  in lists and as "Married name" on the person page. The tree details list birth name, married name,
  call name and aliases.

- Tree view: ancestors take only the width they need instead of fixed binary slots, so missing ancestors
  leave no empty space, and every person stands centred between its parents. Names wrap onto two lines
  instead of being cut, boxes are larger, and a tree too wide for the screen fills the height at a readable
  size around the focus person instead of shrinking to an unreadable overview.

### Fixed

- `fix-names` names a folder made by `kinfile new source` after the title instead of keeping the
  placeholder `new`.

- A shared first name was no longer reported once the text referred to the visible namesake anywhere,
  although other mentions in the same text could mean the hidden person; mentions are now judged one by one.
- Browser test for the site script (`tests/test_browser.py`, part of `scripts/check.sh` and the CI): builds the
  test archive, opens the internal and public edition headless from `file://` and checks the clickable tree, the
  search, the lightbox, the console, that no request leaves `file://`, and that living people stay placeholders.

## [0.1.0] - 2026-12-16

### Added

- First version: `check`, `build` (internal and public edition with zip), `gedcom`, `seal`, `fix-names`, `new`,
  and `version`.
- Offline HTML site with interactive tree, record pages, sources with lightbox, timeline, places,
  hypotheses and open questions, findings, research and context pages; English and German.
- Public redaction of living and private persons, private blocks, private events and locked sources,
  covered by a leak test over all output files.
- Public edition: names of hidden persons are also scrubbed from source author, repository and call
  number; exact days of their events are blanked in free text.
- Parent links carry evidence like events (`sources`, `status`, `note`), shown on the person page; a link
  without a source is reported as missing evidence. The public edition scrubs link notes and drops them for
  hidden persons.
- New status `probable` between `confirmed` and `reported`.
- Range ends may be approximate (`2020~..`, `..1945~`, `1930~..1932`).
- Release workflow building linux/amd64 and linux/arm64 binaries with `SHA256SUMS`.

### Changed

- Person folder names no longer take a year from before/after/between dates (`..1980` gives `x`); source
  folders keep the first year of a span.
- The program version lives in one place, `internal/version`.
