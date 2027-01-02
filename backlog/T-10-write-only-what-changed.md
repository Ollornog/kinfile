---
id: T-10
type: Task
title: Write an output file only when its content changed
status: erledigt
milestone: M-4
points: 5
tags: [build, performance]
created: 2027-01-01
---

`build` cleared the public folder (and rewrote every page of both editions), wrote every copy of an original again
and rebuilt the zip, so an unchanged archive still wrote 403 MiB per `build --public` on the synthetic archive of M-4.
Now every output file goes through `fsio.Create`: the bytes are compared with the old file while they are produced;
equal content leaves the file alone, a difference replaces it atomically (temporary file, rename). The folder is no
longer cleared; `html.Prune` removes what the edition no longer contains after the build. Covered: pages, assets,
copies of originals, GEDCOM, the public zip, the check report and the linked-files manifest.

Done when a second build of an unchanged archive writes nothing in both editions, a real change rewrites only what it
touches, and a stale file is still removed (`TestBuildWritesNothingUnchanged`).
