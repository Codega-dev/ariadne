package avoid_test

import (
	"testing"

	"github.com/ricochet2200/ariadne/avoid"
	"github.com/ricochet2200/ariadne/avoid/testdata"
)

// TestCorpus_RouteInvariants runs every fixture in testdata through
// the router and asserts the two package-level invariants on every
// produced route: orthogonal segments only, and no entry into any
// obstacle's open interior. This is the "won't regress" guardrail
// for the whole corpus — visual quality is judged by eye via the
// avoid-gallery output, but routes that violate these invariants
// are wrong regardless of how they look.
func TestCorpus_RouteInvariants(t *testing.T) {
	for _, f := range testdata.Fixtures {
		f := f
		t.Run(f.Name, func(t *testing.T) {
			r := f.Build()
			if _, err := r.Run(); err != nil {
				t.Fatalf("Run: %v", err)
			}
			obstacles := make([]avoid.Rect, 0, len(r.Shapes()))
			for _, s := range r.Shapes() {
				obstacles = append(obstacles, s.Rect())
			}
			conns := r.Connectors()
			if len(conns) == 0 {
				t.Fatalf("fixture has no connectors")
			}
			for _, c := range conns {
				route := c.Route()
				if route.Empty() {
					t.Errorf("connector %d: empty route", c.ID())
					continue
				}
				for i := 1; i < len(route.Ps); i++ {
					a, b := route.Ps[i-1], route.Ps[i]
					if a.X != b.X && a.Y != b.Y {
						t.Errorf("connector %d: non-orthogonal segment %d (%+v -> %+v)", c.ID(), i, a, b)
					}
					if segmentEntersAny(a, b, obstacles) {
						t.Errorf("connector %d: segment %d (%+v -> %+v) enters an obstacle interior",
							c.ID(), i, a, b)
					}
				}
			}
		})
	}
}

// segmentEntersAny mirrors the avoid package's internal segmentBlocked
// using open-interior semantics. Touching a boundary is fine
// (endpoints pin to obstacle borders); only strict-interior crossings
// count as a violation. Kept local to the test so the algorithm
// package doesn't have to export its internal predicate.
func segmentEntersAny(a, b avoid.Point, obs []avoid.Rect) bool {
	if a.X == b.X {
		ymin, ymax := a.Y, b.Y
		if ymin > ymax {
			ymin, ymax = ymax, ymin
		}
		for _, r := range obs {
			if a.X <= r.Min.X || a.X >= r.Max.X {
				continue
			}
			if ymax <= r.Min.Y || ymin >= r.Max.Y {
				continue
			}
			return true
		}
		return false
	}
	xmin, xmax := a.X, b.X
	if xmin > xmax {
		xmin, xmax = xmax, xmin
	}
	for _, r := range obs {
		if a.Y <= r.Min.Y || a.Y >= r.Max.Y {
			continue
		}
		if xmax <= r.Min.X || xmin >= r.Max.X {
			continue
		}
		return true
	}
	return false
}
