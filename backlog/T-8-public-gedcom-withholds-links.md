---
id: T-8
type: Task
title: The public GEDCOM withholds links like the public HTML
status: erledigt
milestone: M-2
points: 3
tags: [public, gedcom, links, redaction]
created: 2026-12-29
---

The public edition's GEDCOM wrote record texts as raw Markdown into `NOTE`/`TEXT`, so relative link paths stood there
word for word, including folder and file names of neighbouring folders (`../../../<folder>/<talking-name>.pdf`). The
public HTML withholds the same links (`href="#" data-withheld="1"`).

Done: one decision (`linkURL` in the HTML renderer, exported for other formats as `html.PublicLinks`) says where a
link leads in the public edition; the HTML pages and the public GEDCOM both ask it. In the GEDCOM every free text
(record texts, event values and notes, citations, source URLs) goes through it: inline links and images, reference
definitions, `href`/`src` of raw HTML and plain-text paths starting with `./` or `../`. A withheld link keeps its
text and gets the marker `[not public]` (`[nicht öffentlich]`) instead of its path; a published one points at its
copy in the public edition. The public edition now also withholds absolute paths and `file:` URLs, and the HTML
withholds plain-text paths in record texts and plain fields and leaves withheld source URLs out. The internal GEDCOM
is unchanged. The leak test lists the neighbouring folder and file name; every rule is shown by a mutation.

Why a marker: the HTML shows a link that leads nowhere, so the reader knows a document exists that is not public.
Plain text has no link to show, so without a marker the GEDCOM would say less than the HTML.
