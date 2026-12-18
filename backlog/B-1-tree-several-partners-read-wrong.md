---
id: B-1
type: Bug
title: The tree of a person with several partners reads wrong
status: erledigt
milestone: M-3
points: 8
tags: [tree]
created: 2026-12-18
---

Repro: a man with three couples (a partnership, one of unknown kind, a marriage), one child with the second
partner and two with the third. Open the tree on him, or on a child of his so that he stands among the ancestors.

Actual:

- the partners stand on one side in a row; the marriage mark of the far partner sits between two partners, so
  those two look married to each other;
- the children of all couples hang from one long bar, far from their own couple, with lines running on top of
  each other;
- a child with a hypothetical and a proven parent link gets a dotted and a solid line on top of each other, which
  looks like a second parent pair; the same on the person's own line to its parents.

Expected and done when:

- partners stand in the order the couples began, alternating right and left; a partner beyond another one is
  reached by its own line above the nearer partner, with the mark next to that partner;
- the children of each couple form a block under that couple, in the order of the partners, oldest first; children
  of an unknown other parent form a block under the person; no two bars share a line, no stem crosses a bar;
- every piece of a line is drawn once, dotted only where the link through it is a hypothesis;
- the browser test checks the geometry for a man and a woman with three partners, one partner, a second partner
  and no partner, and with everything open; Go tests cover the couple order; each fix is proven by a mutation.
