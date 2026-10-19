package avoid

import (
	"math"
	"sort"
)

// nudgeShared runs both nudging passes in the order endpoint →
// interior, so segment-level nudging operates on the already-fanned
// terminal segments produced by endpoint nudging. Both passes are
// guarded by IdealNudgingDistance; the call is a no-op when the
// penalty disables it.
func nudgeShared(r *Router) {
	nudgeSharedEndpoints(r)
	nudgeSharedInteriorSegments(r)
}

// nudgeSharedEndpoints redistributes the route terminals converging
// on each shared endpoint coordinate so every arrowhead lands at a
// distinct port instead of stacking. Source and destination ends
// sharing a point fan JOINTLY: destinations take the first block of
// ports and sources the second (each block ordered by opposite-
// endpoint coordinate so sibling routes don't cross), so an incoming
// tip never lands between two outgoing tails on the same side. Ends
// fanning along different axes — one arriving horizontally, one
// vertically — stack their fans ADJACENT rather than concentric, so
// two arrowheads never share a point from different sides either.
//
// Two refinements keep the fan honest. Pinned ends (ConnEnd.NoNudge)
// freeze their whole axis set: one pinned end pins the group, so a
// fanned fan never orbits a fixed centre. And a connector fanned at
// both ends with only one bend between them (3-point route) skips
// its second fan along the same axis — the shared middle bend
// cannot serve two different offsets, and fanning it twice would
// shear the route diagonal.
//
// **invariant:** after this pass, any two ends sharing a point and a
// fan axis sit at least IdealNudgingDistance apart with all
// destination ends on one side of all source ends; ends on different
// axes clear each other by the same distance. (Free-floating
// directionless ends with no touching segment keep their exact
// point — there is no axis to fan them along.)
func nudgeSharedEndpoints(r *Router) {
	d := r.penalties.IdealNudgingDistance
	if d <= 0 {
		return
	}
	// Group ends by point in deterministic connector order.
	groups := map[Point][]endRef{}
	var order []Point
	for _, c := range r.Connectors() {
		if c.route.Empty() {
			continue // unrouted; nothing to nudge
		}
		for _, atSrc := range []bool{true, false} {
			var p Point
			if atSrc {
				p = c.src.Pt
			} else {
				p = c.dst.Pt
			}
			if _, ok := groups[p]; !ok {
				order = append(order, p)
			}
			groups[p] = append(groups[p], endRef{c: c, atSrc: atSrc})
		}
	}
	// Fixed point order so short routes fanned at both ends settle
	// identically on every run.
	sort.Slice(order, func(i, j int) bool {
		if order[i].X != order[j].X {
			return order[i].X < order[j].X
		}
		return order[i].Y < order[j].Y
	})
	fanned := map[*Connector]axis{}
	for _, pt := range order {
		fanSharedPoint(r, pt, groups[pt], d, fanned)
	}
}

// endRef is one connector end sharing its point with other ends.
type endRef struct {
	c     *Connector
	atSrc bool
}

