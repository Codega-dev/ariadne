package hola

// Layout computes positions for every node in `nodes` given the
// directed edges in `edges` and the tuning options in `opts`.
// Output order matches input order.
//
// The pipeline is:
//
//  1. decompose — split the graph into a non-tree CORE and the
//     trees hanging off it. (trees.go)
//  2. layoutCore — assign positions to the core via a Sugiyama-style
//     layered layout. (core.go)
//  3. placeTrees — tuck each tree against its anchor's outward
//     side. (place.go)
//  4. Isolated nodes are parked in a fresh row below the rest of
//     the layout so they're discoverable but don't crowd anything.
//
// **invariant:** the returned slice has exactly one NodePos per
// input Node, in the same order; no two NodePos rectangles overlap
// in the open interior.
func Layout(nodes []Node, edges []Edge, opts Options) LayoutResult {
	opts.applyDefaults()
	if len(nodes) == 0 {
		return LayoutResult{}
	}

	// Pre-index sizes so the layout passes don't need the original
	// slice.
	sizes := make(map[string][2]int, len(nodes))
	for _, n := range nodes {
		w, h := sizeOf(n)
		sizes[n.ID] = [2]int{w, h}
	}

	dec := decompose(nodes, edges)

	var corePositions []NodePos
	switch opts.CoreLayout {
	case CoreLayoutSugiyama:
		corePositions = layoutCore(dec.coreIDs, edges, sizes, opts)
	default:
		corePositions = layoutStress(dec.coreIDs, edges, sizes, opts)
	}
	treePositions := placeTrees(corePositions, dec.trees, sizes, opts)
	isolatedPositions := placeIsolated(dec.isolated, corePositions, treePositions, sizes, opts)

	// Build a lookup so we can return positions in INPUT ORDER —
	// the Layout invariant requires this.
	posByID := make(map[string]NodePos, len(nodes))
	for _, p := range corePositions {
		posByID[p.ID] = p
	}
	for _, p := range treePositions {
		posByID[p.ID] = p
	}
	for _, p := range isolatedPositions {
		posByID[p.ID] = p
	}

	out := LayoutResult{Nodes: make([]NodePos, 0, len(nodes))}
	for _, n := range nodes {
		p, ok := posByID[n.ID]
		if !ok {
			// Defensive: a node that fell out of every phase. Park
			// it at the origin so the output never has a missing
			// entry.
			w, h := sizeOf(n)
			p = NodePos{ID: n.ID, X: 0, Y: 0, W: w, H: h}
		}
		out.Nodes = append(out.Nodes, p)
	}

	// Defensive post-process: the structural layout passes (core +
	// tree placement + isolated grid) handle their own internal
	// non-overlap, but the boundaries between them aren't extent-
	// aware yet. A tree extending sideBottom can spill into the
	// rank below; a tree extending sideRight can collide with the
	// next core node in the same rank. resolveOverlaps catches any
	// remaining cross-phase overlap and pushes the offending nodes
	// apart along the axis of smaller overlap. Idempotent on a
	// layout that's already conflict-free.
	out.Nodes = resolveOverlaps(out.Nodes, opts)
	return out
}

