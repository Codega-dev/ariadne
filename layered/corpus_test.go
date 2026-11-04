package layered_test

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/ariadne/layered/testdata"
)

// TestCorpus_LayoutInvariants runs every fixture through Arrange and
// asserts the package invariants: one NodePos per input node in input
// order, one EdgePath per input edge, and no two rectangles overlapping
// in the open interior. Visual quality is reviewed via the
// layered-gallery CLI; this test is the "won't regress" guardrail.
func TestCorpus_LayoutInvariants(t *testing.T) {
	for _, f := range testdata.Fixtures {
		f := f
		t.Run(f.Name, func(t *testing.T) {
			out := layered.Arrange(f.Nodes, f.Edges, f.Opts)
			if len(out.Nodes) != len(f.Nodes) {
				t.Fatalf("expected %d positions, got %d", len(f.Nodes), len(out.Nodes))
			}
			for i, p := range out.Nodes {
				if p.ID != f.Nodes[i].ID {
					t.Errorf("position %d: got ID %q, want %q", i, p.ID, f.Nodes[i].ID)
				}
			}
			if len(out.Edges) != len(f.Edges) {
				t.Fatalf("expected %d edge paths, got %d", len(f.Edges), len(out.Edges))
			}
			rectOf := map[string][4]int{}
			for i, p := range out.Nodes {
				w, h := f.Nodes[i].W, f.Nodes[i].H
				rectOf[p.ID] = [4]int{p.X, p.Y, w, h}
			}
			ids := make([]string, 0, len(rectOf))
			for id := range rectOf {
				ids = append(ids, id)
			}
			for i := 0; i < len(ids); i++ {
				a := rectOf[ids[i]]
				for j := i + 1; j < len(ids); j++ {
					b := rectOf[ids[j]]
					if a[0] < b[0]+b[2] && a[0]+a[2] > b[0] && a[1] < b[1]+b[3] && a[1]+a[3] > b[1] {
						t.Errorf("nodes %q and %q overlap: %+v / %+v", ids[i], ids[j], a, b)
					}
				}
			}
		})
	}
}

// TestCorpus_Deterministic arranges every fixture twice and demands
// byte-identical results: same input graph and same Options produce the
// same Layout, so gallery goldens and downstream diagrams are stable.
func TestCorpus_Deterministic(t *testing.T) {
	for _, f := range testdata.Fixtures {
		f := f
		t.Run(f.Name, func(t *testing.T) {
			a := layered.Arrange(f.Nodes, f.Edges, f.Opts)
			b := layered.Arrange(f.Nodes, f.Edges, f.Opts)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("second Arrange differs:\nfirst:  %+v\nsecond: %+v", a, b)
			}
		})
	}
}

// TestBackbone_Column pins the Spine hard-coding on the 03-backbone-cycle
// fixture: Y centers strictly increasing in backbone order (the column
// never folds), X centers equal (one straight line), and the terminal
// shares its hub's row.
func TestBackbone_Column(t *testing.T) {
	var f testdata.Fixture
	for _, fx := range testdata.Fixtures {
		if fx.Name == "03-backbone-cycle" {
			f = fx
		}
	}
	if len(f.Nodes) == 0 {
		t.Fatal("03-backbone-cycle fixture missing")
	}
	out := layered.Arrange(f.Nodes, f.Edges, f.Opts)
	pos := map[string]layered.NodePos{}
	for _, p := range out.Nodes {
		pos[p.ID] = p
	}
	cx := func(id string) int { return pos[id].X + 120/2 }
	cy := func(id string) int { return pos[id].Y + 60/2 }
	if !(cy("A") < cy("B") && cy("B") < cy("C")) {
		t.Errorf("spine Y centers = %d,%d,%d, want strictly increasing", cy("A"), cy("B"), cy("C"))
	}
	if cx("A") != cx("B") || cx("B") != cx("C") {
		t.Errorf("spine X centers = %d,%d,%d, want equal", cx("A"), cx("B"), cx("C"))
	}
	if pos["T"].Y != pos["C"].Y {
		t.Errorf("T.Y = %d, C.Y = %d, want same row", pos["T"].Y, pos["C"].Y)
	}
}

