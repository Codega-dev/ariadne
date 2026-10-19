# Pipeline: positions, then routes

Part of the ariadne knowledge base. The two packages compose as a pipeline:
`hola` positions the nodes, `avoid` routes the edges between them.

- `hola.Layout` takes a graph and returns node X/Y/W/H rectangles. It never
  draws an edge.
- Those rectangles become `avoid`'s obstacles; the graph's edges become its
  connections. `Router.Run` returns the orthogonal polylines.

The boundary is deliberate. Layout (where things sit) and routing (how lines
run between them) are different algorithms with different inputs, different
papers, and different tuning — sharing only the rectangle list. A caller that
positions nodes itself (a hand-placed diagram, glimmer's auto-arrange) can
use `avoid` alone; a caller that draws straight lines can use `hola` alone.

## See also

- [avoid](avoid.md) — the routing half.
- [hola](hola.md) — the layout half.
