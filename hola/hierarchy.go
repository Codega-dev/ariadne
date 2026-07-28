package hola

import "sort"

// placedTree is a tree subgraph after recursive layout. Nodes are
// already in their final positions relative to the tree's bounding
// box top-left at (bbox.minX, bbox.minY); attachX/attachY mark
// where the tree's ROOT sits inside the bbox (used by the caller
// to align the root against the anchor it hangs off of). After
// translation the tree retains its internal shape exactly.
type placedTree struct {
	nodes                  []NodePos
	minX, minY, maxX, maxY int
	rootAttachX, rootAttachY int // root's centre in the tree's pre-translation coordinate frame
}

// width and height return the tree's bounding-box dimensions.
func (pt placedTree) width() int  { return pt.maxX - pt.minX }
func (pt placedTree) height() int { return pt.maxY - pt.minY }

// translate produces a new placedTree shifted by (dx, dy). Original
// values are unchanged.
func (pt placedTree) translate(dx, dy int) placedTree {
	out := placedTree{
		minX: pt.minX + dx, minY: pt.minY + dy,
		maxX: pt.maxX + dx, maxY: pt.maxY + dy,
		rootAttachX: pt.rootAttachX + dx, rootAttachY: pt.rootAttachY + dy,
		nodes: make([]NodePos, len(pt.nodes)),
	}
	for i, n := range pt.nodes {
		out.nodes[i] = NodePos{ID: n.ID, X: n.X + dx, Y: n.Y + dy, W: n.W, H: n.H}
	}
	return out
}

// placeHierarchical produces a recursive Reingold–Tilford-style
// layout of the tree piece, growing in direction `dir`. The output
// has its bounding-box top-left at (0, 0) before any translation —
// callers translate to the target attachment point. Branching nodes
// stack their children laterally, and the parent is centred over
// the child block (or left-aligned, depending on growth direction).
//
// Growth directions:
//   - sideBottom: root at top, children below, lateral = horizontal.
//   - sideTop: root at bottom, children above, lateral = horizontal.
//   - sideRight: root at left, children to the right, lateral = vertical.
//   - sideLeft: root at right, children to the left, lateral = vertical.
//
// The implementation does two passes: first computes each subtree's
// bbox (subtreeDim), then positions each node using those dims to
// align children correctly. Doing it in one pass would require
// re-computing dims at every recursion level — O(n²) instead of O(n).
func placeHierarchical(t treePiece, sizes map[string][2]int, opts Options, dir side) placedTree {
	if len(t.IDs) == 0 {
		return placedTree{}
	}
	childrenOf := childrenMap(t)
	rootID := t.IDs[0]

	// Pre-compute every subtree's bbox so the position pass doesn't
	// re-descend the tree.
	dimCache := map[string][2]int{}
	var dim func(id string) (w, h int)
	dim = func(id string) (w, h int) {
		if d, ok := dimCache[id]; ok {
			return d[0], d[1]
		}
		rw, rh := sizes[id][0], sizes[id][1]
		kids := childrenOf[id]
		if len(kids) == 0 {
			dimCache[id] = [2]int{rw, rh}
			return rw, rh
		}
		switch dir {
		case sideBottom, sideTop:
			// Children stack horizontally; depth grows vertically.
			totalChildW, maxChildH := 0, 0
			for i, c := range kids {
				cw, ch := dim(c)
				if i > 0 {
					totalChildW += opts.NodeSep
				}
				totalChildW += cw
				if ch > maxChildH {
					maxChildH = ch
				}
			}
			if totalChildW < rw {
				totalChildW = rw
			}
			result := [2]int{totalChildW, rh + opts.RankSep + maxChildH}
			dimCache[id] = result
			return result[0], result[1]
		default: // sideRight, sideLeft
			// Children stack vertically; depth grows horizontally.
			totalChildH, maxChildW := 0, 0
			for i, c := range kids {
				cw, ch := dim(c)
				if i > 0 {
					totalChildH += opts.NodeSep
				}
				totalChildH += ch
				if cw > maxChildW {
					maxChildW = cw
				}
			}
			if totalChildH < rh {
				totalChildH = rh
			}
			result := [2]int{rw + opts.RankSep + maxChildW, totalChildH}
			dimCache[id] = result
			return result[0], result[1]
		}
	}

	// Position pass — fills positions[] keyed by id.
	positions := map[string]NodePos{}
	var place func(id string, originX, originY int)
	place = func(id string, originX, originY int) {
		rw, rh := sizes[id][0], sizes[id][1]
		kids := childrenOf[id]
		bboxW, bboxH := dim(id)

		switch dir {
		case sideBottom:
			rootX := originX + (bboxW-rw)/2
			positions[id] = NodePos{ID: id, X: rootX, Y: originY, W: rw, H: rh}
			cy := originY + rh + opts.RankSep
			cx := originX
			for _, c := range kids {
				cw, _ := dim(c)
				place(c, cx, cy)
				cx += cw + opts.NodeSep
			}
		case sideTop:
			// Root at the BOTTOM of its bbox; children above.
			rootX := originX + (bboxW-rw)/2
			rootY := originY + bboxH - rh
			positions[id] = NodePos{ID: id, X: rootX, Y: rootY, W: rw, H: rh}
			cy := originY
			cx := originX
			for _, c := range kids {
				cw, ch := dim(c)
				// Each child's bbox sits flush at the top of the
				// available depth region; the child's root is
				// drawn at the bottom of its own bbox by recursion.
				place(c, cx, cy+(rootY-opts.RankSep-ch-cy))
				_ = ch
				cx += cw + opts.NodeSep
			}
		case sideRight:
			// Root at the LEFT of its bbox; children to the right.
			rootY := originY + (bboxH-rh)/2
			positions[id] = NodePos{ID: id, X: originX, Y: rootY, W: rw, H: rh}
			cx := originX + rw + opts.RankSep
			cy := originY
			for _, c := range kids {
				_, ch := dim(c)
				place(c, cx, cy)
				cy += ch + opts.NodeSep
			}
		case sideLeft:
			// Root at the RIGHT of its bbox; children to the left.
			rootX := originX + bboxW - rw
			rootY := originY + (bboxH-rh)/2
			positions[id] = NodePos{ID: id, X: rootX, Y: rootY, W: rw, H: rh}
			cy := originY
			for _, c := range kids {
				cw, ch := dim(c)
				cx := rootX - opts.RankSep - cw
				place(c, cx, cy)
				cy += ch + opts.NodeSep
			}
		}
	}
	place(rootID, 0, 0)

	// Collect into the placedTree result.
	var nodes []NodePos
	minX, minY := 1<<30, 1<<30
	maxX, maxY := -(1 << 30), -(1 << 30)
	for _, id := range t.IDs {
		p, ok := positions[id]
		if !ok {
			continue // defensive; shouldn't happen
		}
		nodes = append(nodes, p)
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X+p.W > maxX {
			maxX = p.X + p.W
		}
		if p.Y+p.H > maxY {
			maxY = p.Y + p.H
		}
	}
	root := positions[rootID]
	return placedTree{
		nodes: nodes,
		minX:  minX, minY: minY, maxX: maxX, maxY: maxY,
		rootAttachX: root.X + root.W/2,
		rootAttachY: root.Y + root.H/2,
	}
}

// childrenMap returns the parent→[children] adjacency lifted from
// the tree piece's edges, with each child list sorted by ID so the
// recursive layout is deterministic.
func childrenMap(t treePiece) map[string][]string {
	out := map[string][]string{}
	for _, e := range t.Edges {
		out[e.From] = append(out[e.From], e.To)
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}
