package avoid

// Run computes routes for every connector whose route is dirty.
// Clean connectors keep their previously-computed routes — the call
// is idempotent on an unchanged Router state.
//
// Returns the number of routes that were (re)computed by this call,
// and any error encountered. v1 returns an error only if no route
// could be found for at least one dirty connector — partial routes
// for the others still land on their Connector.Route, so callers can
// surface a warning and continue.
func (r *Router) Run() (int, error) {
	if len(r.conns) == 0 {
		return 0, nil
	}
	if r.mode != OrthogonalRouting {
		return 0, errModeNotImplemented(r.mode)
	}

	// Build the obstacle list once per Run from the current shape set.
	// The visibility graph is rebuilt from these every Run; v1 doesn't
	// attempt the libavoid "incremental graph repair" — Run is
	// deterministic and simple, optimisation comes later.
	obstacles := make([]Rect, 0, len(r.shapeOrder))
	for _, id := range r.shapeOrder {
		obstacles = append(obstacles, r.shapes[id].rect)
	}

	// Gather endpoint coordinates so the visibility graph's candidate
	// axes are seeded with the X and Y values the routes need to
	// reach — without this, a free-floating endpoint at (123, 456) on
	// no obstacle edge would have no graph vertex.
	//
	// Per-connector midpoints are also seeded as candidate axes so a
	// route forced to turn at an intermediate X or Y (typically by
	// ConnDir constraints on both endpoints) has at least one usable
	// in-between vertex. Libavoid's full visibility graph generates
	// these via corner-projection rays from every endpoint; v1 uses
	// the midpoint approximation, which is enough for the cases the
	// test corpus exercises and easy to reason about.
	extraPts := make([]Point, 0, 4*len(r.connOrder))
	for _, id := range r.connOrder {
		c := r.conns[id]
		extraPts = append(extraPts, c.src.Pt, c.dst.Pt)
		mid := Point{X: (c.src.Pt.X + c.dst.Pt.X) / 2, Y: (c.src.Pt.Y + c.dst.Pt.Y) / 2}
		extraPts = append(extraPts, mid)
	}

	g := buildVisGraph(obstacles, extraPts, r.penalties.ShapeBufferDistance, r.penalties)

	rerouted := 0
	var firstErr error
	// routedSegs grows as each connector completes; subsequent A*
	// calls in this Run() see those segments and pay CrossingPenalty
	// for each edge that crosses one. The list resets each Run(),
	// so a route doesn't pay for crossings it caused in a previous
	// call.
	var routedSegs []routedSegment
	for _, id := range r.connOrder {
		c := r.conns[id]
		if !c.dirty {
			continue
		}
		srcIdx := g.snapEndpoint(c.src.Pt)
		dstIdx := g.snapEndpoint(c.dst.Pt)
		if srcIdx < 0 || dstIdx < 0 {
			if firstErr == nil {
				firstErr = errEndpointUnreachable{id: c.id}
			}
			continue
		}
		path := findPath(g, srcIdx, dstIdx, c.src.Dirs, c.dst.Dirs, r.penalties, routedSegs)
		if path == nil {
			if firstErr == nil {
				firstErr = errNoRoute{id: c.id}
			}
			continue
		}
		pts := collapseColinear(materialisePath(g, path))
		c.route = PolyLine{Ps: pts}
		c.dirty = false
		rerouted++
		// Register every segment of this route so the next
		// connector's A* charges CrossingPenalty when it would
		// cross one of these.
		for i := 1; i < len(pts); i++ {
			routedSegs = append(routedSegs, makeRoutedSegment(pts[i-1], pts[i]))
		}
	}
	// Post-process: fan out connectors that share an endpoint so the
	// arrowheads land at distinct ports instead of stacking. Pure
	// polyline mutation — the search graph and stored endpoints are
	// not touched. Safe to run even when no group has overlap (the
	// pass is a no-op for singleton groups).
	if rerouted > 0 {
		nudgeShared(r)
	}
	return rerouted, firstErr
}

// materialisePath converts a vertex-index sequence into the Point
// sequence the consumer wants. The router stores points by reference
// via the visibility graph's vertex table; the caller gets a fresh
// slice so subsequent re-routes don't mutate previously-returned
// PolyLines.
func materialisePath(g *visGraph, path []int) []Point {
	out := make([]Point, len(path))
	for i, v := range path {
		out[i] = g.verts[v]
	}
	return out
}

// collapseColinear removes intermediate vertices that are colinear
// with their neighbours — A* produces dense paths on the visibility
// grid (one vertex per candidate axis crossing) but consumers want
// the minimal bend-point list. After collapse, every consecutive
// triple has a 90° turn; the output is the canonical orthogonal
// polyline form.
func collapseColinear(ps []Point) []Point {
	if len(ps) < 3 {
		return ps
	}
	out := ps[:1]
	for i := 1; i < len(ps)-1; i++ {
		prev := out[len(out)-1]
		cur := ps[i]
		next := ps[i+1]
		if (prev.X == cur.X && cur.X == next.X) || (prev.Y == cur.Y && cur.Y == next.Y) {
			continue // cur is colinear — drop it
		}
		out = append(out, cur)
	}
	out = append(out, ps[len(ps)-1])
	return out
}

// errModeNotImplemented signals a Run on a mode the v1 router doesn't
// support yet (only OrthogonalRouting is implemented).
type errModeNotImplemented Mode

func (e errModeNotImplemented) Error() string {
	switch Mode(e) {
	case PolyLineRouting:
		return "avoid: PolyLineRouting not implemented (v1 is orthogonal-only)"
	}
	return "avoid: unknown routing mode"
}

// errEndpointUnreachable signals that an endpoint couldn't be snapped
// onto the visibility graph (typically because no shape or endpoint
// coordinate seeded its axis).
type errEndpointUnreachable struct{ id ConnID }

func (e errEndpointUnreachable) Error() string {
	return "avoid: connector endpoint not reachable (id=" + connIDString(e.id) + ")"
}

// errNoRoute signals A* exhausted the visibility graph without
// reaching the destination — typically a connector boxed in by
// obstacles in every direction.
type errNoRoute struct{ id ConnID }

func (e errNoRoute) Error() string {
	return "avoid: no orthogonal route exists (id=" + connIDString(e.id) + ")"
}

func connIDString(id ConnID) string {
	// Tiny stdlib-free formatter so we don't drag in fmt just for
	// error messages on the hot path.
	if id == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	v := uint32(id)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
