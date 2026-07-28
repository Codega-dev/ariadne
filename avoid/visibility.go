package avoid

import (
	"math"
	"sort"
)

// visEdge is one outgoing edge from a vertex in the visibility graph,
// carrying the destination vertex's index and the precomputed cost
// of traversing this edge. The cost combines Euclidean length and
// any proximity penalty owed for running close to non-endpoint
// obstacles. Bend penalty is NOT included — that depends on the
// incoming direction at search time and is added by A*.
type visEdge struct {
	to   int
	cost float64
}

// visGraph is the orthogonal visibility graph the path search runs
// over. Vertices live at every (x, y) on the cross product of the
// candidate x-axis and y-axis lines that we extract from obstacle
// edges and connector endpoints. Edges connect grid-adjacent
// vertices when the segment between them clears every obstacle's
// open interior; each edge carries a precomputed cost.
//
// The construction follows the Wybrow paper's static orthogonal
// visibility graph, simplified to a candidate-line grid for v1.
// Future work can prune the grid to only the "useful" corner
// projections; the asymptotic shape is the same and the on-the-grid
// algorithm is easier to reason about and test.
//
// **invariant:** every edge in adj is between two vertices that
// share either an X or a Y coordinate, the open segment between
// them never enters any obstacle in the source rectangle list, and
// the edge's stored cost is greater than or equal to the Euclidean
// distance between its endpoints (proximity penalty is non-negative).
type visGraph struct {
	verts []Point
	// vertIdx maps a Point back to its index in verts. Built once
	// during construction; relied on by endpoint snapping.
	vertIdx map[Point]int
	// adj is the symmetric adjacency list — adj[i] lists every
	// outgoing edge from verts[i] with its precomputed cost.
	adj [][]visEdge
	// xLines and yLines are the sorted unique X and Y candidate
	// coordinates retained for endpoint snapping and debug output.
	xLines, yLines []float64
}

