---
id: M-4
type: Milestone
title: "The command chain is fast on slow storage"
status: erledigt
created: 2026-12-21
---

An archive with many scanned originals on a slow network or FUSE mount goes through
`fix-names && seal && check && build && build --public` without reading or writing every original several times.
Done when a repeated run of the chain reads each unchanged original at most once and writes nothing that has not
changed, and every shortcut that trusts metadata instead of content is documented with a way to force the full read.

Measured on 2026-12-21 with a synthetic archive (300 people, 100 families, 100 sources with two 1 MiB originals,
200 MiB of originals), bytes read and written per run of the chain on an archive that was sealed before:

| Step | Before (0.1.0) read / written | With the checksum cache (T-5) |
|---|---|---|
| `seal` | 200 MiB / 0 | 0.2 MiB / 0 |
| `check` | 200 MiB / 0.1 MiB | 0.2 MiB / 0.1 MiB |
| `build` | 200 MiB / 2.5 MiB | 0.2 MiB / 2.5 MiB |
| `build --public` | 602 MiB / 403 MiB | 402 MiB / 403 MiB |
| Chain | 1202 MiB / 405 MiB | 403 MiB / 405 MiB |

What is left is the public edition: it copies every shared original into its folder and reads the copies again for
the zip (T-6).

Closed with T-10: a repeated `build` and `build --public` of an unchanged archive write nothing (measured on a
real archive of 2.4 GiB: before 29 MiB and 705 MiB, after 0 and 0). The price is read traffic of the comparison: the
public build now also reads its previous copies and zip (about 1.0 GiB read against 0.36 GiB before on that archive;
the originals are still read once each).
