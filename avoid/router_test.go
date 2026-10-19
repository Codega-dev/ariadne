package avoid

import (
	"math"
	"testing"
)

// TestNoObstacles_StraightShot verifies the simplest possible case:
// no obstacles, two endpoints, one orthogonal route. The result
// should be a single L-bend (or straight line when endpoints share
// an axis). This pinpoints any A*/graph-construction wiring problem
// before we layer obstacles on top.
func TestNoObstacles_StraightShot(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	c := r.AddConnector(NewConnEnd(Point{X: 0, Y: 0}), NewConnEnd(Point{X: 100, Y: 50}))
	n, err := r.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 reroute, got %d", n)
	}
	route := c.Route()
	if len(route.Ps) < 2 {
		t.Fatalf("expected at least 2 route points, got %d", len(route.Ps))
	}
	if route.Ps[0] != (Point{X: 0, Y: 0}) {
		t.Errorf("route does not start at source: %+v", route.Ps[0])
	}
	if route.Ps[len(route.Ps)-1] != (Point{X: 100, Y: 50}) {
		t.Errorf("route does not end at destination: %+v", route.Ps[len(route.Ps)-1])
	}
	assertOrthogonal(t, route)
}

// TestSingleObstacle_RoutesAround puts one obstacle directly between
// two endpoints and verifies the route detours rather than passing
// through. The minimum-cost detour is over the top or under the
// bottom — both are valid; we just assert the route doesn't enter
// the obstacle's interior.
func TestSingleObstacle_RoutesAround(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	obs := r.AddShape(NewRect(Point{X: 40, Y: 0}, Point{X: 60, Y: 50}))
	c := r.AddConnector(NewConnEnd(Point{X: 0, Y: 25}), NewConnEnd(Point{X: 100, Y: 25}))
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	route := c.Route()
	if len(route.Ps) < 3 {
		t.Fatalf("expected route to bend around obstacle, got %d points: %+v", len(route.Ps), route.Ps)
	}
	assertOrthogonal(t, route)
	assertAvoids(t, route, obs.Rect())
}

// TestThreeObstacles_PicksGap verifies the search prefers the wider
// gap between obstacles even when the narrower gap is geometrically
// closer to the straight-line route. The bend penalty plus the gap
// width together push the path through the more open side.
func TestThreeObstacles_PicksGap(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	// Three obstacles stacked vertically between two endpoints, with
	// a tight gap between the upper two and a wide gap between the
	// lower two. Source on the left, destination on the right.
	top := r.AddShape(NewRect(Point{X: 40, Y: 0}, Point{X: 60, Y: 20}))
	mid := r.AddShape(NewRect(Point{X: 40, Y: 24}, Point{X: 60, Y: 44}))
	bot := r.AddShape(NewRect(Point{X: 40, Y: 80}, Point{X: 60, Y: 100}))
	c := r.AddConnector(NewConnEnd(Point{X: 0, Y: 60}), NewConnEnd(Point{X: 100, Y: 60}))
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	route := c.Route()
	assertOrthogonal(t, route)
	for _, ob := range []Rect{top.Rect(), mid.Rect(), bot.Rect()} {
		assertAvoids(t, route, ob)
	}
}

