package hola

// placeTrees computes positions for every node in `trees`, anchored
// against the already-placed core nodes in `coreNodes`. The v0
// placement strategy is intentionally simple — for each tree it
// picks the side of the anchor node facing "outward" (away from
// the core's bounding box centre), lays the tree out as a recursive
// horizontal chain of slots, and tucks the chain flush against
// that side.
//
// Trees attached to the same anchor are stacked on the same side,
// each tree separated by NodeSep. Multiple trees per anchor is
// common in ER diagrams (e.g. one table referenced from several
// leaf tables).
//
// **What HOLA does better that v0 skips**:
//   - Rotation alignment: try rotating subtrees 0°/90°/180°/270°
//     and pick the orientation with the lowest total bend count.
//   - Branching tree shapes: a tree with internal branching gets
//     proper hierarchical placement (children below parent), not
//     a flat chain.
//   - "Plinking": when a tree attaches to a core node that has
//     multiple sides free, pick the side that minimises overlap
//     with adjacent core nodes' future tree attachments.
//
// All three are tracked in doc.go as TODO. v0's result is
// functionally correct (no overlaps, predictable layout) but not
// the polished hand-drawn look the HOLA paper targets.
func placeTrees(coreNodes []NodePos, trees []treePiece, nodeSize map[string][2]int, opts Options) []NodePos {
	if len(trees) == 0 {
		return nil
	}

	coreByID := make(map[string]*NodePos, len(coreNodes))
	for i := range coreNodes {
		coreByID[coreNodes[i].ID] = &coreNodes[i]
	}

	// Compute the core's bounding box once so each tree can decide
	// which side of its anchor faces "outward."
	coreCx, coreCy, haveCoreCentre := coreCentre(coreNodes)

	// Group trees by anchor — multiple trees on one anchor stack
	// along the chosen side.
	type anchorGroup struct {
		anchorID string
		trees    []treePiece
	}
	groupOrder := []string{}
	groupMap := map[string]*anchorGroup{}
	for _, t := range trees {
		if _, ok := groupMap[t.AnchorID]; !ok {
			groupMap[t.AnchorID] = &anchorGroup{anchorID: t.AnchorID}
			groupOrder = append(groupOrder, t.AnchorID)
		}
		groupMap[t.AnchorID].trees = append(groupMap[t.AnchorID].trees, t)
	}
	sortStrings(groupOrder)

	// Single-node-core diagrams (fully-tree-shaped graphs where the
	// centroid is the only core node) read most naturally as a
	// classic top-down hierarchy: root at top, children below.
	// The centre-to-centre side selection degenerates to a tied
	// vector in this case so it gives no useful signal anyway.
	singleCore := len(coreNodes) == 1

	var out []NodePos
	for _, anchorID := range groupOrder {
		grp := groupMap[anchorID]
		anchor := coreByID[anchorID]
		if anchor == nil {
			// Truly orphaned tree (shouldn't normally happen post-
			// decompose-fix). Park as a hierarchy at the origin.
			out = append(out, placeAcyclic(grp.trees, nodeSize, opts, 0, 0)...)
			continue
		}
		var s side
		if singleCore {
			s = sideBottom
		} else {
			s = chooseAnchorSide(anchor, coreCx, coreCy, haveCoreCentre)
		}
		out = append(out, placeAtSide(anchor, s, grp.trees, nodeSize, opts)...)
	}
	return out
}

// coreCentre returns the centroid of the core's bounding box plus a
// flag for "is the core non-empty." When the core is empty, the
// caller falls back to a fixed origin instead of dividing by zero.
func coreCentre(coreNodes []NodePos) (cx, cy float64, ok bool) {
	if len(coreNodes) == 0 {
		return 0, 0, false
	}
	minX, minY := coreNodes[0].X, coreNodes[0].Y
	maxX, maxY := coreNodes[0].X+coreNodes[0].W, coreNodes[0].Y+coreNodes[0].H
	for _, n := range coreNodes[1:] {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+n.W > maxX {
			maxX = n.X + n.W
		}
		if n.Y+n.H > maxY {
			maxY = n.Y + n.H
		}
	}
	return float64(minX+maxX) / 2, float64(minY+maxY) / 2, true
}

// side names the four cardinal attachment sides of a node.
type side int

const (
	sideRight side = iota
	sideLeft
	sideTop
	sideBottom
)

