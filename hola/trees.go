package hola

// treeDecomposition splits the input graph into a "core" subgraph
// and a set of tree subgraphs hanging off it. The decomposition is
// the foundation for HOLA's layout strategy: each piece is laid
// out separately (the core with a graph-aware algorithm, the trees
// with a recursive packer) and tree pieces are re-attached to the
// core in the placement phase.
//
// The classical definition: repeatedly peel every degree-1 node
// off the working graph until no degree-1 nodes remain. The
// peeled nodes form the trees; the remaining subgraph is the
// core (every node in the core has degree ≥ 2 in the original
// graph after self-loops and parallels are removed).
//
// Edge cases:
//   - A graph with NO cycles is entirely tree → core is empty, the
//     whole graph is one big tree. The layout algorithm degrades to
//     just the tree placement, which is fine for hierarchical
//     diagrams.
//   - A graph with one disconnected leaf (degree-1 node touching
//     a single other node) — the leaf is peeled. The neighbour
//     stays in the core unless peeling it eventually leaves nothing
//     but trees.
//   - Isolated nodes (degree 0) — peeled into a single-node "tree"
//     attached to nothing; the placement phase handles them by
//     parking them in a free corner.
type treeDecomposition struct {
	// coreIDs lists every node ID that survived the peeling — the
	// graph's 2-edge-connected core (plus single-node components
	// when the whole component is core-shaped).
	coreIDs []string
	// trees is the list of tree subgraphs. Each tree records the
	// node IDs it contains, the ID of the core node it attaches
	// to (anchor), and the ID of its own root (the tree node that
	// touches the anchor).
	trees []treePiece
	// isolated lists the IDs of degree-0 nodes that have no
	// connections at all.
	isolated []string
}

// treePiece describes one tree subgraph peeled off the core.
type treePiece struct {
	// IDs are the nodes that belong to this tree. RootID is the
	// first entry by convention.
	IDs []string
	// AnchorID is the core node the tree's root connects to.
	// Empty when the entire graph is one big tree (no core).
	AnchorID string
	// Edges within the tree, in (parent → child) order from the
	// root outward.
	Edges []Edge
}

// decompose peels the graph into core + trees. The peel order is
// deterministic — repeatedly find every node with current degree
// 1 (sorted by ID for tiebreak), remove them, repeat.
func decompose(nodes []Node, edges []Edge) treeDecomposition {
	// adjacency by ID.
	adj := map[string]map[string]bool{}
	for _, n := range nodes {
		adj[n.ID] = map[string]bool{}
	}
	for _, e := range edges {
		if e.From == e.To {
			continue // ignore self-loops
		}
		if _, ok := adj[e.From]; !ok {
			continue
		}
		if _, ok := adj[e.To]; !ok {
			continue
		}
		adj[e.From][e.To] = true
		adj[e.To][e.From] = true
	}
	degree := func(id string) int { return len(adj[id]) }

	// parent[child] = the node child was attached to when peeled.
	parent := map[string]string{}
	peeled := map[string]bool{}

	// Iteratively peel until no degree-1 nodes remain.
	//
	// Within a round we re-verify each leaf's degree at peel-time
	// because an earlier peel in the same round can drop a later
	// leaf's degree to zero. Without this check, a 2-node component
	// (A-B, both degree 1) would peel BOTH nodes — leaving the
	// component with no anchor and the tree pieces orphaned.
	// Skipping leaves whose degree fell to zero mid-round leaves
	// one node from each pair behind as the component's centroid;
	// the hasPeeledChildren rule below then promotes it to core.
	for {
		var leaves []string
		for id := range adj {
			if peeled[id] {
				continue
			}
			if degree(id) == 1 {
				leaves = append(leaves, id)
			}
		}
		if len(leaves) == 0 {
			break
		}
		sortStrings(leaves)
		peeledThisRound := false
		for _, leaf := range leaves {
			if peeled[leaf] || degree(leaf) != 1 {
				continue
			}
			var nbr string
			for n := range adj[leaf] {
				nbr = n
				break
			}
			parent[leaf] = nbr
			delete(adj[leaf], nbr)
			delete(adj[nbr], leaf)
			peeled[leaf] = true
			peeledThisRound = true
		}
		if !peeledThisRound {
			break
		}
	}

	// Anything not peeled is either core (still has edges in the
	// working graph, OR has at least one peeled node pointing at it
	// as its parent — that makes it the anchor for a tree, which is
	// a "tree-root" core node) or genuinely isolated (degree 0 AND
	// no peeled descendants — never had any connections at all).
	//
	// The "has peeled descendants" rule is what salvages
	// fully-tree-shaped graphs: peeling eats every leaf and every
	// interior node, leaving the tree's centre with degree 0. That
	// centre is conceptually the tree's root, not an isolated
	// vertex — its descendants need an anchor to attach to, and it
	// IS the anchor.
	hasPeeledChildren := map[string]bool{}
	for _, p := range parent {
		if p != "" {
			hasPeeledChildren[p] = true
		}
	}

	var coreIDs, isolated []string
	for _, n := range nodes {
		if peeled[n.ID] {
			continue
		}
		switch {
		case degree(n.ID) > 0:
			coreIDs = append(coreIDs, n.ID)
		case hasPeeledChildren[n.ID]:
			// Tree-root case: this node anchors at least one peeled
			// subtree. Promote to core so placement uses the
			// anchored-side logic instead of "isolated park."
			coreIDs = append(coreIDs, n.ID)
		default:
			isolated = append(isolated, n.ID)
		}
	}
	sortStrings(coreIDs)
	sortStrings(isolated)

	// Group peeled nodes by their TREE ROOT — the last peeled node
	// along the parent chain before hitting an unpeeled anchor.
	// Each tree root gets its own treePiece so a single anchor with
	// multiple sibling subtrees produces multiple pieces (e.g., the
	// binary-tree fixture has L and R as two separate tree roots
	// both anchored to the same core node).
	treeRootOf := func(id string) string {
		cur := id
		for {
			p, ok := parent[cur]
			if !ok {
				return cur // shouldn't happen for peeled nodes
			}
			if !peeled[p] {
				// p is the anchor (a core node); cur is the tree root.
				return cur
			}
			cur = p
		}
	}
	treesByRoot := map[string][]string{}
	var treeRoots []string
	for _, n := range nodes {
		if !peeled[n.ID] {
			continue
		}
		root := treeRootOf(n.ID)
		if _, ok := treesByRoot[root]; !ok {
			treeRoots = append(treeRoots, root)
		}
		treesByRoot[root] = append(treesByRoot[root], n.ID)
	}
	sortStrings(treeRoots)

	var trees []treePiece
	for _, root := range treeRoots {
		ids := treesByRoot[root]
		sortStrings(ids)
		// Root first, then the rest in sorted order.
		sorted := []string{root}
		for _, id := range ids {
			if id != root {
				sorted = append(sorted, id)
			}
		}
		anchorID := parent[root] // root's parent in the peeling map is the anchor
		// Edges: every peeled node has parent[id] inside the same
		// tree (except the root itself, whose parent is the anchor).
		var treeEdges []Edge
		for _, id := range ids {
			if id == root {
				continue
			}
			treeEdges = append(treeEdges, Edge{From: parent[id], To: id})
		}
		trees = append(trees, treePiece{IDs: sorted, AnchorID: anchorID, Edges: treeEdges})
	}

	return treeDecomposition{coreIDs: coreIDs, trees: trees, isolated: isolated}
}