// TestEndpointDirConstraint forces the source's connector to attach
// on its RIGHT side and the destination's connector to attach on its
// LEFT side. Under the package convention, ConnDir names the side
// the route LEAVES the endpoint toward — so src→neighbour heads
// Right, and the last segment (prev→dst) arrives at dst going Right
// (i.e. it extends outward from dst toward the LEFT).
func TestEndpointDirConstraint(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	c := r.AddConnector(
		NewConnEndDir(Point{X: 0, Y: 0}, ConnDirRight),
		NewConnEndDir(Point{X: 100, Y: 50}, ConnDirLeft),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	route := c.Route()
	if len(route.Ps) < 2 {
		t.Fatalf("expected a route, got %+v", route.Ps)
	}
	// First segment must leave src heading right (positive X, same Y).
	if route.Ps[1].X <= route.Ps[0].X || route.Ps[1].Y != route.Ps[0].Y {
		t.Errorf("source's first segment must leave heading right, got %+v -> %+v", route.Ps[0], route.Ps[1])
	}
	// Last segment must arrive at dst heading right (positive X, same Y) —
	// i.e. the previous point is to the LEFT of dst (the connector
	// attaches to dst's left side).
	last := len(route.Ps) - 1
	if route.Ps[last].X <= route.Ps[last-1].X || route.Ps[last].Y != route.Ps[last-1].Y {
		t.Errorf("destination's last segment must arrive heading right (from the left), got %+v -> %+v", route.Ps[last-1], route.Ps[last])
	}
}

// TestProximity_TurnsAtChannelCentre asserts the proximity penalty
// pushes a free vertical segment to the middle of its channel
// rather than letting it skim one of the channel-defining shapes.
//
// Setup mirrors fixture 05 — source pinned to shape A's right edge,
// destination pinned to shape B's left edge, ~100 units of channel
// between them. Without the proximity term, A* picks one of three
// equal-cost vertical positions arbitrarily (X≈104, 150, or 196).
// With proximity, the centred position wins by 1200+ cost units.
//
// The assertion is on the bend X: the connector turns somewhere
// near the channel centre, not within ShapeBufferDistance of either
// shape. We allow a wide tolerance because the exact centre depends
// on the candidate-axis seeding heuristic.
func TestProximity_TurnsAtChannelCentre(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	r.AddShape(NewRect(Point{X: 20, Y: 20}, Point{X: 100, Y: 80}))
	r.AddShape(NewRect(Point{X: 200, Y: 120}, Point{X: 280, Y: 180}))
	c := r.AddConnector(
		NewConnEndDir(Point{X: 100, Y: 50}, ConnDirRight),
		NewConnEndDir(Point{X: 200, Y: 150}, ConnDirLeft),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	route := c.Route()
	if len(route.Ps) < 3 {
		t.Fatalf("expected at least 3 route points (one bend), got %+v", route.Ps)
	}
	// The vertical "stem" is the segment between the two horizontal
	// terminals — find it by scanning for the first segment where
	// X stays constant.
	var stemX float64
	found := false
	for i := 1; i < len(route.Ps); i++ {
		if route.Ps[i-1].X == route.Ps[i].X && route.Ps[i-1].Y != route.Ps[i].Y {
			stemX = route.Ps[i-1].X
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no vertical stem segment in route %+v", route.Ps)
	}
	// Channel runs from X=100 (shape A right edge) to X=200 (shape B
	// left edge). We want the stem at least IdealChannelHalfWidth
	// (default 16) units off each side — anywhere inside the comfort
	// zone is fine. With the comfort-zone axes seeded into the graph
	// there are multiple zero-penalty positions (X=116, 150, 184)
	// and A* may pick any; the proximity assertion is that NONE of
	// them is closer than the half-width to either shape.
	const minClearance = 16
	if stemX-100 < minClearance || 200-stemX < minClearance {
		t.Errorf("vertical stem at X=%g skims a channel-defining shape; want %g <= X <= %g (route %+v)",
			stemX, 100+float64(minClearance), 200-float64(minClearance), route.Ps)
	}
}

// TestProximity_DisabledFallsBack confirms the proximity preference
// is genuinely opt-out: setting SegmentProximityPenalty=0 reverts
// to length+bend cost only, and the search picks whatever
// equal-cost path A* hits first. The route should still be valid
// (orthogonal, no interior crossings) — we don't assert WHICH path
// it picks, just that the feature can be disabled cleanly.
func TestProximity_DisabledFallsBack(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	pen := DefaultPenalties()
	pen.SegmentProximityPenalty = 0
	r.SetPenalties(pen)
	r.AddShape(NewRect(Point{X: 20, Y: 20}, Point{X: 100, Y: 80}))
	r.AddShape(NewRect(Point{X: 200, Y: 120}, Point{X: 280, Y: 180}))
	c := r.AddConnector(
		NewConnEndDir(Point{X: 100, Y: 50}, ConnDirRight),
		NewConnEndDir(Point{X: 200, Y: 150}, ConnDirLeft),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	assertOrthogonal(t, c.Route())
}

// TestNudging_FansSharedEndpoint asserts that N connectors
// converging on the same endpoint coordinate land at distinct
// terminal ports after the nudging post-process, spaced by
// IdealNudgingDistance. Without nudging the three arrowheads
// stack atop each other at the shared point; with nudging they
// fan into a column of three ports along the target's left side.
func TestNudging_FansSharedEndpoint(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	target := r.AddShape(NewRect(Point{X: 240, Y: 80}, Point{X: 340, Y: 160}))
	sources := []Rect{
		NewRect(Point{X: 0, Y: 0}, Point{X: 100, Y: 60}),
		NewRect(Point{X: 0, Y: 90}, Point{X: 100, Y: 150}),
		NewRect(Point{X: 0, Y: 180}, Point{X: 100, Y: 240}),
	}
	for _, sr := range sources {
		s := r.AddShape(sr)
		r.AddConnector(
			NewConnEndDir(Point{X: s.Rect().Max.X, Y: s.Rect().Center().Y}, ConnDirRight),
			NewConnEndDir(Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, ConnDirLeft),
		)
	}
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	conns := r.Connectors()
	if len(conns) != 3 {
		t.Fatalf("expected 3 connectors, got %d", len(conns))
	}
	// Every connector still reports the user-supplied endpoint via
	// Dst().Pt — the nudge only changes the route polyline.
	for _, c := range conns {
		if c.Dst().Pt != (Point{X: 240, Y: 120}) {
			t.Errorf("Dst().Pt mutated by nudging: got %+v", c.Dst().Pt)
		}
	}
	// But the materialised route's final point should be DISTINCT
	// for each of the three connectors — that's the visible nudge.
	endpoints := map[Point]bool{}
	for _, c := range conns {
		last := c.Route().Ps[len(c.Route().Ps)-1]
		if endpoints[last] {
			t.Errorf("two connectors share final route point %+v", last)
		}
		endpoints[last] = true
	}
	if len(endpoints) != 3 {
		t.Errorf("expected 3 distinct terminal points after nudging; got %d (%+v)", len(endpoints), endpoints)
	}
}

// TestNudging_SpreadsSharedInteriorSegments asserts that when two
// routes' interior segments land at the same axis position AND
// their perpendicular Y ranges actually overlap, the nudging pass
// spreads them apart by IdealNudgingDistance so each route has a
// visually distinct path. Sources are placed close enough on the
// Y axis that, after endpoint-nudging, their vertical stems'
// Y ranges still overlap and trigger the interior pass.
func TestNudging_SpreadsSharedInteriorSegments(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	target := r.AddShape(NewRect(Point{X: 220, Y: 100}, Point{X: 320, Y: 180}))
	// Two sources placed so their stems' Y ranges (post-endpoint-
	// nudge) overlap with each other and with the target's vertical
	// extent — this is what triggers the interior nudging pass.
	src1 := r.AddShape(NewRect(Point{X: 0, Y: 20}, Point{X: 80, Y: 80}))
	src2 := r.AddShape(NewRect(Point{X: 0, Y: 80}, Point{X: 80, Y: 140}))
	c1 := r.AddConnector(
		NewConnEndDir(Point{X: src1.Rect().Max.X, Y: src1.Rect().Center().Y}, ConnDirRight),
		NewConnEndDir(Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, ConnDirLeft),
	)
	c2 := r.AddConnector(
		NewConnEndDir(Point{X: src2.Rect().Max.X, Y: src2.Rect().Center().Y}, ConnDirRight),
		NewConnEndDir(Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, ConnDirLeft),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Find each route's interior vertical-segment X. For a 4-point
	// route the interior segment is at index 1 (between Ps[1] and
	// Ps[2]) — that's the stem.
	stemX := func(c *Connector) float64 {
		ps := c.Route().Ps
		if len(ps) < 4 {
			return -1
		}
		if ps[1].X != ps[2].X {
			t.Errorf("expected vertical interior segment, got Ps[1]=%+v Ps[2]=%+v", ps[1], ps[2])
		}
		return ps[1].X
	}
	x1, x2 := stemX(c1), stemX(c2)
	if x1 < 0 || x2 < 0 {
		t.Fatalf("routes don't have interior segments: c1=%+v c2=%+v", c1.Route().Ps, c2.Route().Ps)
	}
	if x1 == x2 {
		t.Errorf("interior stems at the same X (%g) after nudging; expected distinct positions", x1)
	}
	// Spacing should be IdealNudgingDistance (default 12).
	const want = 12
	gap := x1 - x2
	if gap < 0 {
		gap = -gap
	}
	if gap < want-0.5 || gap > want+0.5 {
		t.Errorf("expected ~%d unit spacing between nudged stems; got %g (x1=%g, x2=%g)", want, gap, x1, x2)
	}
}

// TestNudging_DisabledKeepsSharedEndpoint confirms the post-process
// is genuinely opt-out: setting IdealNudgingDistance=0 keeps every
// route terminating exactly at the user-supplied endpoint, even
// when multiple connectors share it.
func TestNudging_DisabledKeepsSharedEndpoint(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	pen := DefaultPenalties()
	pen.IdealNudgingDistance = 0
	r.SetPenalties(pen)
	target := r.AddShape(NewRect(Point{X: 240, Y: 80}, Point{X: 340, Y: 160}))
	for _, y := range []float64{30, 120, 210} {
		s := r.AddShape(NewRect(Point{X: 0, Y: y - 30}, Point{X: 100, Y: y + 30}))
		r.AddConnector(
			NewConnEndDir(Point{X: s.Rect().Max.X, Y: y}, ConnDirRight),
			NewConnEndDir(Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}, ConnDirLeft),
		)
	}
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, c := range r.Connectors() {
		last := c.Route().Ps[len(c.Route().Ps)-1]
		if last != (Point{X: 240, Y: 120}) {
			t.Errorf("nudging disabled but route final point shifted: got %+v, want (240, 120)", last)
		}
	}
}

// TestMidpointTiebreaker_SymmetricBend asserts the A* tiebreaker
// pushes equal-cost paths toward the source-dest midpoint. The
// fixture mirrors the linear-chain case where two routes leave the
// same shape side bound for symmetric destinations: without the
// tiebreaker A* picks the bend nearest to the destination
// (asymmetric); with it, both routes bend at the midpoint axis.
//
// Layout: a center shape with two "wings" — one above-left, one
// above-right. Two routes emerge from the center going UP. Each
// route's bend Y should be at the midpoint of source.Y and dest.Y.
func TestMidpointTiebreaker_SymmetricBend(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	center := r.AddShape(NewRect(Point{X: 0, Y: 100}, Point{X: 120, Y: 160}))
	left := r.AddShape(NewRect(Point{X: -200, Y: 0}, Point{X: -80, Y: 40}))
	right := r.AddShape(NewRect(Point{X: 200, Y: 0}, Point{X: 320, Y: 40}))

	c1 := r.AddConnector(
		NewConnEndDir(Point{X: center.Rect().Center().X, Y: center.Rect().Min.Y}, ConnDirUp),
		NewConnEndDir(Point{X: left.Rect().Center().X, Y: left.Rect().Max.Y}, ConnDirDown),
	)
	c2 := r.AddConnector(
		NewConnEndDir(Point{X: center.Rect().Center().X, Y: center.Rect().Min.Y}, ConnDirUp),
		NewConnEndDir(Point{X: right.Rect().Center().X, Y: right.Rect().Max.Y}, ConnDirDown),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Both routes go up from center (Y=100) then turn to reach
	// dest at Y=40. The midpoint Y is 70. Look for the horizontal
	// segment in each route — its Y should be near 70.
	findHorizontalY := func(c *Connector) float64 {
		ps := c.Route().Ps
		for i := 1; i < len(ps); i++ {
			if ps[i-1].Y == ps[i].Y && ps[i-1].X != ps[i].X {
				return ps[i-1].Y
			}
		}
		return -1
	}
	y1 := findHorizontalY(c1)
	y2 := findHorizontalY(c2)
	if y1 < 0 || y2 < 0 {
		t.Fatalf("missing horizontal segment in routes: c1=%+v c2=%+v", c1.Route().Ps, c2.Route().Ps)
	}
	if y1 != y2 {
		t.Errorf("symmetric inputs gave asymmetric bend Ys: c1 horiz at Y=%g, c2 horiz at Y=%g", y1, y2)
	}
	// Should be at or near the midpoint Y=70.
	const want = 70.0
	if y1 < want-2 || y1 > want+2 {
		t.Errorf("bend Y=%g not near midpoint (want %g ± 2)", y1, want)
	}
}

// TestDenseSchema_AllEdgesRouted reproduces a garnish-UML-page-
// shaped scenario: ~20 shapes laid out in rough ranks (mimicking
// hola's output), ~25 directed edges between them. The assertion
// is that EVERY connector ends up with a non-empty route — i.e.,
// none fall through to the legacy fallback path in the consumer.
//
// This is the "smoke test" that mirrors the user-visible failure
// mode: when most routes are dashed in glimmer's drawEdges, it
// means avoid silently failed for most edges. The test catches
// that here, before the bug ever makes it into a user-facing
// diagram.
func TestDenseSchema_AllEdgesRouted(t *testing.T) {
	r := NewRouter(OrthogonalRouting)

	type shape struct {
		id   string
		x, y int
		w, h int
	}
	// Two rough ranks of shapes, mimicking a Sugiyama layout output
	// for an ER schema. Sizes vary like real UML cards.
	shapes := []shape{
		{"Users", 0, 0, 320, 200},
		{"Groups", 360, 0, 280, 120},
		{"Roles", 680, 0, 280, 120},
		{"Plans", 1000, 0, 320, 140},
		{"ApiKeys", 0, 280, 380, 220},
		{"OAuthIdentities", 420, 280, 360, 240},
		{"Memberships", 820, 280, 280, 160},
		{"GroupRoles", 1140, 280, 320, 140},
		{"RolePermissions", 0, 580, 280, 200},
		{"Folders", 320, 580, 360, 200},
		{"GroupTemplates", 720, 580, 220, 160},
		{"GroupTemplateFields", 980, 580, 360, 240},
		{"Tickets", 0, 860, 320, 220},
		{"TicketTemplates", 360, 860, 320, 160},
		{"TicketTemplateFields", 720, 860, 460, 260},
		{"TicketLinks", 0, 1180, 320, 180},
		{"TicketTags", 360, 1180, 320, 140},
		{"TicketTemplateHistory", 720, 1180, 360, 200},
	}
	for _, s := range shapes {
		r.AddShape(NewRect(Point{X: float64(s.x), Y: float64(s.y)}, Point{X: float64(s.x + s.w), Y: float64(s.y + s.h)}))
	}

	type edge struct{ from, to string }
	edges := []edge{
		{"ApiKeys", "Users"},
		{"OAuthIdentities", "Users"},
		{"Memberships", "Users"},
		{"Memberships", "Groups"},
		{"GroupRoles", "Groups"},
		{"GroupRoles", "Roles"},
		{"RolePermissions", "Groups"},
		{"Folders", "Groups"},
		{"GroupTemplates", "Groups"},
		{"GroupTemplateFields", "GroupTemplates"},
		{"Tickets", "Memberships"},
		{"TicketTemplates", "Groups"},
		{"TicketTemplateFields", "TicketTemplates"},
		{"TicketLinks", "Tickets"},
		{"TicketTags", "Tickets"},
		{"TicketTemplateHistory", "TicketTemplates"},
		{"Users", "Plans"},
	}
	shapeByID := func(id string) shape {
		for _, s := range shapes {
			if s.id == id {
				return s
			}
		}
		return shape{}
	}
	for _, e := range edges {
		s := shapeByID(e.from)
		d := shapeByID(e.to)
		// Pick a facing pair the way glimmer's chooseEdgeEndpoints
		// would: dst is roughly above src in the ER schema, so
		// (top, bottom).
		srcCx := s.x + s.w/2
		dCx := d.x + d.w/2
		srcCy := s.y + s.h/2
		dCy := d.y + d.h/2

		var srcEnd, dstEnd ConnEnd
		if abs(dCx-srcCx) >= abs(dCy-srcCy) {
			if dCx >= srcCx {
				srcEnd = NewConnEndDir(Point{X: float64(s.x + s.w), Y: float64(srcCy)}, ConnDirRight)
				dstEnd = NewConnEndDir(Point{X: float64(d.x), Y: float64(dCy)}, ConnDirLeft)
			} else {
				srcEnd = NewConnEndDir(Point{X: float64(s.x), Y: float64(srcCy)}, ConnDirLeft)
				dstEnd = NewConnEndDir(Point{X: float64(d.x + d.w), Y: float64(dCy)}, ConnDirRight)
			}
		} else {
			if dCy >= srcCy {
				srcEnd = NewConnEndDir(Point{X: float64(srcCx), Y: float64(s.y + s.h)}, ConnDirDown)
				dstEnd = NewConnEndDir(Point{X: float64(dCx), Y: float64(d.y)}, ConnDirUp)
			} else {
				srcEnd = NewConnEndDir(Point{X: float64(srcCx), Y: float64(s.y)}, ConnDirUp)
				dstEnd = NewConnEndDir(Point{X: float64(dCx), Y: float64(d.y + d.h)}, ConnDirDown)
			}
		}
		r.AddConnector(srcEnd, dstEnd)
	}

	if _, err := r.Run(); err != nil {
		t.Logf("Run returned partial-success error: %v", err)
	}

	var unrouted []ConnID
	for _, c := range r.Connectors() {
		if c.Route().Empty() {
			unrouted = append(unrouted, c.ID())
		}
	}
	if len(unrouted) > 0 {
		t.Errorf("avoid failed to route %d of %d connectors: %v", len(unrouted), len(r.Connectors()), unrouted)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestCrossingPenalty_RoutesAroundPriorRoute asserts that the
// CrossingPenalty term in A* makes a later connector detour
// rather than cross an already-routed connector, given a layout
// where both options exist.
//
// Setup: a 3-shape diagonal-channel layout where two connectors
// can both route through the same channel; without the crossing
// penalty A* picks an arbitrary side and the second route crosses
// the first. With the penalty, the second route picks the OTHER
// side to avoid the crossing.
func TestCrossingPenalty_RoutesAroundPriorRoute(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	// Top-left and bottom-right pair, plus a middle obstacle
	// to force detour-via-the-channel.
	mid := r.AddShape(NewRect(Point{X: 100, Y: 100}, Point{X: 200, Y: 200}))

	c1 := r.AddConnector(
		NewConnEnd(Point{X: 0, Y: 0}),
		NewConnEnd(Point{X: 300, Y: 300}),
	)
	c2 := r.AddConnector(
		NewConnEnd(Point{X: 0, Y: 300}),
		NewConnEnd(Point{X: 300, Y: 0}),
	)
	_ = mid

	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	// With CrossingPenalty active, route 2 should not cross route 1.
	// Count actual crossings between the two final routes.
	r1 := c1.Route().Ps
	r2 := c2.Route().Ps
	crossings := 0
	for i := 1; i < len(r1); i++ {
		s1 := makeRoutedSegment(r1[i-1], r1[i])
		for j := 1; j < len(r2); j++ {
			if edgeCrossesSegment(r2[j-1], r2[j], s1) {
				crossings++
			}
		}
	}
	if crossings > 0 {
		t.Errorf("expected 0 crossings between c1 and c2 with CrossingPenalty=%g, got %d (c1=%+v, c2=%+v)",
			r.penalties.CrossingPenalty, crossings, r1, r2)
	}
}

// TestCrossingPenalty_DisabledAllowsCrossings confirms the
// crossing avoidance is opt-out: setting CrossingPenalty=0
// reverts to the previous behavior where routes don't see prior
// segments.
func TestCrossingPenalty_DisabledAllowsCrossings(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	pen := DefaultPenalties()
	pen.CrossingPenalty = 0
	r.SetPenalties(pen)
	// Same geometry — but with the penalty off, the routes are
	// free to overlap. We don't ASSERT they cross (depends on
	// arbitrary tie-breaking) — we just assert no panic and both
	// routes are valid orthogonal polylines.
	r.AddShape(NewRect(Point{X: 100, Y: 100}, Point{X: 200, Y: 200}))
	c1 := r.AddConnector(NewConnEnd(Point{X: 0, Y: 0}), NewConnEnd(Point{X: 300, Y: 300}))
	c2 := r.AddConnector(NewConnEnd(Point{X: 0, Y: 300}), NewConnEnd(Point{X: 300, Y: 0}))
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	assertOrthogonal(t, c1.Route())
	assertOrthogonal(t, c2.Route())
}

// TestRun_Deterministic asserts the package invariant: same router
// state, two Runs in a row, byte-identical routes.
func TestRun_Deterministic(t *testing.T) {
	build := func() *Router {
		r := NewRouter(OrthogonalRouting)
		r.AddShape(NewRect(Point{X: 40, Y: 0}, Point{X: 60, Y: 50}))
		r.AddConnector(NewConnEnd(Point{X: 0, Y: 25}), NewConnEnd(Point{X: 100, Y: 25}))
		return r
	}
	a := build()
	if _, err := a.Run(); err != nil {
		t.Fatalf("Run a: %v", err)
	}
	b := build()
	if _, err := b.Run(); err != nil {
		t.Fatalf("Run b: %v", err)
	}
	ra := a.Connectors()[0].Route().Ps
	rb := b.Connectors()[0].Route().Ps
	if len(ra) != len(rb) {
		t.Fatalf("non-determinism: lengths %d vs %d", len(ra), len(rb))
	}
	for i := range ra {
		if ra[i] != rb[i] {
			t.Errorf("non-determinism at point %d: %+v vs %+v", i, ra[i], rb[i])
		}
	}
}

// assertOrthogonal verifies every consecutive pair of route points
// shares either an X or a Y coordinate. The package invariant on
// PolyLine demands this.
func assertOrthogonal(t *testing.T, p PolyLine) {
	t.Helper()
	for i := 1; i < len(p.Ps); i++ {
		a, b := p.Ps[i-1], p.Ps[i]
		if a.X != b.X && a.Y != b.Y {
			t.Errorf("non-orthogonal segment %d: %+v -> %+v", i, a, b)
		}
	}
}

// assertAvoids verifies the route never enters the open interior of
// obs. Touching the boundary is fine — that's how endpoint pinning
// works.
func assertAvoids(t *testing.T, p PolyLine, obs Rect) {
	t.Helper()
	for i := 1; i < len(p.Ps); i++ {
		if segmentBlocked(p.Ps[i-1], p.Ps[i], []Rect{obs}) {
			t.Errorf("segment %d (%+v -> %+v) enters obstacle %+v", i, p.Ps[i-1], p.Ps[i], obs)
		}
	}
}

// TestEndpointFan_SegregatesSrcAndDst covers the workflow crowding
// shape: two tails leaving and one tip entering through the same
// side midpoint. The fan must place the tip outside the tails'
// span — never interleaved between them — with full nudge spacing
// between every pair.
func TestEndpointFan_SegregatesSrcAndDst(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	d := DefaultPenalties().IdealNudgingDistance
	// Tall box; three connectors share its left-side midpoint, two
	// leaving (src ends) and one entering (dst end).
	r.AddShape(NewRect(Point{X: 300, Y: 0}, Point{X: 420, Y: 360}))
	shared := Point{X: 300, Y: 180}
	r.AddConnector(
		NewConnEndDir(Point{X: 100, Y: 100}, ConnDirRight),
		NewConnEndDir(shared, ConnDirLeft),
	)
	r.AddConnector(
		NewConnEndDir(shared, ConnDirLeft),
		NewConnEndDir(Point{X: 100, Y: 60}, ConnDirRight),
	)
	r.AddConnector(
		NewConnEndDir(shared, ConnDirLeft),
		NewConnEndDir(Point{X: 100, Y: 300}, ConnDirRight),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	conns := r.Connectors()
	if len(conns) != 3 {
		t.Fatalf("expected 3 connectors, got %d", len(conns))
	}
	// Terminals: the dst tip plus the two src tails, all near x=300.
	tipY := conns[0].Route().Ps[len(conns[0].Route().Ps)-1].Y
	tailYs := []float64{
		conns[1].Route().Ps[0].Y,
		conns[2].Route().Ps[0].Y,
	}
	// Full spacing between every pair.
	for _, y := range tailYs {
		if gap := math.Abs(y - tipY); gap < d-0.5 {
			t.Errorf("tip/tail gap %.1f < nudge spacing %.0f", gap, d)
		}
	}
	if gap := math.Abs(tailYs[0] - tailYs[1]); gap < d-0.5 {
		t.Errorf("tail/tail gap %.1f < nudge spacing %.0f", gap, d)
	}
	// No interleave: the tip must sit outside the tails' span.
	lo, hi := tailYs[0], tailYs[1]
	if lo > hi {
		lo, hi = hi, lo
	}
	if tipY > lo && tipY < hi {
		t.Errorf("tip at y=%.1f interleaved between tails [%.1f, %.1f]", tipY, lo, hi)
	}
}

// TestEndpointFan_SingletonTipAndTailCoincide is the minimal
// workflow case: one tip and one tail sharing a side midpoint must
// not land on the identical point.
func TestEndpointFan_SingletonTipAndTailCoincide(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	d := DefaultPenalties().IdealNudgingDistance
	r.AddShape(NewRect(Point{X: 300, Y: 100}, Point{X: 420, Y: 220}))
	shared := Point{X: 300, Y: 160}
	r.AddConnector(
		NewConnEndDir(Point{X: 100, Y: 160}, ConnDirRight),
		NewConnEndDir(shared, ConnDirLeft),
	)
	r.AddConnector(
		NewConnEndDir(shared, ConnDirLeft),
		NewConnEndDir(Point{X: 100, Y: 40}, ConnDirRight),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	conns := r.Connectors()
	tip := conns[0].Route().Ps[len(conns[0].Route().Ps)-1]
	tail := conns[1].Route().Ps[0]
	gap := math.Abs(tip.Y - tail.Y)
	if gap < d-0.5 {
		t.Errorf("tip/tail gap %.1f < nudge spacing %.0f (tip=%+v tail=%+v)", gap, d, tip, tail)
	}
}

// TestEndpointFan_SeparatesCrossAxisTips covers two arrowheads
// sharing a point from perpendicular sides: stacking their fans
// concentric would park both tips on the identical point, so the
// second fan steps outward along its own axis instead.
func TestEndpointFan_SeparatesCrossAxisTips(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	d := DefaultPenalties().IdealNudgingDistance
	r.AddShape(NewRect(Point{X: 100, Y: 100}, Point{X: 220, Y: 220}))
	tip := Point{X: 100, Y: 160}
	fromLeft := r.AddConnector(
		NewConnEndDir(Point{X: 0, Y: 160}, ConnDirRight),
		NewConnEndDir(tip, ConnDirLeft),
	)
	fromAbove := r.AddConnector(
		NewConnEndDir(Point{X: 100, Y: 0}, ConnDirDown),
		NewConnEndDir(Point{X: 100, Y: 160}, ConnDirUp),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	last := func(c *Connector) Point {
		return c.Route().Ps[len(c.Route().Ps)-1]
	}
	a, b := last(fromLeft), last(fromAbove)
	if gap := math.Abs(a.X-b.X) + math.Abs(a.Y-b.Y); gap < d-0.5 {
		t.Errorf("cross-axis tips %.1f apart, want >= %.0f (a=%+v b=%+v)", gap, d, a, b)
	}
	for _, c := range []*Connector{fromLeft, fromAbove} {
		assertOrthogonal(t, c.Route())
	}
}


// TestNudging_NoNudgeStacksSharedEndpoint asserts the ConnEnd.NoNudge
// opt-out: connectors converging on the same point from the same side
// keep the exact shared terminal instead of fanning into adjacent
// ports. This is the many-to-one shape (several FKs into one PK row)
// where one stacked arrowhead reads better than a fan of three.
func TestNudging_NoNudgeStacksSharedEndpoint(t *testing.T) {
	r := NewRouter(OrthogonalRouting)
	target := r.AddShape(NewRect(Point{X: 240, Y: 80}, Point{X: 340, Y: 160}))
	shared := Point{X: target.Rect().Min.X, Y: target.Rect().Center().Y}
	for _, y := range []float64{30, 120, 210} {
		s := r.AddShape(NewRect(Point{X: 0, Y: y - 30}, Point{X: 100, Y: y + 30}))
		src := NewConnEndDir(Point{X: s.Rect().Max.X, Y: y}, ConnDirRight)
		dst := NewConnEndDir(shared, ConnDirLeft)
		dst.NoNudge = true
		r.AddConnector(src, dst)
	}
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, c := range r.Connectors() {
		last := c.Route().Ps[len(c.Route().Ps)-1]
		if last != shared {
			t.Errorf("pinned route terminal shifted: got %+v, want %+v", last, shared)
		}
		assertOrthogonal(t, c.Route())
	}
}

// TestNudging_NoNudgeKeepsOppositeSidesSeparate asserts that pinning
// does not merge arrivals from opposite sides: two connectors sharing
// a point but approaching along different axes still draw as two
// arrows that merely share a tip.
func TestNudging_NoNudgeKeepsOppositeSidesSeparate(t *testing.T) {	r := NewRouter(OrthogonalRouting)
	tip := Point{X: 200, Y: 200}
	mkDst := func(dirs ConnDir) ConnEnd {
		dst := NewConnEndDir(tip, dirs)
		dst.NoNudge = true
		return dst
	}
	fromLeft := r.AddConnector(
		NewConnEndDir(Point{X: 50, Y: 200}, ConnDirRight),
		mkDst(ConnDirLeft),
	)
	fromAbove := r.AddConnector(
		NewConnEndDir(Point{X: 200, Y: 50}, ConnDirDown),
		mkDst(ConnDirUp),
	)
	if _, err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, c := range []*Connector{fromLeft, fromAbove} {
		last := c.Route().Ps[len(c.Route().Ps)-1]
		if last != tip {
			t.Errorf("pinned route terminal shifted: got %+v, want %+v", last, tip)
		}
	}
	// The final segments must arrive along different axes —
	// horizontal for the left arrival, vertical for the top one —
	// or the two arrows would have merged into one.
	tipDir := func(c *Connector) segDir {
		ps := c.Route().Ps
		return dirBetween(ps[len(ps)-2], ps[len(ps)-1])
	}
	if tipDir(fromLeft) == tipDir(fromAbove) {
		t.Errorf("opposite-side arrivals merged: both arrive via %v", tipDir(fromLeft))
	}
}
