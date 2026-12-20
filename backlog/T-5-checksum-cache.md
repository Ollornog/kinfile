---
id: T-5
type: Task
title: Read an original only when its size or modification time changed
status: erledigt
milestone: M-4
points: 5
tags: [seal, check, performance]
created: 2026-12-21
---

`seal`, `check` and `build` hashed every original on every run, so the chain read all scans four times. A cache in
the archive root (`.kinfile-hashcache.json`) keeps size, modification time and checksum per original; a file whose
size and mtime are unchanged is not read again. `--full` on `check` and `seal` reads every file and refreshes the
cache. Done when changed size, changed mtime, new, deleted and freshly written files are read again, a missing,
broken or foreign cache means a full read, the public edition never contains the cache, the limit (same size and
mtime, other content) is documented in English and German, and every rule is shown by a mutation.
