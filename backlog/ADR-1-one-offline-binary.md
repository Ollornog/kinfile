---
id: ADR-1
type: Decision
title: One Go binary, static output that works offline
status: erledigt
created: 2026-12-16
---

## Context

A family archive is long-lived and may be opened years later, on a machine without a network or a server.

## Options

- A web application with a database.
- A static site generator that loads libraries from a CDN.
- One Go binary that writes a static site with everything embedded.

## Decision

One Go binary. The site is plain files with the data embedded as JSON; it opens with a double click on `index.html`
and loads nothing from third parties.

## Consequences

No search server and no accounts. Everything the site can do must work from the embedded data.
