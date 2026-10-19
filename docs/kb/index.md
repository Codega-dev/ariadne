# ariadne knowledge base

ariadne is a Go library for drawing the connecting lines through a graph —
laying out nodes and routing the edges between them so the result reads like
a person drew it.

*Ariadne's thread: the line that finds its way through the labyrinth without
touching the walls.*

Both packages are independent Go ports of published algorithms. New
routing/layout algorithms may be added or swapped over time; the package
boundary is the stable surface.

## Pages

- **[Pipeline](pipeline.md)** — positions out of hola, routes out of avoid:
  who owns what, and what travels between them.
- **[avoid](avoid.md)** — orthogonal connector routing: point-to-point
  connections routed around rectangular obstacles, minimising length and
  bends.
- **[hola](hola.md)** — human-like orthogonal network layout: positions for
  the nodes of a UML-style diagram. Edge routing is the caller's job.

## See also

- [CREDITS](../../CREDITS.md) — the published algorithms these packages port.
  ariadne is an independent port, not affiliated with or endorsed by the
  original authors.