// fanSharedPoint fans every end sharing pt. Ends split by fan axis
// (perpendicular to their touching segment); each axis set places
// destination ends first, then source ends. The first (largest) set
// centres on pt; the second shifts outward along its own axis so the
// two fans sit adjacent instead of concentric.
func fanSharedPoint(r *Router, pt Point, ends []endRef, d float64, fanned map[*Connector]axis) {
	if len(ends) <= 1 {
		return
	}
	byAxis := map[axis][]endRef{}
	for _, e := range ends {
		dir := touchingSegDir(e.c, e.atSrc)
		if dir == dirNone {
			continue
		}
		ax := axisPerpendicular(dir)
		byAxis[ax] = append(byAxis[ax], e)
	}
	type axisSet struct {
		ax    axis
		seq   []endRef // dst block then src block, each sorted
		width float64  // (n-1)*d spanned by the fan
	}
	var sets []axisSet
	for _, ax := range []axis{axisX, axisY} {
		set := byAxis[ax]
		if len(set) == 0 {
			continue
		}
		if anyPinnedEnd(set) {
			continue
		}
		var dsts, srcs []endRef
		for _, e := range set {
			if e.atSrc {
				srcs = append(srcs, e)
			} else {
				dsts = append(dsts, e)
			}
		}
		// Order each block by the opposite endpoint's coordinate
		// along the fan axis — produces fans whose routes don't
		// cross inside the channel.
		for _, block := range [][]endRef{dsts, srcs} {
			sort.SliceStable(block, func(i, j int) bool {
				pi := otherEndpoint(block[i].c, block[i].atSrc)
				pj := otherEndpoint(block[j].c, block[j].atSrc)
				if ax == axisY {
					return pi.Y < pj.Y
				}
				return pi.X < pj.X
			})
		}
		seq := append(dsts, srcs...)
		sets = append(sets, axisSet{ax: ax, seq: seq, width: float64(len(seq)-1) * d})
	}
	// Larger sets hold the centre; deterministic on ties.
	sort.SliceStable(sets, func(i, j int) bool {
		if len(sets[i].seq) != len(sets[j].seq) {
			return len(sets[i].seq) > len(sets[j].seq)
		}
		return sets[i].ax < sets[j].ax
	})
	for si, s := range sets {
		// The second set's centre steps outward along its own axis
		// past a full spacing plus its own half-width, so the two
		// fans clear each other by at least d (the first set has
		// no extent along the second set's axis).
		shift := 0.0
		if si > 0 {
			shift = d + s.width/2
		}
		sign := outwardSign(r, pt, s.ax)
		if sign != 0 && si > 0 {
			shift *= float64(sign)
		}
		n := len(s.seq)
		for i, e := range s.seq {
			var offset float64
			switch {
			case sign == 0:
				// Symmetric fan around the (possibly shifted) centre.
				offset = shift + (float64(i)-float64(n-1)/2)*d
			case si == 0:
				// One-sided outward fan from the point itself.
				offset = float64(sign) * float64(i) * d
			default:
				// Stacked set with an unsafe axis: fan outward
				// from the shifted centre.
				offset = shift + float64(sign)*float64(i)*d
			}
			if prev, ok := fanned[e.c]; ok && len(e.c.route.Ps) == 3 && prev == s.ax {
				continue
			}
			shiftRouteEndpoint(e.c, pt, offset, s.ax, e.atSrc)
			fanned[e.c] = s.ax
		}
	}
}

// anyPinnedEnd reports whether any end in the set asked to terminate
// exactly at the shared point (ConnEnd.NoNudge on the fanned side).
// One pinned end freezes the whole axis set: fanning the rest around
// a fixed centre would read as a mistake, so the set stacks instead.
func anyPinnedEnd(set []endRef) bool {
	for _, e := range set {
		if e.atSrc && e.c.src.NoNudge {
			return true
		}
		if !e.atSrc && e.c.dst.NoNudge {
			return true
		}
	}
	return false
}

// outwardSign returns +1/-1 when fanning setAx from pt must go
// one-sided: pt sits mid-side and setAx points into/out of the host
// shape, so a symmetric fan would sink half the ports inside the
// card. Returns 0 when a symmetric fan is safe — movement slides
// along the host edge, pt is a corner or free-floating, and either
// direction stays drawable.
func outwardSign(r *Router, pt Point, setAx axis) int {
	for _, s := range r.Shapes() {
		rect := s.Rect()
		onMinX := approxEqual(pt.X, rect.Min.X) && pt.Y > rect.Min.Y && pt.Y < rect.Max.Y
		onMaxX := approxEqual(pt.X, rect.Max.X) && pt.Y > rect.Min.Y && pt.Y < rect.Max.Y
		onMinY := approxEqual(pt.Y, rect.Min.Y) && pt.X > rect.Min.X && pt.X < rect.Max.X
		onMaxY := approxEqual(pt.Y, rect.Max.Y) && pt.X > rect.Min.X && pt.X < rect.Max.X
		if setAx == axisX {
			switch {
			case onMinX && !onMinY && !onMaxY:
				return -1
			case onMaxX && !onMinY && !onMaxY:
				return 1
			}
			return 0
		}
		switch {
		case onMinY && !onMinX && !onMaxX:
			return -1
		case onMaxY && !onMinX && !onMaxX:
			return 1
		}
		return 0
	}
	return 0
}

