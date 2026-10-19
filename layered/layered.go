package layered

import (
	"sort"
)

// Direction selects the primary growth axis of the layered layout.
type Direction int

const (
	// TopDown places layer 0 at the top; later layers grow downward (default).
	TopDown Direction = iota
	// LeftRight places layer 0 at the left; later layers grow rightward.
	LeftRight
)

// Node is the input descriptor for one graph node.
type Node struct {
	ID   string
	W, H int // natural size in pixels; 0 falls back to 80×40
}

// Edge is a directed connection between two nodes by ID.
type Edge struct {
	From, To string
	// Weight biases crossing reduction toward keeping this edge straight:
	// the barycenter is weight-averaged, so heavy edges hold their
	// endpoints aligned while light edges yield. Zero or negative means
	// the default 1. Spine and same-cluster edges earn their boosts
	// inside Arrange; an explicit Weight multiplies on top.
	Weight float64
}

// Point is an integer world-space coordinate, used for edge bend points.
type Point struct {
	X, Y int
}

// Options tunes the Arrange algorithm.
type Options struct {
	Direction Direction
	// NodeSep is the gap between adjacent nodes within the same layer (px).
	// Default 50.
	NodeSep int
	// LayerSep is the gap between successive layers (px). Default 80.
	LayerSep int
	// ComponentSep is the additional gap stacked between disconnected
	// components (px). Default 120.
	ComponentSep int
	// ReverseEdges inverts all edge directions before layout so that the
	// nodes edges point TO (rather than FROM) become the sources placed at
	// rank 0. Use this for ER diagrams where FK edges go FROM a dependent
	// table TO the table it references — reversing them causes the
	// referenced (base) tables to surface at the top.
	ReverseEdges bool
	// Spine names the main path in order (e.g. a workflow's initial state
	// through its successful end state). It switches rank assignment to
	// BFS layering from the backbone start: every layer holds exactly the
	// states the current layer's states point to, so a state reachable
	// directly and via a long chain sits with its shortest hop. The
	// backbone itself is hard-coded, not merely weighted: spine-forward
	// edges are never reversed by cycle removal (a rework loop breaks on
	// its return arc instead of folding the backbone), spine nodes take
	// strictly increasing ranks (one row per backbone step, top to
	// bottom), and each spine node sits at its layer's median with
	// appendages flanking both sides. Consecutive pairs additionally earn
	// a heavy crossing-reduction weight, and coordinate assignment shifts
	// each layer rigidly so the spine node's center sits on the shared
	// spine track — the backbone draws as one straight vertical line with
	// the remaining states as appendages. Empty means no spine (ranks are
	// longest-path depths).
	Spine []string
	// Clusters groups node IDs that should sit tightly together even at
	// the cost of longer edges between groups (e.g. a UML filter group).
	// Members of one cluster pack at NodeSep; the gap between two
	// different clusters is ClusterSep. A node in no cluster packs at
	// NodeSep with everything; a node in several clusters shares NodeSep
	// with members of any of them. Empty means no clusters.
	Clusters [][]string
	// ClusterSep is the gap between different clusters within a layer
	// (px). Default 3× NodeSep: visibly grouped, still one diagram.
	ClusterSep int
	// Pinned names nodes that keep their caller-side positions and sit
	// out this Arrange: they are excluded from ranking, ordering, and
	// coordinate assignment, and neither they nor any edge touching
	// them appears in the returned Layout. The caller leaves pinned
	// nodes exactly where they are and arranges only the free nodes
	// around them. Unknown IDs are ignored. Empty means nothing pinned.
	Pinned map[string]bool
}

// NodePos is the computed top-left position for one node.
type NodePos struct {
	ID   string
	X, Y int
}

// EdgePath is the computed routing for one edge. Bends holds the intermediate
// control points (in world coordinates) for edges that span multiple layers;
// empty for direct adjacent-layer edges.
type EdgePath struct {
	From, To string
	Bends    []Point
}

