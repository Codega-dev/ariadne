package layered

// removeBackEdges identifies back-edges in the directed graph via DFS and
// returns them as a set. A back-edge is an edge (u, v) where v is still on
// the current DFS stack (i.e. u is a descendant of v in the DFS tree).
// Reversing these edges makes the graph acyclic, enabling correct rank
// assignment downstream.
func removeBackEdges(n int, out [][]int) map[[2]int]bool {
	reversed := map[[2]int]bool{}
	// 0 = unvisited, 1 = on stack, 2 = finished.
	state := make([]int, n)
	var dfs func(v int)
	dfs = func(v int) {
		state[v] = 1
		for _, w := range out[v] {
			switch state[w] {
			case 1:
				// w is already on the stack — this is a back-edge.
				reversed[[2]int{v, w}] = true
			case 0:
				dfs(w)
			}
		}
		state[v] = 2
	}
	for v := 0; v < n; v++ {
		if state[v] == 0 {
			dfs(v)
		}
	}
	return reversed
}