// axis is the axis along which a coordinate is read.
type axis int

const (
	axisX axis = iota
	axisY
)

// axisPerpendicular returns the axis perpendicular to the direction
// of a segment. A horizontal segment (dirLeft/dirRight) is spread
// on the Y axis; a vertical segment (dirUp/dirDown) is spread on X.
func axisPerpendicular(d segDir) axis {
	switch d {
	case dirLeft, dirRight:
		return axisY
	}
	return axisX
}

// touchingSegDir returns the direction of the segment that touches
// the endpoint we're nudging. For the source end it's the polyline-
// forward direction of the first segment; for the destination end
// it's the polyline-forward direction of the last segment. dirNone
// when the route is too short.
func touchingSegDir(c *Connector, atSrc bool) segDir {
	r := c.route.Ps
	if len(r) < 2 {
		return dirNone
	}
	if atSrc {
		return dirBetween(r[0], r[1])
	}
	return dirBetween(r[len(r)-2], r[len(r)-1])
}

// otherEndpoint returns the route point at the FAR end from the
// endpoint we're nudging. atSrc=true means we're nudging the
// source, so the far end is the destination.
func otherEndpoint(c *Connector, atSrc bool) Point {
	r := c.route.Ps
	if len(r) == 0 {
		return Point{}
	}
	if atSrc {
		return r[len(r)-1]
	}
	return r[0]
}