// Layout is the result of Arrange.
type Layout struct {
	Nodes []NodePos
	Edges []EdgePath
}

// Crossing-reduction boosts multiply the edge's explicit weight. Spine
// outranks cluster (the main path holds its line even through a group),
// and both dwarf the default 1 so ordinary edges yield first.
const (
	spineBoost   = 4
	clusterBoost = 3
)

// shareCluster reports whether real nodes a and b belong to at least one
// common named cluster. Unclustered nodes share with nothing, so they pack
// at the ordinary gap with every neighbour.
func shareCluster(inCluster []map[int]bool, a, b int) bool {
	if a >= len(inCluster) || b >= len(inCluster) {
		return false
	}
	for ci := range inCluster[a] {
		if inCluster[b][ci] {
			return true
		}
	}
	return false
}

// clustered reports whether v belongs to any named cluster.
func clustered(inCluster []map[int]bool, v int) bool {
	return v < len(inCluster) && len(inCluster[v]) > 0
}

// Arrange computes a layered layout for nodes and edges. Unknown node IDs in
// edges and self-loops are silently skipped. Returns a Layout with one NodePos
// per unpinned input node and one EdgePath per input edge between unpinned
// nodes, in the same order as the input slices; pinned nodes (see
// Options.Pinned) and edges touching them are omitted.
func Arrange(nodes []Node, edges []Edge, opts Options) Layout {
	if opts.NodeSep <= 0 {
		opts.NodeSep = 50
	}
	if opts.LayerSep <= 0 {
		opts.LayerSep = 80
	}
	if opts.ComponentSep <= 0 {
		opts.ComponentSep = 120
	}
	// Pinned nodes keep their caller-side positions: drop them (into a
	// fresh slice — inputs are never mutated) before the pipeline runs.
	// Edges touching a pinned node reference an unknown ID below and are
	// skipped by the existing edge filter, so the output covers free
	// nodes only.
	if len(opts.Pinned) > 0 {
		free := make([]Node, 0, len(nodes))
		for _, n := range nodes {
			if !opts.Pinned[n.ID] {
				free = append(free, n)
			}
		}
		nodes = free
	}
	if len(nodes) == 0 {
		return Layout{}
	}

	// Map string IDs → integer indices for O(1) lookup.
	idx := make(map[string]int, len(nodes))
	for i, n := range nodes {
		idx[n.ID] = i
	}
	nReal := len(nodes)

	// Effective node sizes (floor at 80×40).
	nodeW := make([]int, nReal)
	nodeH := make([]int, nReal)
	for i, n := range nodes {
		w, h := n.W, n.H
		if w <= 0 {
			w = 80
		}
		if h <= 0 {
			h = 40
		}
		nodeW[i] = w
		nodeH[i] = h
	}

	// Filter and record edges. Apply ReverseEdges before any other processing.
	type rawEdge struct {
		from, to         int
		realFrom, realTo string
		reversed         bool
		weight           float64
	}
	rawEdges := make([]rawEdge, 0, len(edges))
	out0 := make([][]int, nReal)
	for _, e := range edges {
		from, to := e.From, e.To
		if opts.ReverseEdges {
			from, to = to, from
		}
		fi, ok1 := idx[from]
		ti, ok2 := idx[to]
		if !ok1 || !ok2 || fi == ti {
			continue
		}
		out0[fi] = append(out0[fi], ti)
		w := e.Weight
		if w <= 0 {
			w = 1
		}
		rawEdges = append(rawEdges, rawEdge{from: fi, to: ti, realFrom: e.From, realTo: e.To, weight: w})
	}

	// Spine pairs (unordered consecutive IDs) earn the spine boost; cluster
	// membership is consulted per endpoint pair. Both are index-space here.
	// spineFwd holds the same consecutive pairs in backbone order, used to
	// exempt the forward direction from cycle removal below.
	spinePair := map[[2]int]bool{}
	spineFwd := [][2]int{}
	spineSet := map[int]bool{}
	// spineRank records each known spine node's position along the backbone.
	spineRank := map[int]int{}
	for _, id := range opts.Spine {
		if v, ok := idx[id]; ok {
			if _, dup := spineRank[v]; !dup {
				spineRank[v] = len(spineRank)
			}
			spineSet[v] = true
		}
	}
	for i := 1; i < len(opts.Spine); i++ {
		a, ok1 := idx[opts.Spine[i-1]]
		b, ok2 := idx[opts.Spine[i]]
		if ok1 && ok2 && a != b {
			spinePair[[2]int{a, b}] = true
			spinePair[[2]int{b, a}] = true
			spineFwd = append(spineFwd, [2]int{a, b})
		}
	}
	inCluster := make([]map[int]bool, nReal)
	for ci, c := range opts.Clusters {
		for _, id := range c {
			if v, ok := idx[id]; ok {
				if inCluster[v] == nil {
					inCluster[v] = map[int]bool{}
				}
				inCluster[v][ci] = true
			}
		}
	}
	clusterSep := opts.ClusterSep
	if clusterSep <= 0 {
		clusterSep = 3 * opts.NodeSep
	}

	// Phase 1: cycle removal. Back-edges are reversed so the graph is a DAG.
	// Backbone guarantee: spine-forward edges are never reversed — a rework
	// loop breaks on its return arc instead of folding the backbone. The
	// spine is a simple path, so exempting its forward edges cannot leave a
	// spine-only cycle; every other cycle still breaks on a non-spine edge.
	revSet := removeBackEdges(nReal, out0)
	hasEdge := func(f, t int) bool {
		for _, w := range out0[f] {
			if w == t {
				return true
			}
		}
		return false
	}
	for _, p := range spineFwd {
		delete(revSet, p)
		// A backbone 2-cycle (approve ⇄ reject) must break on the return
		// arc: exempting the forward edge alone could leave both directions
		// live when DFS met the forward edge while its target was on the
		// stack. Pin the antiparallel return as reversed instead.
		if hasEdge(p[1], p[0]) {
			revSet[[2]int{p[1], p[0]}] = true
		}
	}

	// Build DAG adjacency (adj) and reverse adjacency (radj).
	adj := make([][]int, nReal)
	radj := make([][]int, nReal)
	for i := range rawEdges {
		re := &rawEdges[i]
		f, t := re.from, re.to
		if revSet[[2]int{f, t}] {
			re.reversed = true
			f, t = t, f
		}
		adj[f] = append(adj[f], t)
		radj[t] = append(radj[t], f)
	}

	// Phase 2: rank assignment (longest-path layering).
	rank := assignRanks(nReal, adj, radj)

	// Backbone layering: when Spine names a backbone, ranks become BFS
	// depths from the backbone start — every layer holds exactly the
	// states the current layer's states point to. A state reachable
	// directly and via a long chain sits with its shortest hop instead
	// of stretching deep, and rework returns can never drag a backbone
	// node off its row: the ranking no longer depends on which arc the
	// DFS cycle removal happened to reverse. Nodes unreachable from the
	// start keep their longest-path rank, so disconnected components and
	// sourceless appendages still land somewhere sane.
	if len(opts.Spine) > 0 {
		if s0, ok := idx[opts.Spine[0]]; ok {
			bfsRank(nReal, out0, s0, rank)
		}
	}

	// Backbone guarantee, continued: spine nodes take strictly increasing
	// ranks in backbone order — one row per step, top to bottom. BFS depths
	// already do this unless a shortcut folds the backbone (a spine node
	// reachable in fewer hops than its backbone position); the push-down
	// below is the backstop for that case, so the column can never fold.
	for i := 1; i < len(opts.Spine); i++ {
		a, ok1 := idx[opts.Spine[i-1]]
		b, ok2 := idx[opts.Spine[i]]
		if !ok1 || !ok2 || a == b {
			continue
		}
		if rank[b] <= rank[a] {
			rank[b] = rank[a] + 1
		}
	}

	// Identify weakly-connected components so they can be laid out
	// independently and stacked rather than overlapping.
	comps := components(nReal, adj, radj)

	// Phase 3–5 run per-component. We accumulate all entry positions here,
	// then extract output at the end.

	// Extended node table: real nodes [0..nReal) + dynamically-appended dummies.
	type entry struct {
		id   string // "" for dummy nodes
		rank int
		w, h int
	}
	entries := make([]entry, nReal)
	for i := range nodes {
		entries[i] = entry{id: nodes[i].ID, rank: rank[i], w: nodeW[i], h: nodeH[i]}
	}

	// Per-edge dummy chains: rawEdge index → ordered dummy entry indices.
	dummyChains := make([][]int, len(rawEdges))

	// fineW carries the crossing-reduction weight of every fine-grained
	// edge (real or dummy link), keyed both directions — the barycenter
	// averages symmetrically, so lookup never depends on sweep direction.
	fineW := map[[2]int]float64{}

	// cursor is the running Y offset used to stack components.
	yCursor := 0

	// xCoord / yCoord are set during position assignment.
	xCoord := make([]int, nReal) // grown as dummies are added
	yCoord := make([]int, nReal)

	for _, members := range comps {
		if len(members) == 0 {
			continue
		}

		// Collect edges whose both endpoints are in this component.
		memberSet := make(map[int]bool, len(members))
		for _, v := range members {
			memberSet[v] = true
		}

		// Rank range for this component.
		minRank, maxRank := rank[members[0]], rank[members[0]]
		for _, v := range members {
			if rank[v] < minRank {
				minRank = rank[v]
			}
			if rank[v] > maxRank {
				maxRank = rank[v]
			}
		}
		nLayers := maxRank - minRank + 1

		// --- Phase 3: dummy node insertion for multi-rank edges ---
		// Build a fine-grained adjacency covering dummies.
		type fineEdge struct{ u, v int } // entry indices (including dummies)
		fineEdges := []fineEdge{}

		for ei := range rawEdges {
			re := &rawEdges[ei]
			f, t := re.from, re.to
			if !memberSet[f] || !memberSet[t] {
				continue
			}
			if re.reversed {
				f, t = t, f
			}
			// The edge's pull in crossing reduction: its explicit weight
			// times the spine boost (main path holds its line) times the
			// cluster boost (group members stay adjacent). Dummy links
			// inherit the full weight so a long spine edge aligns every
			// rank it crosses.
			w := re.weight
			if spinePair[[2]int{f, t}] {
				w *= spineBoost
			}
			if shareCluster(inCluster, f, t) {
				w *= clusterBoost
			}
			stamp := func(u, v int) {
				fineEdges = append(fineEdges, fineEdge{u, v})
				fineW[[2]int{u, v}] = w
				fineW[[2]int{v, u}] = w
			}
			rf, rt := entries[f].rank, entries[t].rank
			if rf == rt {
				continue // degenerate same-rank edge; skip
			}
			if rt == rf+1 {
				stamp(f, t)
				continue
			}
			// Insert dummy nodes at intermediate ranks.
			prev := f
			for r := rf + 1; r < rt; r++ {
				di := len(entries)
				entries = append(entries, entry{rank: r})
				xCoord = append(xCoord, 0)
				yCoord = append(yCoord, 0)
				dummyChains[ei] = append(dummyChains[ei], di)
				stamp(prev, di)
				prev = di
			}
			stamp(prev, t)
		}

		// Build layers for this component (relative rank within component).
		layers := make([][]int, nLayers)
		// Real nodes first (sorted by index for determinism), then dummies.
		for _, v := range members {
			layers[rank[v]-minRank] = append(layers[rank[v]-minRank], v)
		}
		// Dummies appended after the last real-node pass.
		for i := nReal; i < len(entries); i++ {
			lr := entries[i].rank - minRank
			if lr >= 0 && lr < nLayers {
				// Only include dummies that belong to this component.
				// A dummy belongs to this component if its edge does.
				layers[lr] = append(layers[lr], i)
			}
		}
		for l := range layers {
			sort.SliceStable(layers[l], func(i, j int) bool {
				a, b := layers[l][i], layers[l][j]
				aReal := a < nReal
				bReal := b < nReal
				if aReal != bReal {
					return aReal // real nodes before dummies initially
				}
				return a < b
			})
		}

		// --- Phase 4: crossing reduction (barycenter heuristic) ---
		fineAdj := make([][]int, len(entries))
		fineRadj := make([][]int, len(entries))
		for _, fe := range fineEdges {
			fineAdj[fe.u] = append(fineAdj[fe.u], fe.v)
			fineRadj[fe.v] = append(fineRadj[fe.v], fe.u)
		}

		posInLayer := make([]int, len(entries))
		rebuildPos := func() {
			for _, lay := range layers {
				for p, v := range lay {
					posInLayer[v] = p
				}
			}
		}
		rebuildPos()

		// Two forward + two backward sweeps.
		for pass := 0; pass < 2; pass++ {
			for i := 1; i < nLayers; i++ {
				sortByBarycenter(layers[i], fineRadj, fineW, posInLayer)
				rebuildPos()
			}
			for i := nLayers - 2; i >= 0; i-- {
				sortByBarycenter(layers[i], fineAdj, fineW, posInLayer)
				rebuildPos()
			}
		}

		// Backbone guarantee, continued: each layer's spine node moves to
		// the layer median with appendages keeping their barycenter order
		// on both sides, so the rigid track shift below centers the spine
		// with flanks left and right instead of piling every appendage on
		// one side. Deterministic: relative order never changes, only the
		// spine node's slot. Dummy lanes are not spine nodes, so long-edge
		// channels are untouched.
		if len(spineSet) > 0 {
			for l := range layers {
				lay := layers[l]
				sp := -1
				for p, v := range lay {
					if spineSet[v] {
						sp = p
						break
					}
				}
				if sp < 0 {
					continue
				}
				sv := lay[sp]
				mid := len(lay) / 2
				lay = append(lay[:sp:sp], lay[sp+1:]...)
				if mid > len(lay) {
					mid = len(lay)
				}
				lay = append(lay, 0)
				copy(lay[mid+1:], lay[mid:])
				lay[mid] = sv
				layers[l] = lay
			}
			rebuildPos()
		}

		// Crossing repair: adjacent swaps to a local minimum. The barycenter
		// sweeps get close, but the median move above reorders without
		// looking at crossings and can reintroduce them — so finish with
		// the trivially terminating pass: every swap strictly decreases the
		// weighted crossing count, over a finite permutation space, with a
		// pass cap as backstop. Crossing cost is weight-product, so a swap
		// that would newly cross a spine (boosted) edge loses to one that
		// clears ordinary lanes: the backbone stays clean automatically.
		// Deterministic: layers scan top-down, pairs left-to-right, and
		// only strict improvements apply. Dummy lanes sort alongside real
		// nodes, which is what straightens long-edge channels.
		if len(fineEdges) > 0 {
			layerOf := make(map[int]int, len(entries))
			for l, lay := range layers {
				for _, v := range lay {
					layerOf[v] = l
				}
			}
			reduceCrossings(layers, fineAdj, fineW, posInLayer, layerOf)
			rebuildPos()
		}

		// --- Phase 5: coordinate assignment ---
		// Y: accumulate layer heights from yCursor.
		layerMaxH := make([]int, nLayers)
		for l, lay := range layers {
			for _, v := range lay {
				if entries[v].h > layerMaxH[l] {
					layerMaxH[l] = entries[v].h
				}
			}
		}
		layerY := make([]int, nLayers)
		y := yCursor
		for l := range layers {
			layerY[l] = y
			y += layerMaxH[l]
			if l < nLayers-1 {
				y += opts.LayerSep
			}
		}
		compBottom := y

		// X: accumulate node widths plus gaps per layer, then center.
		// Members of one cluster pack at NodeSep; the seam between two
		// different clusters breathes at ClusterSep, so groups read as
		// groups even when the edges between them run long. Unclustered
		// nodes (and dummy lanes, which belong to no cluster) always
		// pack at NodeSep.
		gap := func(a, b int) int {
			if shareCluster(inCluster, a, b) {
				return opts.NodeSep
			}
			if clustered(inCluster, a) && clustered(inCluster, b) {
				return clusterSep
			}
			return opts.NodeSep
		}
		layerTotalW := make([]int, nLayers)
		for l, lay := range layers {
			w := 0
			for j, v := range lay {
				if j > 0 {
					w += gap(lay[j-1], v)
				}
				w += entries[v].w
			}
			layerTotalW[l] = w
		}
		maxW := 0
		for _, w := range layerTotalW {
			if w > maxW {
				maxW = w
			}
		}

		for l, lay := range layers {
			xOff := (maxW - layerTotalW[l]) / 2
			x := xOff
			for j, v := range lay {
				if j > 0 {
					x += gap(lay[j-1], v)
				}
				xCoord[v] = x
				yCoord[v] = layerY[l]
				x += entries[v].w
			}
		}
		// Spine track: shift each layer rigidly so its first spine node's
		// center sits on the shared center axis. Rigid means intra-layer
		// gaps are untouched, so no new overlap can appear; a layer with
		// two spine nodes (a path doubling back through one rank, rare)
		// aligns the first and keeps the second's offset.
		if len(spineSet) > 0 {
			trackCX := maxW / 2
			for _, lay := range layers {
				for _, v := range lay {
					if !spineSet[v] {
						continue
					}
					shift := trackCX - (xCoord[v] + entries[v].w/2)
					if shift != 0 {
						for _, u := range lay {
							xCoord[u] += shift
						}
					}
					break
				}
			}
		}

		yCursor = compBottom + opts.ComponentSep
	}

	// Build output. Apply LeftRight rotation if needed.
	out := Layout{
		Nodes: make([]NodePos, nReal),
		Edges: make([]EdgePath, len(rawEdges)),
	}
	for i := 0; i < nReal; i++ {
		x, y := xCoord[i], yCoord[i]
		if opts.Direction == LeftRight {
			x, y = y, x
		}
		out.Nodes[i] = NodePos{ID: entries[i].id, X: x, Y: y}
	}
	for ei, re := range rawEdges {
		ep := EdgePath{From: re.realFrom, To: re.realTo}
		chain := dummyChains[ei]
		if re.reversed {
			for j := len(chain) - 1; j >= 0; j-- {
				di := chain[j]
				cx := xCoord[di] + entries[di].w/2
				cy := yCoord[di]
				if opts.Direction == LeftRight {
					cx, cy = cy, cx
				}
				ep.Bends = append(ep.Bends, Point{X: cx, Y: cy})
			}
		} else {
			for _, di := range chain {
				cx := xCoord[di] + entries[di].w/2
				cy := yCoord[di]
				if opts.Direction == LeftRight {
					cx, cy = cy, cx
				}
				ep.Bends = append(ep.Bends, Point{X: cx, Y: cy})
			}
		}
		out.Edges[ei] = ep
	}
	return out
}

// components groups node indices [0..n) into weakly-connected components
// (treating edges as undirected). Returns each component sorted by index.
func components(n int, adj, radj [][]int) [][]int {
	comp := make([]int, n)
	for i := range comp {
		comp[i] = -1
	}
	var groups [][]int
	for v := 0; v < n; v++ {
		if comp[v] != -1 {
			continue
		}
		id := len(groups)
		stack := []int{v}
		members := []int{}
		comp[v] = id
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			members = append(members, u)
			for _, w := range adj[u] {
				if comp[w] == -1 {
					comp[w] = id
					stack = append(stack, w)
				}
			}
			for _, w := range radj[u] {
				if comp[w] == -1 {
					comp[w] = id
					stack = append(stack, w)
				}
			}
		}
		sort.Ints(members)
		groups = append(groups, members)
	}
	return groups
}
