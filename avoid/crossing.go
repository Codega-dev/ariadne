package avoid

// routedSegment is one orthogonal segment from a previously-
// computed connector route, retained for the duration of a Run()
// so subsequent routes can pay CrossingPenalty for every time
// they cross an already-routed segment. The router accumulates
// these as Run() iterates through dirty connectors; the list
// resets at the start of each Run() so the penalty doesn't leak
// across calls.
//
// horizontal indicates the segment's orientation; pos is the
// Y-coordinate for horizontal segments and the X-coordinate for
// vertical. lo/hi are the perpendicular range (X for horizontal,
// Y for vertical) sorted ascending.
type routedSegment struct {
	horizontal bool
	pos        float64
	lo, hi     float64
}

// makeRoutedSegment builds a routedSegment from two orthogonal-
// segment endpoints. Caller guarantees a.X == b.X || a.Y == b.Y.
func makeRoutedSegment(a, b Point) routedSegment {
	if a.Y == b.Y {
		lo, hi := a.X, b.X
		if lo > hi {
			lo, hi = hi, lo
		}
		return routedSegment{horizontal: true, pos: a.Y, lo: lo, hi: hi}
	}
	lo, hi := a.Y, b.Y
	if lo > hi {
		lo, hi = hi, lo
	}
	return routedSegment{horizontal: false, pos: a.X, lo: lo, hi: hi}
}

// edgeCrossesSegment reports whether the orthogonal edge a-b
// crosses the previously-routed rs. Only perpendicular segments
// cross (a horizontal edge crosses a vertical segment and vice
// versa); same-orientation overlap is handled by nudging, not by
// this predicate. The crossing is strict — endpoints touching
// without entering the interior of both segments don't count.
func edgeCrossesSegment(a, b Point, rs routedSegment) bool {
	edgeHoriz := a.Y == b.Y
	if edgeHoriz == rs.horizontal {
		// Same orientation — not a crossing in the
		// "perpendicular-intersect" sense.
		return false
	}
	if edgeHoriz {
		// Edge horizontal at Y=a.Y. rs vertical at X=rs.pos.
		eLo, eHi := a.X, b.X
		if eLo > eHi {
			eLo, eHi = eHi, eLo
		}
		return rs.pos > eLo && rs.pos < eHi && a.Y > rs.lo && a.Y < rs.hi
	}
	// Edge vertical at X=a.X. rs horizontal at Y=rs.pos.
	eLo, eHi := a.Y, b.Y
	if eLo > eHi {
		eLo, eHi = eHi, eLo
	}
	return rs.pos > eLo && rs.pos < eHi && a.X > rs.lo && a.X < rs.hi
}

// crossingCost returns the total CrossingPenalty owed by edge
// a-b given the list of already-routed segments. Returns 0 when
// either CrossingPenalty is disabled or no crossings exist.
func crossingCost(a, b Point, routed []routedSegment, penalty float64) float64 {
	if penalty <= 0 || len(routed) == 0 {
		return 0
	}
	count := 0
	for i := range routed {
		if edgeCrossesSegment(a, b, routed[i]) {
			count++
		}
	}
	return float64(count) * penalty
}