// nudgeSharedInteriorSegments separates parallel INTERIOR segments
// across different routes that share an axis position, so two
// connectors whose A* routes happen to land on the same channel
// don't draw on top of each other. "Interior" means a segment
// whose both endpoints are non-endpoint vertices — first and last
// segments are anchored to user-supplied endpoints and are
// handled (when shared) by nudgeSharedEndpoints instead.
//
// Algorithm: collect every interior segment across every route,
// group by (orientation, axis position), and for any group of size
// >1 spread the segments along the perpendicular axis with
// IdealNudgingDistance spacing. The order within a group follows
// the source-endpoint position perpendicular to the segment, so
// the fan reads naturally — top sources get the outer-top channel,
// bottom sources the outer-bottom. Routes that don't share a
// channel are untouched.
//
// Cascade rules: shifting a vertical segment's X also shifts the X
// of its two endpoint vertices, which are bend points shared with
// the adjacent horizontal segments — those horizontals stay
// horizontal (the bend's Y is unchanged). Adjacent endpoints of
// the polyline (route's source/destination terminals) are NOT in
// the cascade because interior segments by definition don't touch
// them. Sibling interior segments in the same route mutate
// independently and don't conflict because each is anchored on a
// distinct pair of bend vertices.
func nudgeSharedInteriorSegments(r *Router) {
	d := r.penalties.IdealNudgingDistance
	if d <= 0 {
		return
	}

	var segs []interiorSegRef
	for _, c := range r.Connectors() {
		ps := c.route.Ps
		n := len(ps)
		// Interior segment indices in the route: i in [1, n-3]. The
		// segment from ps[i] to ps[i+1] is interior when neither
		// endpoint of the segment is an endpoint of the route (i>0
		// excludes the first segment; i<n-2 excludes the last).
		for i := 1; i <= n-3; i++ {
			a, b := ps[i], ps[i+1]
			var horiz bool
			var pos, srcPerp, perpLo, perpHi float64
			switch {
			case a.Y == b.Y:
				horiz = true
				pos = a.Y
				srcPerp = c.src.Pt.X
				perpLo, perpHi = a.X, b.X
			case a.X == b.X:
				horiz = false
				pos = a.X
				srcPerp = c.src.Pt.Y
				perpLo, perpHi = a.Y, b.Y
			default:
				continue
			}
			if perpLo > perpHi {
				perpLo, perpHi = perpHi, perpLo
			}
			var absDy float64
			if horiz {
				// For a horizontal segment, the relevant "drop" of
				// the parent route is along X — distance from source
				// to destination on the segment's perpendicular axis.
				absDy = math.Abs(c.dst.Pt.X - c.src.Pt.X)
			} else {
				absDy = math.Abs(c.dst.Pt.Y - c.src.Pt.Y)
			}
			segs = append(segs, interiorSegRef{
				conn: c, idxA: i, idxB: i + 1,
				horiz: horiz, pos: pos,
				perpLo: perpLo, perpHi: perpHi,
				absDy: absDy, srcPerp: srcPerp,
			})
		}
	}

	type groupKey struct {
		horiz bool
		pos   float64
	}
	groups := map[groupKey][]interiorSegRef{}
	for _, s := range segs {
		k := groupKey{s.horiz, s.pos}
		groups[k] = append(groups[k], s)
	}

	// Determinism: process groups in a stable order. The result of
	// segment nudging within one group never depends on the order
	// other groups were processed in (different groups touch
	// different segments), but the connector iteration order is
	// fixed by Router.Connectors() — so this ordering is mostly for
	// debug output consistency.
	var keys []groupKey
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].horiz != keys[j].horiz {
			return keys[i].horiz
		}
		return keys[i].pos < keys[j].pos
	})

	for _, k := range keys {
		group := groups[k]
		if len(group) <= 1 {
			continue
		}
		// A segment that doesn't perpendicular-overlap with any
		// other segment in the group has no visual conflict — leave
		// it at its original axis position so symmetric layouts
		// (e.g., fixture 06's pair of routes whose stems share an X
		// but live in disjoint Y ranges) stay symmetric. Only spread
		// the segments inside an actual overlap CLUSTER.
		for _, comp := range overlapComponents(group) {
			if len(comp) <= 1 {
				continue
			}
			// Within a cluster, the route with the LARGER absolute
			// perpendicular travel needs to bend so the shorter-
			// travel route's incoming horizontal doesn't cross its
			// stem. Sort by |dy| ascending; tiebreak by source perp
			// coord ascending for determinism.
			sort.SliceStable(comp, func(i, j int) bool {
				if comp[i].absDy != comp[j].absDy {
					return comp[i].absDy < comp[j].absDy
				}
				return comp[i].srcPerp < comp[j].srcPerp
			})
			n := len(comp)
			for i, s := range comp {
				offset := (float64(i) - float64(n-1)/2) * d
				shiftInteriorSegment(s, offset)
			}
		}
	}
}

// overlapComponents partitions a same-orientation, same-position
// group of segments into connected components where any two
// segments in the same component have strictly overlapping
// perpendicular ranges. Two segments that only touch at a single
// point (perpLo == other.perpHi) are NOT in the same component
// because they don't visually overlap on a rendered route — that
// boundary case is what keeps fixture 06's two stems at the same
// X (touching at the destination Y, but otherwise disjoint).
func overlapComponents(group []interiorSegRef) [][]interiorSegRef {
	n := len(group)
	if n == 0 {
		return nil
	}
	// Union-find. parent[i] points at the representative of i's
	// component; rank[i] is the tree height for path-compression /
	// union-by-rank.
	parent := make([]int, n)
	rank := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		switch {
		case rank[ra] < rank[rb]:
			parent[ra] = rb
		case rank[ra] > rank[rb]:
			parent[rb] = ra
		default:
			parent[rb] = ra
			rank[ra]++
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			// Strict overlap: ranges share a non-degenerate
			// interval. max(lo) < min(hi).
			lo := group[i].perpLo
			if group[j].perpLo > lo {
				lo = group[j].perpLo
			}
			hi := group[i].perpHi
			if group[j].perpHi < hi {
				hi = group[j].perpHi
			}
			if lo < hi {
				union(i, j)
			}
		}
	}
	bucket := map[int][]interiorSegRef{}
	for i, s := range group {
		bucket[find(i)] = append(bucket[find(i)], s)
	}
	out := make([][]interiorSegRef, 0, len(bucket))
	// Deterministic order: sort components by the representative's
	// original index so output is stable for testing.
	var reps []int
	for r := range bucket {
		reps = append(reps, r)
	}
	sort.Ints(reps)
	for _, r := range reps {
		out = append(out, bucket[r])
	}
	return out
}

