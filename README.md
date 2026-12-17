# ariadne

Go library for drawing the connecting lines through a graph — laying out nodes
and routing the edges between them so the result reads like a person drew it.

*Ariadne's thread: the line that finds its way through the labyrinth without
touching the walls.*

## Packages

- **`avoid`** — orthogonal connector routing: given axis-aligned rectangular
  obstacles and point-to-point connections, produces orthogonal polyline routes
  that avoid the obstacles, minimising length and bends.
- **`hola`** — human-like orthogonal network layout: positions the nodes of a
  graph into a clean orthogonal diagram (UML class diagrams, ER schemas, state
  machines). Edge routing is the caller's job — `hola` pairs naturally with
  `avoid`.

Both are independent Go ports of published algorithms. New routing/layout
algorithms may be added or swapped over time; the package boundary is the
stable surface.

## Credits

The algorithms are the work of their original authors — see
[CREDITS.md](CREDITS.md). This is an independent port, not affiliated with or
endorsed by them.

## License

BSD 3-Clause. See [LICENSE](LICENSE).