// chooseAnchorSide picks which side of the anchor node a tree
// should hang off. The rule is "outward from the core's centre"
// — vector from core centre to anchor centre, dominant axis wins.
// When the core has no centre (because the whole graph is trees)
// the default is sideRight, matching the natural left-to-right
// reading order.
//
// Zero-vector case: when an anchor sits exactly at the core's
// centroid (e.g., the middle node of a vertically-laid-out
// cycle), the dominant-axis rule degenerates to "absF(0) >=
// absF(0) → sideRight." This is a "good enough" default — the
// back-edge that wraps around the cycle naturally takes the
// LEFT side (avoid prefers the on-midpoint axis when no shape
// is there), so tail-on-right + back-edge-on-left don't
// collide. A real fix is HOLA's rotation alignment (roadmap
// item 3) which picks the side per-tree based on actual crossing
// counts.
func chooseAnchorSide(anchor *NodePos, coreCx, coreCy float64, haveCore bool) side {
	if !haveCore {
		return sideRight
	}
	acx := float64(anchor.X) + float64(anchor.W)/2
	acy := float64(anchor.Y) + float64(anchor.H)/2
	dx := acx - coreCx
	dy := acy - coreCy
	if absF(dx) >= absF(dy) {
		if dx >= 0 {
			return sideRight
		}
		return sideLeft
	}
	if dy >= 0 {
		return sideBottom
	}
	return sideTop
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// placeAtSide tucks the listed trees flush against `side` of the
// anchor using recursive hierarchical layout. Multiple trees stack
// along the perpendicular axis: for sideTop/sideBottom they stack
// horizontally (children all flow vertically away from the
// anchor); for sideLeft/sideRight they stack vertically.
//
// Centring rule: when multiple trees share an anchor, the combined
// "tree block" is centred along the anchor's perpendicular axis so
// the assemblage reads as a balanced fan-out (rather than one
// front-loaded toward one side). For a single tree, the tree is
// centred directly on the anchor's perpendicular midline.
func placeAtSide(anchor *NodePos, s side, trees []treePiece, nodeSize map[string][2]int, opts Options) []NodePos {
	if len(trees) == 0 {
		return nil
	}

	// Lay each tree out at its own (0,0) origin so we can measure
	// the combined block before placing.
	placed := make([]placedTree, len(trees))
	for i, t := range trees {
		placed[i] = placeHierarchical(t, nodeSize, opts, s)
	}

	// Combined block dimensions and per-tree positions WITHIN the
	// block. lateral = along the spread axis; depth = away from the
	// anchor.
	type slot struct{ offset int }
	slots := make([]slot, len(trees))
	lateralTotal := 0
	depthMax := 0
	switch s {
	case sideTop, sideBottom:
		// Lateral = X, depth = Y.
		for i, pt := range placed {
			if i > 0 {
				lateralTotal += opts.NodeSep
			}
			slots[i] = slot{offset: lateralTotal}
			lateralTotal += pt.width()
			if pt.height() > depthMax {
				depthMax = pt.height()
			}
		}
	case sideLeft, sideRight:
		// Lateral = Y, depth = X.
		for i, pt := range placed {
			if i > 0 {
				lateralTotal += opts.NodeSep
			}
			slots[i] = slot{offset: lateralTotal}
			lateralTotal += pt.height()
			if pt.width() > depthMax {
				depthMax = pt.width()
			}
		}
	}

	// Anchor reference points and the block's translation.
	anchorCx := anchor.X + anchor.W/2
	anchorCy := anchor.Y + anchor.H/2

	var blockOriginX, blockOriginY int
	switch s {
	case sideBottom:
		blockOriginX = anchorCx - lateralTotal/2
		blockOriginY = anchor.Y + anchor.H + opts.RankSep
	case sideTop:
		blockOriginX = anchorCx - lateralTotal/2
		blockOriginY = anchor.Y - opts.RankSep - depthMax
	case sideRight:
		blockOriginX = anchor.X + anchor.W + opts.RankSep
		blockOriginY = anchorCy - lateralTotal/2
	case sideLeft:
		blockOriginX = anchor.X - opts.RankSep - depthMax
		blockOriginY = anchorCy - lateralTotal/2
	}

	var out []NodePos
	for i, pt := range placed {
		var dx, dy int
		switch s {
		case sideTop, sideBottom:
			dx = blockOriginX + slots[i].offset - pt.minX
			dy = blockOriginY - pt.minY
		case sideLeft, sideRight:
			dx = blockOriginX - pt.minX
			dy = blockOriginY + slots[i].offset - pt.minY
		}
		out = append(out, pt.translate(dx, dy).nodes...)
	}
	return out
}

// placeAcyclic handles the (now rare) case where a tree piece has
// no core anchor. After the decompose fix this only fires when a
// graph component is genuinely orphaned — every tree-shaped
// component is anchored to its centroid (in coreIDs). Kept as a
// defensive fallback so a malformed input still produces a layout
// instead of an empty result.
//
// Each orphaned tree is laid out hierarchically with sideBottom
// growth (classical top-down) and stacked vertically below the
// previous one.
func placeAcyclic(trees []treePiece, nodeSize map[string][2]int, opts Options, originX, originY int) []NodePos {
	var out []NodePos
	y := originY
	for _, t := range trees {
		pt := placeHierarchical(t, nodeSize, opts, sideBottom)
		dx := originX - pt.minX
		dy := y - pt.minY
		shifted := pt.translate(dx, dy)
		out = append(out, shifted.nodes...)
		y = shifted.maxY + opts.NodeSep
	}
	return out
}

func bboxBottom(ps []NodePos) int {
	if len(ps) == 0 {
		return 0
	}
	maxY := ps[0].Y + ps[0].H
	for _, p := range ps[1:] {
		if p.Y+p.H > maxY {
			maxY = p.Y + p.H
		}
	}
	return maxY
}

func bboxRight(ps []NodePos) int {
	if len(ps) == 0 {
		return 0
	}
	maxX := ps[0].X + ps[0].W
	for _, p := range ps[1:] {
		if p.X+p.W > maxX {
			maxX = p.X + p.W
		}
	}
	return maxX
}
