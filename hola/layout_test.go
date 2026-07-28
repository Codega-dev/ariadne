package hola

import (
	"testing"
)

// TestLayout_EmptyInput verifies the empty input path returns an
// empty result rather than panicking.
func TestLayout_EmptyInput(t *testing.T) {
	out := Layout(nil, nil, Options{})
	if len(out.Nodes) != 0 {
		t.Errorf("expected empty result, got %d nodes", len(out.Nodes))
	}
}

// TestLayout_SingleNode places one node at the origin with its
// natural size. Used to lock in the "no edges, no graph" path.
func TestLayout_SingleNode(t *testing.T) {
	out := Layout([]Node{{ID: "A", W: 100, H: 50}}, nil, Options{})
	if len(out.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(out.Nodes))
	}
	if out.Nodes[0].ID != "A" || out.Nodes[0].W != 100 || out.Nodes[0].H != 50 {
		t.Errorf("unexpected node: %+v", out.Nodes[0])
	}
}

// TestResolveOverlaps_FixesPair confirms the defensive post-pass
// catches two-node overlap and pushes them apart by the smaller-
// overlap axis. Direct unit test on the helper so any future
// regression on the no-overlap invariant gets caught even when
// the higher-level Layout path drifts.
func TestResolveOverlaps_FixesPair(t *testing.T) {
	positions := []NodePos{
		{ID: "A", X: 0, Y: 0, W: 100, H: 50},
		{ID: "B", X: 30, Y: 10, W: 100, H: 50}, // overlaps with A
	}
	out := resolveOverlaps(positions, Options{NodeSep: 8})
	if len(out) != 2 {
		t.Fatalf("expected 2 positions, got %d", len(out))
	}
	if nodesOverlap(out[0], out[1]) {
		t.Errorf("expected no overlap after resolveOverlaps; got A=%+v B=%+v", out[0], out[1])
	}
}

// TestLayout_NoOverlap_VariedSizes mirrors the garnish UML scenario
// where TableCards have wildly varying widths and heights — the
// case where the previous v0 grid pack was producing overlaps.
// Each node has a different size (some wide, some tall, some
// small) and the test asserts the no-overlap invariant holds
// across every produced position.
func TestLayout_NoOverlap_VariedSizes(t *testing.T) {
	nodes := []Node{
		{ID: "ApiKeys", W: 380, H: 220},
		{ID: "GroupTemplates", W: 200, H: 120},
		{ID: "OAuthIdentities", W: 360, H: 240},
		{ID: "Plans", W: 320, H: 140},
		{ID: "Folders", W: 360, H: 200},
		{ID: "Groups", W: 280, H: 120},
		{ID: "RolePermissions", W: 280, H: 200},
		{ID: "Users", W: 320, H: 200},
		{ID: "TicketTemplateFields", W: 460, H: 260},
		{ID: "TicketTemplates", W: 320, H: 160},
		{ID: "GroupRoles", W: 320, H: 140},
		{ID: "Tickets", W: 320, H: 180},
	}
	edges := []Edge{
		{From: "Folders", To: "Groups"},
		{From: "GroupRoles", To: "Groups"},
		{From: "Tickets", To: "Users"},
		{From: "Tickets", To: "Groups"},
		{From: "TicketTemplates", To: "Groups"},
		{From: "TicketTemplateFields", To: "TicketTemplates"},
		{From: "RolePermissions", To: "Groups"},
	}
	out := Layout(nodes, edges, Options{})
	if len(out.Nodes) != len(nodes) {
		t.Fatalf("expected %d positions, got %d", len(nodes), len(out.Nodes))
	}
	assertNoOverlap(t, out.Nodes)
}

