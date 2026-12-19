---
id: B-2
type: Bug
title: Half siblings stand far from their parents and their lines cross
status: erledigt
milestone: M-3
points: 8
tags: [tree]
created: 2026-12-19
---

Repro: a person whose father has two further partners (the nearer one without a family file, one child; the
farther one married, two children) and whose mother has a further husband with two children; the person has one
partner. The father stands far left of the person because a grandparent has further partners. Open the person's
siblings.

Actual:

- the half siblings stand packed beside the person, not under the couple they descend from;
- the bar of the farther couple runs under the nearer couple's point to a child right of it, so the lines cross;
- father and mother stand far apart although the rows between them are empty.

Expected and done when:

- each group of half siblings stands as near under its couple as order and room allow, in the order of the
  couples, next to the person's own boxes and never on them; no stem crosses another group's bar, no line crosses
  a full sibling's line;
- the mother's line moves as close to the father's as their rows (boxes and lines) allow;
- the browser test (test archive `testdata/tree`, persons P0070 to P0086) checks positions, order, overlaps and
  crossings, each fix proven by a mutation.