// interiorSegRef points at one interior segment of a route: the
// segment between ps[idxA] and ps[idxB] (with idxB == idxA+1). pos
// is the segment's axis position (Y for horizontal, X for
// vertical); perpRange is the segment's perpendicular extent
// (X range for horizontal, Y range for vertical) used by the
// overlap detector; absDy is |source perp coord − destination
// perp coord| of the parent route, used to order sibling segments
// within an overlap component (smaller |dy| → inner channel so the
// route making the longer perpendicular travel bends late enough
// that the shorter-|dy| route's horizontal doesn't cross it); srcPerp
// is the source endpoint's perpendicular coordinate, tiebreaker.
type interiorSegRef struct {
	conn      *Connector
	idxA      int
	idxB      int
	horiz     bool
	pos       float64
	perpLo    float64
	perpHi    float64
	absDy     float64
	srcPerp   float64
}

// shiftInteriorSegment moves the segment ps[idxA]..ps[idxB] by
// offset along the perpendicular axis. Both vertices shift the
// same amount so the segment stays orthogonal; the adjacent
// segments (still orthogonal in the OTHER axis) re-form with new
// connecting coordinates and zero further work.
func shiftInteriorSegment(s interiorSegRef, offset float64) {
	ps := s.conn.route.Ps
	if s.horiz {
		ps[s.idxA].Y += offset
		ps[s.idxB].Y += offset
	} else {
		ps[s.idxA].X += offset
		ps[s.idxB].X += offset
	}
	s.conn.route.Ps = ps
}

// shiftRouteEndpoint moves the route's touched endpoint by `offset`
// along `ax`, cascading the shift to the adjacent bend point so the
// final (or first) segment stays orthogonal. The opposite endpoint
// and any interior bends past the first cascade step are untouched.
//
// The shift only modifies the route polyline; the Connector's
// ConnEnd.Pt (user-supplied coordinate) is preserved.
func shiftRouteEndpoint(c *Connector, sharedPt Point, offset float64, ax axis, atSrc bool) {
	r := c.route.Ps
	if len(r) < 2 {
		return
	}
	// The endpoint slot in the route.
	endIdx := len(r) - 1
	if atSrc {
		endIdx = 0
	}
	// The bend to cascade to (the route's penultimate vertex on the
	// touched side).
	cascadeIdx := endIdx - 1
	if atSrc {
		cascadeIdx = 1
	}

	// Apply the shift in-place; r is the slice header of c.route.Ps,
	// so mutating r[i] mutates the route.
	switch ax {
	case axisX:
		r[endIdx].X = sharedPt.X + offset
		// Cascade: the touching segment is vertical (perpendicular
		// to X spread), so the bend's X also shifts. Its Y is
		// determined by the segment connecting to the segment
		// before, which is horizontal at the bend's existing Y —
		// that Y doesn't need to move.
		r[cascadeIdx].X = sharedPt.X + offset
	case axisY:
		r[endIdx].Y = sharedPt.Y + offset
		// Touching segment is horizontal; the bend's Y shifts to
		// match, the bend's X stays where it was.
		r[cascadeIdx].Y = sharedPt.Y + offset
	}
	c.route.Ps = r
}
