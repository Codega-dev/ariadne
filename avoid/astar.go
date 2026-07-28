package avoid

import (
	"container/heap"
	"math"
)

// astarNode is one entry in the priority queue used by findPath. We
// track the entering direction so the bend penalty can be applied
// when the next edge turns. dirNone is the starting state — no edge
// arrived at the source yet, so the first edge in any direction is
// counted as free of a bend.
//
// midDist is the Manhattan distance from this node's vertex to the
// midpoint between the route's source and destination endpoints.
// It is consulted as a tiebreaker when two heap entries have the
// same f-score: prefer the vertex closer to the midpoint. Without
// this tiebreaker, symmetric inputs (e.g. two edges from one node
// to two horizontally-mirrored destinations) can settle on
// asymmetric bend positions because A*'s tied paths get picked
// in arbitrary heap order.
type astarNode struct {
	vert    int
	dir     segDir
	g       float64 // cost so far (length + accumulated bend penalties)
	f       float64 // priority = g + heuristic
	midDist float64 // tiebreaker when f is equal
	idx     int     // heap index, maintained by container/heap
}

type segDir uint8

const (
	dirNone segDir = iota
	dirUp
	dirDown
	dirLeft
	dirRight
)

// dirBetween returns the direction of travel from a to b. Caller
// guarantees the two points share either an X or Y axis (they're
// connected by a single orthogonal segment in the visibility graph).
func dirBetween(a, b Point) segDir {
	switch {
	case a.X == b.X && b.Y < a.Y:
		return dirUp
	case a.X == b.X && b.Y > a.Y:
		return dirDown
	case a.Y == b.Y && b.X < a.X:
		return dirLeft
	case a.Y == b.Y && b.X > a.X:
		return dirRight
	}
	return dirNone
}

// matchesConnDir reports whether a segment in direction d is permitted
// by the endpoint's allowed-direction bitmask. dirNone is always
// permitted (it represents "no constraint yet"); any other direction
// is matched against the corresponding ConnDir flag.
func matchesConnDir(d segDir, allowed ConnDir) bool {
	switch d {
	case dirNone:
		return true
	case dirUp:
		return allowed.Has(ConnDirUp)
	case dirDown:
		return allowed.Has(ConnDirDown)
	case dirLeft:
		return allowed.Has(ConnDirLeft)
	case dirRight:
		return allowed.Has(ConnDirRight)
	}
	return false
}

// reverseDir returns the opposite of d (used by the destination
// direction filter: an edge ENTERING the destination from direction
// d must satisfy the endpoint's allowed flags for the OPPOSITE side,
// because "ConnDirLeft" on the destination means the route leaves
// the endpoint toward the left, which from the search's perspective
// is an incoming segment travelling right-to-left, i.e. dirLeft).
//
// In practice the convention we adopt is simpler: ConnDir on the
// destination filters by the direction the SEGMENT travels into the
// destination. So a destination with ConnDirLeft allowed accepts an
// arriving dirLeft segment (the route reaches the point by going
// leftward). No reverse needed.
//
// We keep this function for symmetry with libavoid's source / sink
// direction handling, but the v1 destination filter doesn't call it.
func reverseDir(d segDir) segDir {
	switch d {
	case dirUp:
		return dirDown
	case dirDown:
		return dirUp
	case dirLeft:
		return dirRight
	case dirRight:
		return dirLeft
	}
	return dirNone
}

