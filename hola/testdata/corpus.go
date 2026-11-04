// Package testdata exposes the hola layout test fixtures. Each
// fixture is a named graph plus a short human-facing description
// so the gallery CLI can display the corpus side-by-side.
//
// **invariant:** every fixture has a unique Name, at least one
// node, and every Edge endpoint matches a registered node.
package testdata

import "github.com/ricochet2200/ariadne/hola"

// Fixture is one named layout scenario.
type Fixture struct {
	Name  string
	Notes string
	Nodes []hola.Node
	Edges []hola.Edge
}

// node is a small ergonomic helper so the fixtures below stay
// readable. Defaults to 120×60 — wide enough for a 1-3 word table
// name in the rendered SVG.
func node(id string) hola.Node { return hola.Node{ID: id, W: 120, H: 60} }

// Fixtures is the canonical list, in display order.
var Fixtures = []Fixture{
	{
		Name:  "01-linear-chain",
		Notes: "Four nodes in a single forward chain — the whole graph is one tree.",
		Nodes: []hola.Node{node("A"), node("B"), node("C"), node("D")},
		Edges: []hola.Edge{{From: "A", To: "B"}, {From: "B", To: "C"}, {From: "C", To: "D"}},
	},
	{
		Name:  "02-star",
		Notes: "A hub with four leaves. The hub is the only core node; the leaves are peeled into trees.",
		Nodes: []hola.Node{node("hub"), node("a"), node("b"), node("c"), node("d")},
		Edges: []hola.Edge{{From: "hub", To: "a"}, {From: "hub", To: "b"}, {From: "hub", To: "c"}, {From: "hub", To: "d"}},
	},
	{
		Name:  "03-triangle",
		Notes: "Three-cycle with no leaves — all three nodes are core.",
		Nodes: []hola.Node{node("A"), node("B"), node("C")},
		Edges: []hola.Edge{{From: "A", To: "B"}, {From: "B", To: "C"}, {From: "C", To: "A"}},
	},
	{
		Name:  "04-er-hierarchy",
		Notes: "Classic ER: Users / Groups referenced by Memberships, which is referenced by Tickets.",
		Nodes: []hola.Node{node("Users"), node("Groups"), node("Memberships"), node("Tickets")},
		Edges: []hola.Edge{
			{From: "Memberships", To: "Users"},
			{From: "Memberships", To: "Groups"},
			{From: "Tickets", To: "Memberships"},
		},
	},
	{
		Name:  "05-dense-er",
		Notes: "Six-table ER hierarchy with cross-references — a denser version of the typical schema view.",
		Nodes: []hola.Node{
			node("Users"), node("Groups"), node("Roles"),
			node("Memberships"), node("RolePermissions"),
			node("Tickets"),
		},
		Edges: []hola.Edge{
			{From: "Memberships", To: "Users"},
			{From: "Memberships", To: "Groups"},
			{From: "RolePermissions", To: "Roles"},
			{From: "RolePermissions", To: "Groups"},
			{From: "Tickets", To: "Memberships"},
		},
	},
	{
		Name:  "06-tree-with-branches",
		Notes: "A binary tree of depth 3 — six leaves on the outside, no cycles.",
		Nodes: []hola.Node{
			node("root"), node("L"), node("R"),
			node("LL"), node("LR"), node("RL"), node("RR"),
		},
		Edges: []hola.Edge{
			{From: "root", To: "L"}, {From: "root", To: "R"},
			{From: "L", To: "LL"}, {From: "L", To: "LR"},
			{From: "R", To: "RL"}, {From: "R", To: "RR"},
		},
	},
	{
		Name:  "07-two-components",
		Notes: "Two disconnected pairs. Layout treats each component independently.",
		Nodes: []hola.Node{node("A"), node("B"), node("X"), node("Y")},
		Edges: []hola.Edge{{From: "A", To: "B"}, {From: "X", To: "Y"}},
	},
	{
		Name:  "08-cycle-with-tails",
		Notes: "A triangle core with one tail hanging off each vertex — the tails get peeled into trees.",
		Nodes: []hola.Node{
			node("A"), node("B"), node("C"),
			node("tailA"), node("tailB"), node("tailC"),
		},
		Edges: []hola.Edge{
			{From: "A", To: "B"}, {From: "B", To: "C"}, {From: "C", To: "A"},
			{From: "A", To: "tailA"}, {From: "B", To: "tailB"}, {From: "C", To: "tailC"},
		},
	},
	{
		Name:  "09-isolated-with-cluster",
		Notes: "A connected cluster plus two isolated nodes — the isolated ones park below the rest.",
		Nodes: []hola.Node{
			node("A"), node("B"), node("C"),
			node("lonely1"), node("lonely2"),
		},
		Edges: []hola.Edge{{From: "A", To: "B"}, {From: "B", To: "C"}, {From: "C", To: "A"}},
	},
	{
		Name:  "10-diamond",
		Notes: "Diamond — A splits to B and C, both rejoin at D. Tests rank assignment with multiple parents.",
		Nodes: []hola.Node{node("A"), node("B"), node("C"), node("D")},
		Edges: []hola.Edge{
			{From: "A", To: "B"}, {From: "A", To: "C"},
			{From: "B", To: "D"}, {From: "C", To: "D"},
		},
	},
}
