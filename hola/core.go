package hola

import "sort"

// layoutCore produces positions for the non-tree subgraph identified
// by treeDecomposition.coreIDs. The v0 algorithm is intentionally
// simple — a Sugiyama-style layered layout with longest-path
// ranking and lexicographic within-rank ordering. The HOLA paper's
// stronger approach uses a topology-shape-metric core layout or a
// stress-based optimiser; both are TODO and tracked in doc.go.
//
// The function only returns positions for the core nodes. Tree
// placement (placeTrees) extends the result for the rest of the
// graph.
//
// Returns nil when coreIDs is empty (the whole graph was a tree).
func layoutCore(coreIDs []string, edges []Edge, nodeSize map[string][2]int, opts Options) []NodePos {
	if len(coreIDs) == 0 {
		return nil
	}
	core := map[string]bool{}
	for _, id := range coreIDs {
		core[id] = true
	}

	// Restrict edges to the core subgraph and rank-assign.
	var coreEdges []Edge
	for _, e := range edges {
		if e.From == e.To {
			continue
		}
		if core[e.From] && core[e.To] {
			coreEdges = append(coreEdges, e)
		}
	}
	rank, dagAdj, dagRadj := assignRanks(coreIDs, coreEdges)

	// Group by rank for coordinate assignment.
	byRank := map[int][]string{}
	for _, id := range coreIDs {
		r := rank[id]
		byRank[r] = append(byRank[r], id)
	}
	var ranks []int
	for r := range byRank {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	for _, r := range ranks {
		sort.Strings(byRank[r])
	}

	// Crossing reduction: barycenter heuristic. Iterate alternating
	// forward and reverse sweeps over adjacent rank pairs. In each
	// step, sort the target rank by the average position-index of
	// each node's neighbours in the source rank — nodes pulled
	// toward where their predecessors (or successors, on the
	// reverse sweep) cluster end up with fewer crossings. Four
	// passes (2 fwd + 2 rev) is usually enough; convergence is fast
	// and quality plateaus quickly past that.
	//
	// The standard Sugiyama treatment uses dummy nodes at every
	// intermediate layer for multi-rank edges so the barycenter
	// always operates over adjacent layers. hola v0 skips dummy
	// insertion and instead filters neighbours to the adjacent
	// layer only — approximately correct, and good enough for the
	// modest-sized graphs hola serves today.
	posInLayer := map[string]int{}
	for _, r := range ranks {
		for i, id := range byRank[r] {
			posInLayer[id] = i
		}
	}
	for pass := 0; pass < 2; pass++ {
		for i := 1; i < len(ranks); i++ {
			sortByBarycenter(byRank[ranks[i]], byRank[ranks[i-1]], dagRadj, posInLayer)
		}
		for i := len(ranks) - 2; i >= 0; i-- {
			sortByBarycenter(byRank[ranks[i]], byRank[ranks[i+1]], dagAdj, posInLayer)
		}
	}

	// Layout Y: stack ranks top-down, each rank's Y is the previous
	// rank's bottom + RankSep. The rank's height is the tallest
	// node in it.
	rankHeight := map[int]int{}
	for _, r := range ranks {
		maxH := 0
		for _, id := range byRank[r] {
			_, h := dim(nodeSize, id)
			if h > maxH {
				maxH = h
			}
		}
		rankHeight[r] = maxH
	}
	rankY := map[int]int{}
	y := 0
	for _, r := range ranks {
		rankY[r] = y
		y += rankHeight[r] + opts.RankSep
	}

	// Layout X — initial seed: sequential within each rank, ranks
	// centred around X=0. This is the previous "Sugiyama with
	// sequential X" output; the barycentric refinement below
	// improves on it without losing the rank structure.
	rankWidth := map[int]int{}
	for _, r := range ranks {
		row := byRank[r]
		w := 0
		for i, id := range row {
			if i > 0 {
				w += opts.NodeSep
			}
			nw, _ := dim(nodeSize, id)
			w += nw
		}
		rankWidth[r] = w
	}
	maxW := 0
	for _, w := range rankWidth {
		if w > maxW {
			maxW = w
		}
	}
	nodeX := map[string]int{}
	for _, r := range ranks {
		row := byRank[r]
		x := (maxW - rankWidth[r]) / 2
		for _, id := range row {
			nodeX[id] = x
			nw, _ := dim(nodeSize, id)
			x += nw + opts.NodeSep
		}
	}

	// X refinement: pull each node toward the centroid of its
	// neighbours' Xs. Plain Sugiyama leaves nodes at their seeded
	// sequential X, which produces extremely long edges when a
	// node's neighbours sit at a far-away X. Treating the layout
	// as an undirected graph and iterating barycentric X
	// assignment compacts the diagram — connected nodes cluster
	// vertically aligned with their neighbours — without
	// disturbing the rank structure.
	//
	// Within a rank, the barycenter ORDER (from the crossing-
	// reduction pass above) is preserved by sorting on idealX and
	// reusing the same lexicographic tie-break — same order out
	// in most cases, modulo small reorderings that genuinely
	// shorten edges. After ordering, a left-to-right sweep places
	// each node at max(idealX, leftEdgeOfPrevPlusSep) so the
	// no-overlap invariant holds.
	undirAdj := buildUndirectedAdj(coreEdges)
	const refineIters = 6
	for iter := 0; iter < refineIters; iter++ {
		applyBarycentricX(byRank, ranks, undirAdj, nodeX, nodeSize, opts.NodeSep)
	}

	out := make([]NodePos, 0, len(coreIDs))
	for _, r := range ranks {
		// Re-sort row by final X so the output order is consistent
		// (and so downstream tree placement sees the actual
		// left-to-right order).
		sortedRow := append([]string(nil), byRank[r]...)
		sort.SliceStable(sortedRow, func(i, j int) bool {
			return nodeX[sortedRow[i]] < nodeX[sortedRow[j]]
		})
		byRank[r] = sortedRow
		for _, id := range sortedRow {
			nw, nh := dim(nodeSize, id)
			out = append(out, NodePos{ID: id, X: nodeX[id], Y: rankY[r], W: nw, H: nh})
		}
	}
	return out
}

// buildUndirectedAdj returns the symmetric adjacency map from a
// list of directed edges. Used by the X-refinement pass so
// neighbours pull on each other regardless of edge direction.
func buildUndirectedAdj(edges []Edge) map[string][]string {
	adj := map[string][]string{}
	for _, e := range edges {
		if e.From == e.To {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	return adj
}

// applyBarycentricX is one sweep of the X-refinement pass. For
// each rank, it computes each node's ideal X as the centre of its
// neighbours' centres, then sorts the rank by ideal X and places
// nodes left-to-right with min-separation. Convergence is
// monotonic enough that a handful of sweeps (refineIters above)
// is sufficient.
func applyBarycentricX(byRank map[int][]string, ranks []int, undirAdj map[string][]string, nodeX map[string]int, sizes map[string][2]int, sep int) {
	type rankEntry struct {
		id     string
		idealX int
		w      int
	}
	for _, r := range ranks {
		row := byRank[r]
		entries := make([]rankEntry, 0, len(row))
		for _, id := range row {
			w, _ := dim(sizes, id)
			myCenter := nodeX[id] + w/2
			ideal := myCenter
			if neighbours := undirAdj[id]; len(neighbours) > 0 {
				totalCenter := 0
				count := 0
				for _, n := range neighbours {
					nx, ok := nodeX[n]
					if !ok {
						continue
					}
					nw, _ := dim(sizes, n)
					totalCenter += nx + nw/2
					count++
				}
				if count > 0 {
					ideal = totalCenter / count
				}
			}
			entries = append(entries, rankEntry{id: id, idealX: ideal - w/2, w: w})
		}
		// Sort by ideal X (then ID for stable ties).
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].idealX != entries[j].idealX {
				return entries[i].idealX < entries[j].idealX
			}
			return entries[i].id < entries[j].id
		})
		// Place left-to-right with min separation. First node sits
		// at its ideal X; each subsequent node sits at
		// max(idealX, prevRight+sep).
		cursorX := 1 << 30 // placeholder; cursorSet guards its first use (1<<31 overflows 32-bit int on TinyGo/wasm)
		cursorSet := false
		for _, e := range entries {
			x := e.idealX
			if cursorSet && x < cursorX {
				x = cursorX
			}
			nodeX[e.id] = x
			cursorX = x + e.w + sep
			cursorSet = true
		}
		// Symmetric right-to-left sweep — pulls nodes leftward
		// when the right boundary they were pushed against
		// receded. Without this, the left-to-right sweep can
		// leave nodes hugged tight to one side when the iteration
		// would prefer a more balanced placement.
		sort.SliceStable(entries, func(i, j int) bool {
			return nodeX[entries[i].id] < nodeX[entries[j].id]
		})
		cursorR := 0
		cursorSet = false
		for k := len(entries) - 1; k >= 0; k-- {
			e := entries[k]
			x := nodeX[e.id]
			if cursorSet && x+e.w > cursorR {
				x = cursorR - e.w
			}
			// Don't drag the node BELOW its ideal — that would
			// undo the left-to-right work. Cap at idealX.
			if x < e.idealX {
				x = e.idealX
			}
			nodeX[e.id] = x
			cursorR = x - sep
			cursorSet = true
		}
		// Keep the rank's byRank in barycenter order for the next
		// iteration; we'll re-sort at the very end of layoutCore.
	}
}

