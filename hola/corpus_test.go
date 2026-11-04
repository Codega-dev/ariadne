package hola_test

import (
	"testing"

	"github.com/ricochet2200/ariadne/hola"
	"github.com/ricochet2200/ariadne/hola/testdata"
)

// TestCorpus_LayoutInvariants runs every fixture through Layout and
// asserts the package's two key invariants on the result: every
// input node has exactly one NodePos in the output, and no two
// NodePos rectangles overlap in the open interior. Visual quality
// is checked separately via the hola-gallery CLI; this test is the
// "won't regress" guardrail.
func TestCorpus_LayoutInvariants(t *testing.T) {
	for _, f := range testdata.Fixtures {
		f := f
		t.Run(f.Name, func(t *testing.T) {
			out := hola.Layout(f.Nodes, f.Edges, hola.Options{})
			if len(out.Nodes) != len(f.Nodes) {
				t.Fatalf("expected %d positions, got %d", len(f.Nodes), len(out.Nodes))
			}
			for i, p := range out.Nodes {
				if p.ID != f.Nodes[i].ID {
					t.Errorf("position %d: got ID %q, want %q", i, p.ID, f.Nodes[i].ID)
				}
			}
			for i := 0; i < len(out.Nodes); i++ {
				a := out.Nodes[i]
				for j := i + 1; j < len(out.Nodes); j++ {
					b := out.Nodes[j]
					if a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y {
						t.Errorf("nodes %q and %q overlap: %+v / %+v", a.ID, b.ID, a, b)
					}
				}
			}
		})
	}
}
