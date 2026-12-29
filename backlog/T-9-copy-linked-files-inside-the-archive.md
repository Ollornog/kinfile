---
id: T-9
type: Task
title: The internal edition copies linked files inside the archive that it does not render
status: erledigt
milestone: M-5
points: 3
tags: [build, internal, links, research]
created: 2026-12-29
---

The research folder (`dirs.research`) holds Markdown pages, which are rendered, and often transcripts, letters or
PDFs next to them, which are not. A page linking such a file linked it relatively into the archive, so on a web
server that only gets the output the link led nowhere, like the links outside the archive before T-7.

Done: the rule of T-7 (`linked.Copied`, asked by the renderer and by `check`) now also names every regular file
inside the archive that is no Markdown file and does not lie in the sources folder (`dirs.sources`) or the output
folder. Such a file is copied into `linked/<hash>/<name>` with the same cache, cleanup and notices. Originals of
sources stay where they are and are linked relatively into the archive as before: they are large and are provided
next to the edition. Folder links (also to the research folder) are not copied and get no listing, only the
`linked_folder` notice. The public edition copies nothing; the leak test covers a linked research file's name and
content in HTML, GEDCOM and zip. Mutations: the inside branch off and the sources exception removed both turn the
tests red.

Not part of this: person photos and source files shown on the record pages (not linked from a text) still point into
the archive in the internal edition.
