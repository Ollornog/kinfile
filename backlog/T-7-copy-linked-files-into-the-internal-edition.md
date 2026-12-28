---
id: T-7
type: Task
title: The internal edition copies linked files from outside the archive
status: erledigt
milestone: M-5
points: 5
tags: [build, internal, links]
created: 2026-12-29
---

Records link originals that live in folders next to the archive (`../../../<folder>/<file>.pdf`), on purpose: the
original stays where it is, without a copy in the archive. The internal edition linked them relatively, so the
output only worked on the machine with those folders and led nowhere on a web server.

Done: `build` copies every relative link to a regular file outside the archive root into `linked/<hash>/<name>`
(hash of the archive-relative target, original name kept) and rewrites the link. Folders, missing targets and
symbolic links are not copied, keep their link and are notices of `check`. Only changed originals (size or mtime) are
copied again, stale copies are removed, `PrepareDir` keeps `linked/` for the internal edition only. The public
edition never copies such files (one guard, shown by the leak test with a marker text). Every rule is shown by a
mutation.

Why no symbolic link at the end of the path: a link file can point anywhere, and the internal edition is meant to
be handed on. Following it would publish whatever it points at without the author naming it. Folders on the way may
be symbolic links, because the archive root and the neighbouring folders often are.