// TestReverseEdges_BaseOnTop pins the ER contract: with ReverseEdges, the
// referenced base tables surface above their dependents.
func TestReverseEdges_BaseOnTop(t *testing.T) {
	var f testdata.Fixture
	for _, fx := range testdata.Fixtures {
		if fx.Name == "04-reverse-er" {
			f = fx
		}
	}
	if len(f.Nodes) == 0 {
		t.Fatal("04-reverse-er fixture missing")
	}
	out := layered.Arrange(f.Nodes, f.Edges, f.Opts)
	pos := map[string]layered.NodePos{}
	for _, p := range out.Nodes {
		pos[p.ID] = p
	}
	if !(pos["users"].Y < pos["memberships"].Y && pos["groups"].Y < pos["memberships"].Y) {
		t.Errorf("base tables not above dependent: %+v", pos)
	}
}

// TestShortcut_TerminalSitsWithShortestHop pins BFS layering on the
// 07-shortcut-terminal fixture: X is pointed to by row-0 A and row-2 C,
// so it joins B's row instead of stretching deep the way longest-path
// ranking would place it. Spine members keep backbone order regardless.
func TestShortcut_TerminalSitsWithShortestHop(t *testing.T) {
	var f testdata.Fixture
	for _, fx := range testdata.Fixtures {
		if fx.Name == "07-shortcut-terminal" {
			f = fx
		}
	}
	if len(f.Nodes) == 0 {
		t.Fatal("07-shortcut-terminal fixture missing")
	}
	out := layered.Arrange(f.Nodes, f.Edges, f.Opts)
	pos := map[string]layered.NodePos{}
	for _, p := range out.Nodes {
		pos[p.ID] = p
	}
	if pos["X"].Y != pos["B"].Y {
		t.Errorf("X.Y = %d, B.Y = %d, want same row (shortest hop)", pos["X"].Y, pos["B"].Y)
	}
	ys := []int{pos["A"].Y, pos["B"].Y, pos["C"].Y, pos["D"].Y}
	for i := 1; i < len(ys); i++ {
		if ys[i] <= ys[i-1] {
			t.Errorf("backbone Y not strictly increasing: A=%d B=%d C=%d D=%d",
				ys[0], ys[1], ys[2], ys[3])
			break
		}
	}
}

// TestPinned_ExcludedOmitsPinnedAndIncidentEdges arranges the
// 03-backbone-cycle fixture with its middle spine node pinned: B and every
// edge touching it vanish from the output, the free nodes still arrange in
// input order with no overlaps, and the input slices are unmodified.
func TestPinned_ExcludedOmitsPinnedAndIncidentEdges(t *testing.T) {
	var f testdata.Fixture
	for _, fx := range testdata.Fixtures {
		if fx.Name == "03-backbone-cycle" {
			f = fx
		}
	}
	if len(f.Nodes) == 0 {
		t.Fatal("03-backbone-cycle fixture missing")
	}
	opts := f.Opts
	opts.Pinned = map[string]bool{"B": true}
	out := layered.Arrange(f.Nodes, f.Edges, opts)
	for _, p := range out.Nodes {
		if p.ID == "B" {
			t.Fatalf("pinned node B present in output: %+v", p)
		}
	}
	if len(out.Nodes) != len(f.Nodes)-1 {
		t.Errorf("expected %d positions, got %d", len(f.Nodes)-1, len(out.Nodes))
	}
	for _, ep := range out.Edges {
		if ep.From == "B" || ep.To == "B" {
			t.Errorf("edge touching pinned B present in output: %+v", ep)
		}
	}
	rectOf := map[string][4]int{}
	for _, p := range out.Nodes {
		var w, h int
		for _, n := range f.Nodes {
			if n.ID == p.ID {
				w, h = n.W, n.H
			}
		}
		rectOf[p.ID] = [4]int{p.X, p.Y, w, h}
	}
	ids := make([]string, 0, len(rectOf))
	for id := range rectOf {
		ids = append(ids, id)
	}
	for i := 0; i < len(ids); i++ {
		a := rectOf[ids[i]]
		for j := i + 1; j < len(ids); j++ {
			b := rectOf[ids[j]]
			if a[0] < b[0]+b[2] && a[0]+a[2] > b[0] && a[1] < b[1]+b[3] && a[1]+a[3] > b[1] {
				t.Errorf("free nodes %q and %q overlap: %+v / %+v", ids[i], ids[j], a, b)
			}
		}
	}
	gotIDs := make([]string, len(f.Nodes))
	for i, n := range f.Nodes {
		gotIDs[i] = n.ID
	}
	if !reflect.DeepEqual(gotIDs, []string{"C", "B", "A", "T"}) {
		t.Errorf("Arrange mutated the input slice order: %v", gotIDs)
	}
}