// dim returns (w, h) for an id from the precomputed size map. Falls
// back to the default if the id isn't in the map (defensive — the
// caller should pre-populate every id).
func dim(sz map[string][2]int, id string) (int, int) {
	if d, ok := sz[id]; ok {
		return d[0], d[1]
	}
	return 80, 40
}

// assignRanks computes the longest-path layer assignment for the
// core subgraph plus the DAG adjacency (forward + reverse) used
// by the barycenter pass for crossing reduction. Back edges
// (those creating cycles) are reversed first via a DFS pass so
// the assignment runs on a DAG; the returned dagAdj/dagRadj
// reflect those reversals.
func assignRanks(coreIDs []string, edges []Edge) (map[string]int, map[string][]string, map[string][]string) {
	if len(coreIDs) == 0 {
		return nil, nil, nil
	}
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.From] = append(adj[e.From], e.To)
	}
	// Deterministic adjacency order so DFS-based back-edge marking is stable.
	for k := range adj {
		sort.Strings(adj[k])
	}

	// Mark back edges via DFS (Tarjan-style colouring).
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	backEdges := map[[2]string]bool{}
	var dfs func(string)
	dfs = func(u string) {
		color[u] = gray
		for _, v := range adj[u] {
			switch color[v] {
			case white:
				dfs(v)
			case gray:
				// Back edge — reverse it for the DAG.
				backEdges[[2]string{u, v}] = true
			}
		}
		color[u] = black
	}
	// Sort the start order so DFS is deterministic.
	starts := append([]string(nil), coreIDs...)
	sort.Strings(starts)
	for _, id := range starts {
		if color[id] == white {
			dfs(id)
		}
	}

	// Build DAG adjacency + reverse adjacency from the original edges
	// with the back-marked edges flipped.
	dagAdj := map[string][]string{}
	dagRadj := map[string][]string{}
	dagInDeg := map[string]int{}
	for _, id := range coreIDs {
		dagInDeg[id] = 0
	}
	for _, e := range edges {
		f, t := e.From, e.To
		if backEdges[[2]string{f, t}] {
			f, t = t, f
		}
		dagAdj[f] = append(dagAdj[f], t)
		dagRadj[t] = append(dagRadj[t], f)
		dagInDeg[t]++
	}

	// Kahn-style topological order with longest-path rank
	// propagation. Sources (in-degree 0) start at rank 0; every
	// successor's rank is max(predecessor's rank + 1, current).
	rank := map[string]int{}
	for _, id := range coreIDs {
		rank[id] = 0
	}
	queue := []string{}
	for _, id := range coreIDs {
		if dagInDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		nexts := append([]string(nil), dagAdj[u]...)
		sort.Strings(nexts)
		for _, v := range nexts {
			if rank[v] < rank[u]+1 {
				rank[v] = rank[u] + 1
			}
			dagInDeg[v]--
			if dagInDeg[v] == 0 {
				queue = append(queue, v)
			}
		}
	}
	return rank, dagAdj, dagRadj
}

