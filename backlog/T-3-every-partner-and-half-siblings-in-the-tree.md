---
id: T-3
type: Task
title: Every partner, implicit couples, couple kinds, hypotheses and half siblings in the tree
status: erledigt
milestone: M-3
points: 13
tags: [tree, redaction]
created: 2026-12-18
---

The tree drew partners only for the focus person. Ancestors lost their other spouses, descendants their partners,
co-parents without a family file were no couple, every couple looked like a marriage, a hypothetical parent link
looked proven, and full and half siblings stood in one row under one line.

Done when:

- ancestors show their other partners on the outer side, descendants stand beside their partners with the children
  grouped per couple, and no boxes overlap;
- parents of a shared child without a family file form an implicit couple of unknown kind, which the public
  edition leaves out if the family is withheld or both partners are hidden;
- marriage, partnership and unknown kind are told apart by mark and line, a hypothesis link is dotted with a
  tooltip, and the help holds a legend (English and German);
- half siblings hang from the couple they descend from, on the side of the shared parent; a step or social parent
  brings no siblings;
- Go tests and the browser test (test archive `testdata/tree`) cover all of it, each fix proven by a mutation.
