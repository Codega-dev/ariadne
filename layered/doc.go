// Package layered provides a Sugiyama-style layered graph layout algorithm,
// after Sugiyama, Tagawa, and Toda, "Methods for Visual Understanding of
// Hierarchical System Structures" (IEEE TSMC, 1981) — see CREDITS.md. Given
// a set of nodes with declared widths/heights and directed edges, Arrange
// returns integer (X, Y) positions for each node and bend-point paths for
// edges that span multiple layers. The algorithm runs five phases: cycle
// removal, rank (layer) assignment, dummy-node insertion, barycenter
// crossing reduction, and coordinate assignment. Rank assignment is
// longest-path depths, except when Options.Spine names a backbone — then
// ranks are BFS depths from the backbone start (see Options.Spine).
//
// The name is deliberate: this is not dagre (Gansner et al.'s network-simplex
// + Brandes–Köpf pipeline) but the simpler Sugiyama baseline — DFS cycle
// removal, longest-path ranking, weighted barycenter ordering, centered
// coordinate packing. It previously lived as glimmer's internal dagre clone;
// it moves here so every consumer shares one implementation.
//
// The Spine option is our own non-paper extension for workflow diagrams (a
// guaranteed backbone): spine-forward edges are never reversed, spine nodes
// take strictly increasing ranks, and each spine node sits at its layer's
// median. See Options.Spine.
//
// The package is pure computation — no widget, theme, or rendering
// dependencies. Call it from any layout consumer; pair it with
// github.com/ricochet2200/ariadne/avoid for edge routing.
//
// **invariant:** Arrange is deterministic — same nodes, edges, and Options
// produce byte-identical Layout results.
//
// **invariant:** Arrange is side-effect-free — it never mutates its inputs
// and always returns a Layout with exactly one NodePos per unpinned input
// node and one EdgePath per input edge between unpinned nodes (in the same
// order as the input slices). Pinned nodes and edges touching them are
// omitted; with nothing pinned this is one entry per input.
//
// **invariant:** No two NodePos rectangles overlap in the open interior —
// layers stack by max height plus LayerSep and nodes pack by width plus
// NodeSep, so the embedding is always non-overlapping.
package layered