// sortByBarycenter reorders `layer` so each node's position-index
// is close to the average position of its neighbours (predecessors
// or successors, depending on direction of the sweep) in the
// adjacent `referenceLayer`. The neighbours are looked up via
// `neighbourAdj` — pass dagRadj for the up-sweep (sort current
// layer by predecessor positions) or dagAdj for the down-sweep.
//
// Nodes with no neighbours in the reference layer keep their
// current position-index as a tiebreaker so unconnected nodes
// don't get shuffled to one side. Within the SAME barycenter
// value, ties are broken by lexicographic ID for determinism.
//
// posInLayer is updated in place after the sort so subsequent
// sweeps see the new positions.
func sortByBarycenter(layer, referenceLayer []string, neighbourAdj map[string][]string, posInLayer map[string]int) {
	refSet := make(map[string]bool, len(referenceLayer))
	for _, id := range referenceLayer {
		refSet[id] = true
	}
	type entry struct {
		id   string
		bary float64
		orig int
	}
	entries := make([]entry, len(layer))
	for i, id := range layer {
		var total float64
		count := 0
		for _, n := range neighbourAdj[id] {
			if refSet[n] {
				total += float64(posInLayer[n])
				count++
			}
		}
		bary := float64(i) // fallback: keep current position
		if count > 0 {
			bary = total / float64(count)
		}
		entries[i] = entry{id: id, bary: bary, orig: i}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].bary != entries[j].bary {
			return entries[i].bary < entries[j].bary
		}
		return entries[i].id < entries[j].id
	})
	for i, e := range entries {
		layer[i] = e.id
		posInLayer[e.id] = i
	}
}
