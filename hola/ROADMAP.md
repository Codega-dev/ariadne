# hola — roadmap

This document is the canonical "what's done / what's next" for the
hola layout port. The package doc.go has the high-level
architecture; this file tracks the concrete TODOs in priority
order.

## v0 — what's actually implemented

| Phase | Status | Notes |
|---|---|---|
| 1. Embedding | skipped | v0's core layout doesn't need an explicit planar embedding step. |
| 2. Tree extraction | done | `trees.go` — iterative degree-1 peeling. Deterministic. |
| 3. Core layout | baseline | `core.go` — Sugiyama-style layered layout (longest-path ranking, lexicographic within-rank ordering). HOLA's stronger topology-shape-metric / stress-based core is TODO. |
| 4. Tree placement | baseline | `place.go` — picks the anchor's outward-facing side via centre-to-centre vector, lays each tree as a chain. HOLA's recursive branching-tree placement + rotation alignment is TODO. |
| 5. Refinement | not started | All five named operations below are TODO. |

## Outstanding work, priority order

### 1. Within-rank barycenter crossing reduction in core layout

The current core layout sorts within-rank nodes lexicographically.
Adding the barycenter heuristic from dagre would reduce the number
of edge crossings in the rendered core dramatically. This is the
same code we already have in glimmer's dagre clone — easy port.

**Effort:** half a day. **Visible impact:** big for any graph with
multiple parallel edges between ranks.

### 2. Branching-tree placement

`placeTreeChain` lays out every tree as a flat horizontal chain.
A tree with internal branching (e.g. the binary tree in
fixture 06) ends up looking like a Z because each branch
extends rightward from its parent. Replace with a recursive
hierarchical placement: each level of children sits below
(or to the side of) its parent.

**Effort:** 1 day. **Visible impact:** big for the `06-tree-with-branches`
fixture and any tree-shaped subgraph.

### 3. Rotation alignment

For each tree, consider 4 rotations (0° / 90° / 180° / 270°) and
pick the one with the lowest combined cost — typically a
combination of "trees fits the available space" and "incoming
edge has fewest bends." Required by HOLA to make the resulting
layouts look hand-drawn rather than mechanically uniform.

**Effort:** 2 days. **Visible impact:** medium-large.

### 4. Compact alignment

After core + tree placement, look for chains of nodes whose
positions could be nudged into a shared X or Y axis to make
the diagram read more naturally. e.g. four leaves all attached
to the same anchor should align on a shared row.

**Effort:** 1-2 days. **Visible impact:** medium.

### 5. Edge straightening

After all positions are decided, scan for routes that bend
unnecessarily (a single-bend route that could be a straight
line if one of its endpoints were shifted by N pixels). Nudge
endpoints into alignment where it doesn't break the layout.

**Effort:** 2 days. **Visible impact:** depends heavily on the
chosen edge router. Less important when paired with avoid (which
handles its own bend minimisation).

### 6. Planarisation

Identify edge crossings that can be eliminated by swapping two
adjacent same-rank nodes. Iterate to a fixed point or until
no improvement. The HOLA paper specifies this as one of the
final refinement passes.

**Effort:** 2-3 days. **Visible impact:** big for dense graphs;
small for sparse ones.

## Validation strategy

The package's correctness invariants (one position per node, no
overlapping rectangles, deterministic output) are guarded by the
unit + corpus tests in `*_test.go`. Each TODO above should land
with at least:

- A new fixture in `testdata/corpus.go` that the operation
  visibly improves.
- A "before / after" comparison in the gallery so visual quality
  is reviewable.
- An assertion in `corpus_test.go` that any quantitative metric
  the change targets (crossings, bends, alignment count) doesn't
  regress on existing fixtures.