// findPath runs A* over g from srcIdx to dstIdx and returns the
// vertex sequence of the cheapest path. Cost = total Euclidean
// length + bend*Penalties.Bend per right-angle turn + per-crossing
// CrossingPenalty for each segment of a previously-routed
// connector this edge crosses. Returns nil when the search
// exhausts the graph without reaching dst.
//
// srcDirs / dstDirs restrict which sides the route may leave / enter
// at each endpoint. Pass ConnDirAll to disable the constraint.
//
// routed is the list of segments from connectors already routed in
// this same Run(); A* charges CrossingPenalty for each edge that
// crosses any of them. The list is empty on the first connector
// of a Run() and grows monotonically as routes complete.
func findPath(g *visGraph, srcIdx, dstIdx int, srcDirs, dstDirs ConnDir, p Penalties, routed []routedSegment) []int {
	if srcIdx < 0 || dstIdx < 0 || srcIdx >= len(g.verts) || dstIdx >= len(g.verts) {
		return nil
	}
	if srcIdx == dstIdx {
		return []int{srcIdx}
	}

	src := g.verts[srcIdx]
	dst := g.verts[dstIdx]
	midX := (src.X + dst.X) / 2
	midY := (src.Y + dst.Y) / 2

	// midDistFor returns the Manhattan distance from p to the
	// midpoint between source and dest. Used as the heap tiebreaker
	// — when two paths have the same f-score, expand the one whose
	// current vertex sits closer to the midpoint axis first.
	midDistFor := func(p Point) float64 {
		dx := p.X - midX
		if dx < 0 {
			dx = -dx
		}
		dy := p.Y - midY
		if dy < 0 {
			dy = -dy
		}
		return dx + dy
	}

	// offMidpointPenalty returns a small per-edge cost that an
	// edge pays unless it lies on the source-dest midpoint axis.
	// Horizontal edges at Y=midY and vertical edges at X=midX pay
	// zero; all others pay (bias × edge length). The bias is small
	// enough not to override bend or proximity penalties (so the
	// fundamental routing choice is unchanged), but large enough
	// to differentiate between equal-bend, equal-proximity paths
	// that just happen to use different axis positions. With this
	// term, symmetric inputs settle on midpoint-axis routes
	// instead of dst-adjacent ones.
	const offMidpointBias = 0.1
	offMidpointPenalty := func(a, b Point) float64 {
		segLen := math.Abs(b.X-a.X) + math.Abs(b.Y-a.Y)
		switch {
		case a.Y == b.Y:
			if a.Y == midY {
				return 0
			}
		case a.X == b.X:
			if a.X == midX {
				return 0
			}
		}
		return offMidpointBias * segLen
	}

	// best[vert][dir] = lowest g-cost at which we reached vert with
	// the incoming edge travelling in direction dir. We index by
	// direction because the bend penalty depends on the incoming
	// direction: arriving at a junction from two different directions
	// is genuinely a different state when the next move's bend cost
	// hinges on which way we came in.
	best := make([][5]float64, len(g.verts))
	for i := range best {
		for j := range best[i] {
			best[i][j] = math.Inf(1)
		}
	}
	prev := make(map[[2]int][2]int) // (vert,dir) -> (prevVert, prevDir)

	open := &nodeHeap{}
	heap.Init(open)
	pushNode := func(n *astarNode) { heap.Push(open, n) }

	pushNode(&astarNode{
		vert:    srcIdx,
		dir:     dirNone,
		g:       0,
		f:       heuristic(g.verts[srcIdx], dst),
		midDist: midDistFor(g.verts[srcIdx]),
	})
	best[srcIdx][dirNone] = 0

	for open.Len() > 0 {
		cur := heap.Pop(open).(*astarNode)
		if cur.vert == dstIdx {
			// Path found — walk back through prev. The destination's
			// arriving direction is cur.dir.
			path := []int{cur.vert}
			vd := [2]int{cur.vert, int(cur.dir)}
			for {
				p, ok := prev[vd]
				if !ok {
					break
				}
				path = append(path, p[0])
				vd = p
			}
			// Reverse to source→dest order.
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
			return path
		}
		if cur.g > best[cur.vert][cur.dir] {
			continue // stale entry
		}

		curPt := g.verts[cur.vert]
		for _, e := range g.adj[cur.vert] {
			nb := e.to
			nbPt := g.verts[nb]
			d := dirBetween(curPt, nbPt)
			if d == dirNone {
				continue
			}
			// Source-side direction constraint: when leaving the
			// source vertex, the first edge's direction must match
			// srcDirs. Once we've taken any edge (cur.dir != dirNone)
			// the constraint no longer applies.
			if cur.vert == srcIdx && cur.dir == dirNone {
				if !matchesConnDir(d, srcDirs) {
					continue
				}
			}
			// Destination-side direction constraint: ConnDir on an
			// endpoint names the SIDE OF THE ENDPOINT the segment
			// attaches to. At the destination, that means the segment
			// EXTENDS OUTWARD from dst toward the named side — which
			// is the OPPOSITE of the segment's travel direction at
			// the final hop (the segment moves from prev→dst, so
			// "extends outward from dst" = reverse of travel dir).
			// Hence we flip d before matching dstDirs.
			if nb == dstIdx {
				if !matchesConnDir(reverseDir(d), dstDirs) {
					continue
				}
			}

			// Edge cost is precomputed (length + proximity penalty);
			// the bend penalty depends on the incoming direction so
			// it's applied here at search time. The off-midpoint
			// penalty is also added here because it depends on the
			// connector's midpoint, which is per-A*-call. The
			// crossing penalty is added per edge that crosses an
			// already-routed segment from an earlier connector in
			// the same Run() — that's how subsequent routes learn
			// to avoid weaving through their predecessors.
			cost := cur.g + e.cost + offMidpointPenalty(curPt, nbPt) + crossingCost(curPt, nbPt, routed, p.CrossingPenalty)
			if cur.dir != dirNone && cur.dir != d {
				cost += p.Bend
			}
			if cost < best[nb][d] {
				best[nb][d] = cost
				prev[[2]int{nb, int(d)}] = [2]int{cur.vert, int(cur.dir)}
				pushNode(&astarNode{
					vert:    nb,
					dir:     d,
					g:       cost,
					f:       cost + heuristic(nbPt, dst),
					midDist: midDistFor(nbPt),
				})
			}
		}
	}
	return nil
}

