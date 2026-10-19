# hola: human-like orthogonal network layout

Part of the ariadne knowledge base. `hola` is a Go port of HOLA —
"Human-like Orthogonal Network Layout" (Kieffer, Dwyer, Marriott, Wybrow,
IEEE TVCG 2016) — adapted for the kind of orthogonal diagram layouts glimmer
cares about (UML class diagrams, ER schemas, state machines).

HOLA's published architecture is:

1. **Embedding** — produce a planar (or near-planar) embedding of the input
   graph.
2. **Tree extraction** — iteratively peel degree-1 nodes off the graph to
   separate "tree" subgraphs from the dense "core" subgraph that contains
   every non-tree edge.
3. **Core layout** — produce an orthogonal layout of the core with a
   topology-shape-metric or stress-based algorithm.
4. **Tree placement (plinking)** — re-attach each tree to the core, tucking
   it against the core node it hangs off so the tree doesn't crowd
   cross-references between core nodes.
5. **Refinement transformations** — rotation alignment, edge straightening,
   compact alignment, planarisation. These are the subtle heuristics that
   give HOLA its hand-drawn look; they are also the part the published paper
   specifies least precisely and the part most sensitive to tuning.

## What v0 implements

Phases 2–4 (tree extraction + core layout + tree placement) with a simplified
core algorithm that re-uses the Sugiyama-style layered layout from avoid's
dagre clone — the same algorithm glimmer already uses for auto-arrange. Tree
placement uses a recursive bottom-up walk that packs each subtree into the
rectangle facing its parent's attachment side.

## What v0 does NOT implement

Phase 5 transformations. v0 produces correct orthogonal output but not the
polished "looks hand-drawn" output the HOLA paper describes. Adding the
refinement passes is the bulk of the remaining work; each is its own
well-scoped follow-up.

## Guarantees

- `Layout` is deterministic. Same input graph and same `Options` produce
  byte-identical `NodePos` results.
- No two `NodePos` rectangles overlap in the open interior — the algorithm
  always returns a non-overlapping embedding.
- `Layout` returns positions only — node X/Y/W/H — and is otherwise
  stateless. Edge routing is the caller's job.

## Evidence

- The `gallery/` SVGs show each scenario straight and routed side by side,
  so a layout regression reads as a changed picture.
- `testdata/corpus.go` plus the corpus test pin positions for the gallery
  scenarios.
- [ROADMAP](../../hola/ROADMAP.md) tracks the phase-5 follow-ups.

## See also

- [avoid](avoid.md) — routes the edges between these positions.
- [Pipeline](pipeline.md) — how the two compose.
