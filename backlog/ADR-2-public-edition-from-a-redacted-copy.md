---
id: ADR-2
type: Decision
title: Every public output is made from a redacted copy of the archive
status: erledigt
created: 2026-12-16
---

## Context

Living people and private passages must not leave the archive by accident.

## Options

- Filter at every output (HTML, GEDCOM, zip) separately.
- Build one redacted copy of the model and render every public output from it.

## Decision

`redact.Public` produces the copy; the renderers never see the original in public mode. A leak test builds the test
archive publicly and searches every output file, zip contents included, for the hidden data.

## Consequences

A new output format is safe by construction. Stricter than needed in places: a family event with a hidden partner
disappears from the public edition.
