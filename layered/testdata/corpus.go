// Package testdata holds the layered gallery fixtures: small named
// graphs that exercise the layout's shapes (chains, splits, backbone
// cycles, reversed ER edges, clusters, disconnected components). The
// corpus test pins numeric invariants over these fixtures and the
// layered-gallery CLI renders each one to SVG for visual review.
package testdata

import "github.com/ricochet2200/ariadne/layered"

// Fixture is one named layout scenario.
type Fixture struct {
	Name  string
	Notes string
	Nodes []layered.Node
	Edges []layered.Edge
	Opts  layered.Options
}

func n(id string) layered.Node { return layered.Node{ID: id, W: 120, H: 60} }

func e(from, to string) layered.Edge { return layered.Edge{From: from, To: to} }

// Fixtures lists every gallery scenario the corpus test scores.
// Adding a use case means appending its fixture here.
var Fixtures = []Fixture{
	{
		Name:  "01-linear-chain",
		Notes: "Four-deep chain: one node per rank, single straight column.",
		Nodes: []layered.Node{n("A"), n("B"), n("C"), n("D")},
		Edges: []layered.Edge{e("A", "B"), e("B", "C"), e("C", "D")},
	},
	{
		Name:  "02-diamond",
		Notes: "Split and rejoin: one fan-out, one merge, no crossings.",
		Nodes: []layered.Node{n("A"), n("B"), n("C"), n("D")},
		Edges: []layered.Edge{e("A", "B"), e("A", "C"), e("B", "D"), e("C", "D")},
	},
	{
		Name:  "03-backbone-cycle",
		Notes: "Workflow shape: A→B→C backbone with a C→B rework return and a B→T terminal. The break must land on the return arc so the column never folds.",
		Nodes: []layered.Node{n("C"), n("B"), n("A"), n("T")},
		Edges: []layered.Edge{e("A", "B"), e("B", "C"), e("C", "B"), e("B", "T")},
		Opts:  layered.Options{Spine: []string{"A", "B", "C"}},
	},
	{
		Name:  "04-reverse-er",
		Notes: "ER shape: FK edges point at referenced tables, so ReverseEdges surfaces the base tables on top.",
		Nodes: []layered.Node{{ID: "users", W: 200, H: 120}, {ID: "groups", W: 200, H: 120}, {ID: "memberships", W: 200, H: 120}},
		Edges: []layered.Edge{e("memberships", "users"), e("memberships", "groups")},
		Opts:  layered.Options{ReverseEdges: true},
	},
	{
		Name:  "05-clusters",
		Notes: "Two filter groups: members pack at NodeSep, the seam between groups breathes at ClusterSep.",
		Nodes: []layered.Node{n("A"), n("B"), n("C"), n("D")},
		Edges: []layered.Edge{e("A", "C"), e("B", "D")},
		Opts:  layered.Options{Clusters: [][]string{{"A", "B"}, {"C", "D"}}},
	},
	{
		Name:  "06-two-components",
		Notes: "Disconnected pair: components stack vertically without overlapping.",
		Nodes: []layered.Node{n("A"), n("B"), n("X"), n("Y")},
		Edges: []layered.Edge{e("A", "B"), e("X", "Y")},
	},
	{
		Name:  "07-shortcut-terminal",
		Notes: "BFS layering residence test: X is pointed to by row-0 A and row-2 C, so it sits with its shortest hop (beside B) instead of stretching deep the way longest-path ranking would place it. Spine A→B→C→D pins the backbone start at A.",
		Nodes: []layered.Node{n("A"), n("B"), n("C"), n("D"), n("X")},
		Edges: []layered.Edge{e("A", "B"), e("B", "C"), e("C", "D"), e("A", "X"), e("C", "X")},
		Opts:  layered.Options{Spine: []string{"A", "B", "C", "D"}},
	},
}
