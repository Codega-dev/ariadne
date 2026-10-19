# Credits

Ariadne is a collection of Go ports of published orthogonal graph-drawing
algorithms. The algorithms themselves are the work of the researchers cited
below; this repository only reimplements them in Go. It is an independent port
and is **not** affiliated with or endorsed by the original authors or the
Adaptagrams project.

## `avoid/` — orthogonal connector routing

Port of the **libavoid** orthogonal connector-routing algorithm, from the
[Adaptagrams](https://github.com/mjwybrow/adaptagrams) project.

> Michael Wybrow, Kim Marriott, and Peter J. Stuckey.
> *Orthogonal Connector Routing.*
> Graph Drawing (GD 2009), LNCS 5849, Springer, 2010.

The C++ reference implementation remains available at
<https://github.com/mjwybrow/adaptagrams> and is used as a differential-testing
oracle. libavoid is licensed under the GNU LGPL v2.1.

## `hola/` — human-like orthogonal network layout

Port of **HOLA** — "Human-like Orthogonal Network Layout."

> Steve Kieffer, Tim Dwyer, Kim Marriott, and Michael Wybrow.
> *HOLA: Human-like Orthogonal Network Layout.*
> IEEE Transactions on Visualization and Computer Graphics (TVCG), 2016.

## `layered/` — Sugiyama-style layered layout

Port of the **Sugiyama** layered layout method for hierarchical graphs.

> Kozo Sugiyama, Shojiro Tagawa, and Mitsuhiko Toda.
> *Methods for Visual Understanding of Hierarchical System Structures.*
> IEEE Transactions on Systems, Man, and Cybernetics, 1981.

The port follows the published method (cycle removal, longest-path
ranking, barycenter crossing reduction, coordinate assignment) with two
deliberate simplifications versus the later literature: DFS cycle removal
instead of a greedy feedback-arc set, and centered coordinate packing
instead of Brandes–Köpf. The `Spine` backbone option (a guaranteed main
path drawn as one straight column) is our own extension, not from the
paper. Previously glimmer's internal dagre clone; moved here so every
consumer shares one implementation.

## Nature of this port

These ports are paper-driven rather than transliterated: they follow the
algorithms as described in the published work but do not mirror the original
source's class layout or function names. Any bugs or deviations are ours, not
the original authors'.
