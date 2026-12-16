# Changelog

## 0.1.0 (unreleased)

- First version: `check`, `build` (internal and public edition with zip), `gedcom`, `seal`, `fix-names`, `new`.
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
- Person folder names no longer take a year from before/after/between dates (`..1980` gives `x`); source folders keep the first year of a span.
