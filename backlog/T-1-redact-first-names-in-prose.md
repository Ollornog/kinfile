---
id: T-1
type: Task
title: Redact living persons that prose names only by first or given name
status: erledigt
milestone: M-2
points: 5
created: 2026-12-16
---

The redaction finds full names and exact dates of hidden persons in free text, but not a living person who is named
only by first or given name. Today the author has to wrap such passages in `<!-- private -->`.

Done when: a hidden person's given name in prose is reported by `kinfile check` (or redacted), with a test in the leak
test and a mutation showing the test fails without the fix.