// buildVisGraph constructs the orthogonal visibility graph for the
// given obstacle list. extraPts seeds the candidate axes with extra
// X / Y coordinates so connector endpoints land exactly on grid
// vertices — without this, an endpoint at (123.5, 200.0) sitting on
// no obstacle edge would have no graph vertex and the path search
// would fail to start.
//
// Penalties supplies the proximity weights (IdealChannelHalfWidth +
// SegmentProximityPenalty). Pass DefaultPenalties() — or any custom
// table — to enable the channel-centre preference; pass a Penalties
// with proximity zeroed to use length-only edge costs.
func buildVisGraph(obstacles []Rect, extraPts []Point, bufferDist float64, pen Penalties) *visGraph {
	g := &visGraph{vertIdx: map[Point]int{}}

	// Candidate axis values: every obstacle's edges, plus the
	// endpoints, plus an optional buffer band on either side of each
	// edge so the search can pass JUST outside the obstacle without
	// having to skim its boundary. The buffer is the libavoid
	// shapeBufferDistance (default 4) — picked so routes look visually
	// detached from the shape they're avoiding rather than glued to
	// it.
	xs := []float64{}
	ys := []float64{}
	for _, r := range obstacles {
		xs = append(xs, r.Min.X, r.Max.X)
		ys = append(ys, r.Min.Y, r.Max.Y)
		if bufferDist > 0 {
			xs = append(xs, r.Min.X-bufferDist, r.Max.X+bufferDist)
			ys = append(ys, r.Min.Y-bufferDist, r.Max.Y+bufferDist)
		}
		// Comfort-zone candidates: a route at IdealChannelHalfWidth
		// from the shape's edge pays zero proximity penalty, so
		// giving A* an actual graph vertex right at the zero-penalty
		// boundary lets the search use the comfort zone without
		// having to add an extra bend AND pay for extra distance to
		// get there. Without these, the only zero-penalty options
		// are "far from every shape" coords that may or may not
		// happen to fall on a candidate axis from some other shape.
		if pen.IdealChannelHalfWidth > bufferDist {
			xs = append(xs, r.Min.X-pen.IdealChannelHalfWidth, r.Max.X+pen.IdealChannelHalfWidth)
			ys = append(ys, r.Min.Y-pen.IdealChannelHalfWidth, r.Max.Y+pen.IdealChannelHalfWidth)
		}
	}
	for _, p := range extraPts {
		xs = append(xs, p.X)
		ys = append(ys, p.Y)
	}
	g.xLines = uniqueSorted(xs)
	g.yLines = uniqueSorted(ys)

	// Vertex grid: cross product, dropping any point that lies in an
	// obstacle's OPEN interior (boundary points are kept — they are
	// legal route waypoints and host endpoint pinning).
	for _, x := range g.xLines {
		for _, y := range g.yLines {
			p := Point{X: x, Y: y}
			blocked := false
			for _, r := range obstacles {
				if r.ContainsPoint(p) {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
			g.vertIdx[p] = len(g.verts)
			g.verts = append(g.verts, p)
		}
	}
	g.adj = make([][]visEdge, len(g.verts))

	addEdge := func(a, b int) {
		ap, bp := g.verts[a], g.verts[b]
		cost := euclid(ap, bp) + proximityCost(ap, bp, obstacles, pen)
		g.adj[a] = append(g.adj[a], visEdge{to: b, cost: cost})
		g.adj[b] = append(g.adj[b], visEdge{to: a, cost: cost})
	}

	// Edges: for each x line, sort the live vertices on that line by
	// Y and connect each to the next one when the open segment between
	// them clears every obstacle. Same for each y line.
	byX := map[float64][]int{}
	byY := map[float64][]int{}
	for i, p := range g.verts {
		byX[p.X] = append(byX[p.X], i)
		byY[p.Y] = append(byY[p.Y], i)
	}
	for _, ids := range byX {
		sort.Slice(ids, func(i, j int) bool { return g.verts[ids[i]].Y < g.verts[ids[j]].Y })
		for k := 0; k+1 < len(ids); k++ {
			a, b := ids[k], ids[k+1]
			if !segmentBlocked(g.verts[a], g.verts[b], obstacles) {
				addEdge(a, b)
			}
		}
	}
	for _, ids := range byY {
		sort.Slice(ids, func(i, j int) bool { return g.verts[ids[i]].X < g.verts[ids[j]].X })
		for k := 0; k+1 < len(ids); k++ {
			a, b := ids[k], ids[k+1]
			if !segmentBlocked(g.verts[a], g.verts[b], obstacles) {
				addEdge(a, b)
			}
		}
	}
	return g
}

// proximityCost returns the channel-centre-preference penalty owed
// by the orthogonal segment from a to b given the obstacle list and
// the penalty table. Zero when the segment is at least
// IdealChannelHalfWidth from every non-endpoint obstacle, or when
// proximity is disabled in the penalty table.
//
// Endpoint-attached segments are detected implicitly through the
// strict overlap check: a segment leaving an obstacle's boundary
// shares only one coordinate with that obstacle's parallel face
// range (a single point), so the strict-overlap predicate skips
// the host obstacle and no spurious penalty appears. Pinning to a
// shape's interior is not yet supported and would need explicit
// host-shape tracking.
func proximityCost(a, b Point, obstacles []Rect, pen Penalties) float64 {
	if pen.IdealChannelHalfWidth <= 0 || pen.SegmentProximityPenalty <= 0 {
		return 0
	}

	if a.X == b.X {
		// Vertical segment.
		ymin, ymax := a.Y, b.Y
		if ymin > ymax {
			ymin, ymax = ymax, ymin
		}
		length := ymax - ymin
		if length == 0 {
			return 0
		}
		minDist := math.Inf(1)
		for _, r := range obstacles {
			// Strict Y-overlap: a segment whose Y range merely touches
			// an obstacle's Y range at a single point is treated as
			// "above/below" the obstacle, not "alongside" it, so it
			// doesn't count toward proximity. This is what protects
			// endpoint-attached segments.
			if ymax <= r.Min.Y || ymin >= r.Max.Y {
				continue
			}
			var d float64
			switch {
			case a.X <= r.Min.X:
				d = r.Min.X - a.X
			case a.X >= r.Max.X:
				d = a.X - r.Max.X
			default:
				// Segment X lies inside the obstacle's X range; the
				// graph wouldn't have built this edge unless something
				// went wrong. Treat as "fully blocked" with infinite
				// proximity; the segment_blocked predicate should have
				// already excluded it.
				continue
			}
			if d < minDist {
				minDist = d
			}
		}
		if minDist < pen.IdealChannelHalfWidth {
			return (pen.IdealChannelHalfWidth - minDist) * length * pen.SegmentProximityPenalty
		}
		return 0
	}

	// Horizontal segment (a.Y == b.Y assumed).
	xmin, xmax := a.X, b.X
	if xmin > xmax {
		xmin, xmax = xmax, xmin
	}
	length := xmax - xmin
	if length == 0 {
		return 0
	}
	minDist := math.Inf(1)
	for _, r := range obstacles {
		if xmax <= r.Min.X || xmin >= r.Max.X {
			continue
		}
		var d float64
		switch {
		case a.Y <= r.Min.Y:
			d = r.Min.Y - a.Y
		case a.Y >= r.Max.Y:
			d = a.Y - r.Max.Y
		default:
			continue
		}
		if d < minDist {
			minDist = d
		}
	}
	if minDist < pen.IdealChannelHalfWidth {
		return (pen.IdealChannelHalfWidth - minDist) * length * pen.SegmentProximityPenalty
	}
	return 0
}

// segmentBlocked reports whether the axis-aligned open segment from
// a to b enters the open interior of any rectangle in obstacles.
// Touching a boundary is not blocking — this preserves libavoid's
// "endpoint may pin to a shape's edge" semantics, and lets routes
// graze obstacles when no farther alternative is available.
//
// The function assumes a and b are collinear on either X or Y; the
// caller is responsible for only invoking it on candidate orthogonal
// edges.
func segmentBlocked(a, b Point, obstacles []Rect) bool {
	if a.X == b.X {
		ymin, ymax := a.Y, b.Y
		if ymin > ymax {
			ymin, ymax = ymax, ymin
		}
		for _, r := range obstacles {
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
	// Horizontal segment (a.Y == b.Y assumed).
	xmin, xmax := a.X, b.X
	if xmin > xmax {
		xmin, xmax = xmax, xmin
	}
	for _, r := range obstacles {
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

// uniqueSorted returns vs sorted ascending with duplicates removed
// (within absEps). Used to build the visibility-graph candidate axes
// from the obstacle edge soup.
func uniqueSorted(vs []float64) []float64 {
	if len(vs) == 0 {
		return nil
	}
	sort.Float64s(vs)
	out := vs[:1]
	for _, v := range vs[1:] {
		if !approxEqual(v, out[len(out)-1]) {
			out = append(out, v)
		}
	}
	return out
}

// snapEndpoint returns the graph vertex index closest to p. Endpoint
// snapping is exact for points the visibility graph already contains
// (the construction step seeded extraPts with every endpoint); the
// fallback distance search is defensive for callers that build a graph
// without seeding their endpoints.
func (g *visGraph) snapEndpoint(p Point) int {
	if idx, ok := g.vertIdx[p]; ok {
		return idx
	}
	best := -1
	bestD := -1.0
	for i, v := range g.verts {
		d := absDiff(v.X, p.X) + absDiff(v.Y, p.Y)
		if best == -1 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func absDiff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}