// heuristic returns the Manhattan distance between p and dst. The
// admissibility property holds because every legal path between p and
// dst on an orthogonal grid is at least their Manhattan distance
// long. Manhattan strictly dominates Euclidean for orthogonal grids
// (Euclidean is admissible too but heuristic is loose, slowing the
// search).
func heuristic(p, dst Point) float64 {
	dx := dst.X - p.X
	if dx < 0 {
		dx = -dx
	}
	dy := dst.Y - p.Y
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

// euclid returns the straight-line distance between p and q. For
// orthogonal segments this is just abs(dx)+abs(dy) but we use the
// hypot form so the cost function reads identically to the paper's
// description (and so polyline routing — when added — drops in
// without a separate cost function).
func euclid(p, q Point) float64 {
	dx := p.X - q.X
	dy := p.Y - q.Y
	return math.Hypot(dx, dy)
}

// nodeHeap implements heap.Interface for astarNode pointers, ordered
// by f-score ascending.
type nodeHeap []*astarNode

func (h nodeHeap) Len() int { return len(h) }
func (h nodeHeap) Less(i, j int) bool {
	if h[i].f != h[j].f {
		return h[i].f < h[j].f
	}
	// f-score tie — prefer the entry whose vertex is closer to the
	// midpoint between source and destination. This makes
	// symmetric inputs produce symmetric outputs: two routes with
	// the same geometry up to a mirror end up bending at the same
	// midpoint axis instead of bending toward whichever endpoint
	// happened to be expanded first by heap order.
	return h[i].midDist < h[j].midDist
}
func (h nodeHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i]; h[i].idx = i; h[j].idx = j }
func (h *nodeHeap) Push(x interface{}) { n := x.(*astarNode); n.idx = len(*h); *h = append(*h, n) }
func (h *nodeHeap) Pop() interface{} {
	old := *h
	n := old[len(old)-1]
	*h = old[:len(old)-1]
	return n
}
