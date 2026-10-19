package layered

import "sort"

// assignRanks assigns a rank (layer index) to each node using the longest-path
// algorithm. Nodes with no predecessors get rank 0; every other node gets
// max(predecessor ranks) + 1, so the rank of each node is the length of the
// longest path from any source to that node. This ensures every edge points
// from a lower rank to a higher rank in the DAG.
func assignRanks(n int, adj, radj [][]int) []int {
	topo := topoSort(n, adj)
	rank := make([]int, n)
	for _, v := range topo {
		best := 0
		for _, u := range radj[v] {
			if rank[u]+1 > best {
				best = rank[u] + 1
			}
		}
		rank[v] = best
	}
	return rank
}

// bfsRank overwrites rank with shortest-path depths from start, following
// the original (pre-reversal) edge directions in out: the backbone start's
// row is 0 and every other reached node sits one row below the shallowest
// node pointing at it. Traversal order is input adjacency order, so the
// result is deterministic for a given input graph. Nodes unreachable from
// start keep whatever rank they had (longest-path), so disconnected
// components and sourceless appendages still land somewhere sane.
func bfsRank(n int, out [][]int, start int, rank []int) {
	const unvisited = -1
	depth := make([]int, n)
	for i := range depth {
		depth[i] = unvisited
	}
	depth[start] = 0
	queue := []int{start}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, w := range out[v] {
			if depth[w] == unvisited {
				depth[w] = depth[v] + 1
				queue = append(queue, w)
			}
		}
	}
	for v := 0; v < n; v++ {
		if depth[v] >= 0 {
			rank[v] = depth[v]
		}
	}
}

// topoSort returns a Kahn-style topological ordering of [0..n). When multiple
// nodes have the same in-degree at any step, they are emitted in ascending
// index order, making the result deterministic for a given input graph.
func topoSort(n int, adj [][]int) []int {
	indeg := make([]int, n)
	for _, succ := range adj {
		for _, w := range succ {
			indeg[w]++
		}
	}
	ready := make([]int, 0, n)
	for v := 0; v < n; v++ {
		if indeg[v] == 0 {
			ready = append(ready, v)
		}
	}
	sort.Ints(ready)
	out := make([]int, 0, n)
	for len(ready) > 0 {
		v := ready[0]
		ready = ready[1:]
		out = append(out, v)
		newReady := ready
		for _, w := range adj[v] {
			indeg[w]--
			if indeg[w] == 0 {
				newReady = append(newReady, w)
			}
		}
		if len(newReady) != len(ready) {
			sort.Ints(newReady)
		}
		ready = newReady
	}
	// Defensive: if cycles slipped through (shouldn't happen post acyclic pass),
	// append any unvisited nodes so rank assignment still runs to completion.
	if len(out) < n {
		seen := make(map[int]bool, len(out))
		for _, v := range out {
			seen[v] = true
		}
		for v := 0; v < n; v++ {
			if !seen[v] {
				out = append(out, v)
			}
		}
	}
	return out
}
