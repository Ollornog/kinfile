# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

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