// resolveOverlaps is the safety net that enforces the no-overlap
// invariant. For each overlapping pair, computes the overlap
// rectangle and pushes both nodes apart along the axis where the
// overlap is smaller (the more efficient separation). Iterates
// until no overlaps remain or maxIter is reached — the cap is
// defensive against pathological inputs where the push-apart
// produces new overlaps with other nodes.
//
// **invariant:** after resolveOverlaps returns, no two NodePos
// rectangles overlap in the open interior. If maxIter exceeded
// without convergence, the function still returns the best state
// reached — the calling code's no-overlap invariant would then
// fail loudly via the corpus test.
func resolveOverlaps(positions []NodePos, opts Options) []NodePos {
	const maxIter = 64
	sep := opts.NodeSep
	if sep < 4 {
		sep = 4
	}
	for iter := 0; iter < maxIter; iter++ {
		moved := false
		for i := 0; i < len(positions); i++ {
			for j := i + 1; j < len(positions); j++ {
				if !nodesOverlap(positions[i], positions[j]) {
					continue
				}
				pushApart(&positions[i], &positions[j], sep)
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	return positions
}

func nodesOverlap(a, b NodePos) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// pushApart shifts a and b just far enough to eliminate their
// overlap, plus `sep` extra clearance. Picks the axis with the
// smaller overlap (so the push is the minimum movement needed).
func pushApart(a, b *NodePos, sep int) {
	xOverlap := minInt(a.X+a.W, b.X+b.W) - maxInt(a.X, b.X)
	yOverlap := minInt(a.Y+a.H, b.Y+b.H) - maxInt(a.Y, b.Y)
	if xOverlap <= 0 || yOverlap <= 0 {
		return
	}
	if xOverlap <= yOverlap {
		push := (xOverlap + sep + 1) / 2
		if a.X+a.W/2 < b.X+b.W/2 {
			a.X -= push
			b.X += push
		} else {
			a.X += push
			b.X -= push
		}
		return
	}
	push := (yOverlap + sep + 1) / 2
	if a.Y+a.H/2 < b.Y+b.H/2 {
		a.Y -= push
		b.Y += push
	} else {
		a.Y += push
		b.Y -= push
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// placeIsolated parks degree-0 nodes into a GRID below the rest of
// the figure. The grid has ceil(sqrt(N)) columns so an N-node
// schema with no FKs renders as a roughly-square block rather than
// one giant horizontal row. Within each row, columns track the
// widest node in that column so cards never overlap; rows track
// the tallest node in that row.
//
// Isolated nodes are visually separated from the rest of the
// diagram by 2×NodeSep to make clear they belong to a different
// connected component (or, in the all-isolated case, that there
// is no connecting structure).
func placeIsolated(isolated []string, core, trees []NodePos, sizes map[string][2]int, opts Options) []NodePos {
	if len(isolated) == 0 {
		return nil
	}
	combined := append([]NodePos{}, core...)
	combined = append(combined, trees...)
	x0 := 0
	y0 := 0
	if len(combined) > 0 {
		minX := combined[0].X
		maxY := combined[0].Y + combined[0].H
		for _, p := range combined[1:] {
			if p.X < minX {
				minX = p.X
			}
			if p.Y+p.H > maxY {
				maxY = p.Y + p.H
			}
		}
		x0 = minX
		y0 = maxY + 2*opts.NodeSep
	}

	// Grid dimensions: ceil(sqrt(N)) columns, ceil(N/cols) rows.
	cols := isqrtCeil(len(isolated))
	if cols < 1 {
		cols = 1
	}
	// Per-column max width and per-row max height for clean packing.
	colW := make([]int, cols)
	rowH := []int{}
	for i, id := range isolated {
		row := i / cols
		col := i % cols
		w, h := dim(sizes, id)
		if w > colW[col] {
			colW[col] = w
		}
		for len(rowH) <= row {
			rowH = append(rowH, 0)
		}
		if h > rowH[row] {
			rowH[row] = h
		}
	}
	colX := make([]int, cols)
	colX[0] = x0
	for c := 1; c < cols; c++ {
		colX[c] = colX[c-1] + colW[c-1] + opts.NodeSep
	}
	rowY := make([]int, len(rowH))
	rowY[0] = y0
	for r := 1; r < len(rowH); r++ {
		rowY[r] = rowY[r-1] + rowH[r-1] + opts.RankSep
	}

	out := make([]NodePos, 0, len(isolated))
	for i, id := range isolated {
		row := i / cols
		col := i % cols
		w, h := dim(sizes, id)
		out = append(out, NodePos{ID: id, X: colX[col], Y: rowY[row], W: w, H: h})
	}
	return out
}

// isqrtCeil returns ceil(sqrt(n)) without going through float
// math. Used by the isolated-node grid packer to pick a column
// count that produces a roughly-square block of nodes.
func isqrtCeil(n int) int {
	if n <= 1 {
		return n
	}
	r := 1
	for r*r < n {
		r++
	}
	return r
}

// placeIsolatedRow remains in the file as a legacy helper but is
// no longer called by Layout. It would lay isolated nodes out in
// a single row, which the v0 docstring described; the grid packer
// above supersedes it.
func placeIsolatedRow(isolated []string, core, trees []NodePos, sizes map[string][2]int, opts Options) []NodePos {
	if len(isolated) == 0 {
		return nil
	}
	combined := append([]NodePos{}, core...)
	combined = append(combined, trees...)
	x0 := 0
	y0 := 0
	if len(combined) > 0 {
		minX := combined[0].X
		maxY := combined[0].Y + combined[0].H
		for _, p := range combined[1:] {
			if p.X < minX {
				minX = p.X
			}
			if p.Y+p.H > maxY {
				maxY = p.Y + p.H
			}
		}
		x0 = minX
		y0 = maxY + 2*opts.NodeSep
	}
	out := make([]NodePos, 0, len(isolated))
	x := x0
	for _, id := range isolated {
		w, h := dim(sizes, id)
		out = append(out, NodePos{ID: id, X: x, Y: y0, W: w, H: h})
		x += w + opts.NodeSep
	}
	return out
}