// TestLayout_NoOverlap is the package's core invariant: under no
// input configuration should two output node rectangles overlap.
// This runs a small but varied set of graphs and asserts the
// no-overlap predicate after each.
func TestLayout_NoOverlap(t *testing.T) {
	cases := []struct {
		name  string
		nodes []Node
		edges []Edge
	}{
		{
			name:  "linear-chain",
			nodes: []Node{{ID: "A"}, {ID: "B"}, {ID: "C"}, {ID: "D"}},
			edges: []Edge{{"A", "B"}, {"B", "C"}, {"C", "D"}},
		},
		{
			name:  "star",
			nodes: []Node{{ID: "hub"}, {ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
			edges: []Edge{{"hub", "a"}, {"hub", "b"}, {"hub", "c"}, {"hub", "d"}},
		},
		{
			name:  "triangle-cycle",
			nodes: []Node{{ID: "A"}, {ID: "B"}, {ID: "C"}},
			edges: []Edge{{"A", "B"}, {"B", "C"}, {"C", "A"}},
		},
		{
			name:  "er-shape",
			nodes: []Node{{ID: "Users"}, {ID: "Groups"}, {ID: "Memberships"}, {ID: "Tickets"}},
			edges: []Edge{{"Memberships", "Users"}, {"Memberships", "Groups"}, {"Tickets", "Memberships"}},
		},
		{
			name:  "two-components",
			nodes: []Node{{ID: "A"}, {ID: "B"}, {ID: "X"}, {ID: "Y"}},
			edges: []Edge{{"A", "B"}, {"X", "Y"}},
		},
		{
			name:  "isolated-nodes",
			nodes: []Node{{ID: "lonely1"}, {ID: "A"}, {ID: "B"}, {ID: "lonely2"}},
			edges: []Edge{{"A", "B"}},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			out := Layout(c.nodes, c.edges, Options{})
			if len(out.Nodes) != len(c.nodes) {
				t.Fatalf("expected %d positions, got %d", len(c.nodes), len(out.Nodes))
			}
			assertNoOverlap(t, out.Nodes)
		})
	}
}

// TestLayout_Deterministic locks in the package invariant: same
// input → byte-identical positions across two Layout calls.
func TestLayout_Deterministic(t *testing.T) {
	nodes := []Node{{ID: "A"}, {ID: "B"}, {ID: "C"}, {ID: "D"}, {ID: "E"}}
	edges := []Edge{{"A", "B"}, {"B", "C"}, {"C", "D"}, {"A", "E"}, {"E", "D"}}
	a := Layout(nodes, edges, Options{})
	b := Layout(nodes, edges, Options{})
	if len(a.Nodes) != len(b.Nodes) {
		t.Fatalf("length mismatch: %d vs %d", len(a.Nodes), len(b.Nodes))
	}
	for i := range a.Nodes {
		if a.Nodes[i] != b.Nodes[i] {
			t.Errorf("non-deterministic position at index %d: %+v vs %+v", i, a.Nodes[i], b.Nodes[i])
		}
	}
}

// TestLayout_OutputOrderMatchesInput ensures the result's Nodes
// slice is in the same order as the input — callers that index by
// position rely on this.
func TestLayout_OutputOrderMatchesInput(t *testing.T) {
	nodes := []Node{{ID: "C"}, {ID: "A"}, {ID: "B"}, {ID: "D"}}
	edges := []Edge{{"A", "B"}, {"B", "C"}, {"D", "A"}}
	out := Layout(nodes, edges, Options{})
	if len(out.Nodes) != 4 {
		t.Fatalf("expected 4 positions, got %d", len(out.Nodes))
	}
	want := []string{"C", "A", "B", "D"}
	for i, p := range out.Nodes {
		if p.ID != want[i] {
			t.Errorf("position %d: got %s, want %s", i, p.ID, want[i])
		}
	}
}

// assertNoOverlap verifies every pair of NodePos rectangles has an
// empty open-interior intersection. Touching edges are allowed
// (treepack TIGHT mode would put nodes flush against each other);
// strict-interior overlap is the violation.
func assertNoOverlap(t *testing.T, positions []NodePos) {
	t.Helper()
	for i := 0; i < len(positions); i++ {
		a := positions[i]
		for j := i + 1; j < len(positions); j++ {
			b := positions[j]
			if a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y {
				t.Errorf("nodes %q (%d,%d %dx%d) and %q (%d,%d %dx%d) overlap",
					a.ID, a.X, a.Y, a.W, a.H, b.ID, b.X, b.Y, b.W, b.H)
			}
		}
	}
}
