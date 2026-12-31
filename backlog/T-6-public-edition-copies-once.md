---
id: T-6
type: Task
title: The public edition reads each shared original once and rewrites only what changed
status: erledigt
milestone: M-4
points: 5
tags: [build, public, performance]
created: 2026-12-21
---

`build --public` clears its folder, copies every shared original into it and then reads all copies again to write
the zip: for 200 MiB of shared originals that is 400 MiB read and 400 MiB written per run, on a slow mount the
largest part of the chain after T-5. Options: write each file into the folder and the zip in one pass; keep files
in the folder whose source has the same size and mtime instead of clearing it; let the output folder live outside
the archive. Done when a second public build of an unchanged archive reads each shared original at most once, the
leak tests stay green, and the folder never keeps a file the public edition no longer contains.
