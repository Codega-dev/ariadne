package hola

import (
	"math"
	"sort"
)

// layoutStress positions the core nodes via stress majorization
// (Brandes & Pich 2009; the same family Gansner's "Graph Drawing
// by Stress Majorization" describes). Unlike layoutCore's
// Sugiyama-style layered algorithm, stress lets every node settle
// where the graph metric pulls it: a node's target distance to
// every other node is its graph-theoretic distance times a scale
// factor, and the layout iteratively minimises the weighted
// squared error.
//
// Why this matters for dense / cyclic graphs (ER schemas in
// particular): Sugiyama assigns each node a single rank Y based on
// the longest path, then can only optimise X within the rank. If
// a node's strongest connection sits 4 rows away, Sugiyama leaves
// it stranded with a long edge; stress allows it to migrate
// VERTICALLY toward its neighbours, which is the only way to
// shorten cross-rank edges that span the whole canvas.
//
// Algorithm:
//
//  1. APSP via BFS from each core node — d_ij = unweighted graph
//     distance (number of edges along the shortest path).
//  2. Target pairwise distance is d_ij × scale, where scale is
//     derived from average node diagonal + NodeSep so the layout
//     comes out at a sensible size in the caller's units.
//  3. Weights are 1/d_ij² (Kamada-Kawai), so close neighbours pull
//     hard and distant pairs only pull weakly.
//  4. Disconnected components get a small repulsion that pushes
//     them apart at a distance proportional to component count;
//     keeps the layout from collapsing components on top of each
//     other while not coupling them artificially.
//  5. Initial positions: deterministic circular layout sized to
//     match the average pair target — fast symmetry-break.
//  6. Iterate the Brandes-Pich majoriser until movement falls
//     below epsilon or maxIter.
//  7. Snap to a coarse grid so the orthogonal router gets clean
//     integer coordinates.
//
// After this, placeTrees/placeIsolated and the resolveOverlaps
// safety net run unchanged.
func layoutStress(coreIDs []string, allEdges []Edge, sizes map[string][2]int, opts Options) []NodePos {
	if len(coreIDs) == 0 {
		return nil
	}
	if len(coreIDs) == 1 {
		w, h := dim(sizes, coreIDs[0])
		return []NodePos{{ID: coreIDs[0], X: 0, Y: 0, W: w, H: h}}
	}

	n := len(coreIDs)
	idx := make(map[string]int, n)
	for i, id := range coreIDs {
		idx[id] = i
	}

	adj := make([][]int, n)
	for _, e := range allEdges {
		i, ok1 := idx[e.From]
		j, ok2 := idx[e.To]
		if !ok1 || !ok2 || i == j {
			continue
		}
		adj[i] = append(adj[i], j)
		adj[j] = append(adj[j], i)
	}

	const unreachable = 1 << 20
	dist := make([][]int, n)
	for i := range dist {
		dist[i] = bfsDistances(i, adj, n, unreachable)
	}

	avgDiag := 0.0
	for _, id := range coreIDs {
		w, h := dim(sizes, id)
		avgDiag += math.Sqrt(float64(w*w + h*h))
	}
	avgDiag /= float64(n)
	// Scale = target Euclidean distance between graph-adjacent
	// nodes (d_ij = 1). With the old `avgDiag + NodeSep` formula,
	// large ER cards (diag ≈ 500–700 px) drowned out the caller's
	// requested spacing — bumping NodeSep from 80 to 160 only
	// nudged scale by ~12% and made no visible difference. Weight
	// NodeSep more aggressively (×3) so a caller asking for "more
	// room" actually gets it. The avgDiag component still anchors
	// the scale to the cards' size so tiny graphs don't lay out
	// at absurd distances.
	scale := avgDiag + float64(opts.NodeSep)*3

	d := make([][]float64, n)
	w := make([][]float64, n)
	for i := 0; i < n; i++ {
		d[i] = make([]float64, n)
		w[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			dij := dist[i][j]
			if dij >= unreachable {
				// Disconnected pair: weak target at large distance
				// so components spread without artificial coupling.
				d[i][j] = scale * float64(n)
				w[i][j] = 1.0 / float64(n*n)
			} else {
				d[i][j] = scale * float64(dij)
				w[i][j] = 1.0 / float64(dij*dij)
			}
		}
	}

	pos := initialCirclePositions(n, scale)

	const maxIter = 300
	const epsilon = 0.5
	for iter := 0; iter < maxIter; iter++ {
		maxMove := stressMajorIter(pos, d, w, n)
		if maxMove < epsilon {
			break
		}
	}

	return finalizePositions(coreIDs, pos, sizes, opts)
}

func bfsDistances(start int, adj [][]int, n, unreachable int) []int {
	dist := make([]int, n)
	for i := range dist {
		dist[i] = unreachable
	}
	dist[start] = 0
	queue := []int{start}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range adj[u] {
			if dist[v] > dist[u]+1 {
				dist[v] = dist[u] + 1
				queue = append(queue, v)
			}
		}
	}
	return dist
}

func initialCirclePositions(n int, scale float64) [][2]float64 {
	pos := make([][2]float64, n)
	r := scale * float64(n) / (2 * math.Pi)
	if r < scale {
		r = scale
	}
	for i := 0; i < n; i++ {
		theta := 2 * math.Pi * float64(i) / float64(n)
		pos[i] = [2]float64{r * math.Cos(theta), r * math.Sin(theta)}
	}
	return pos
}

// stressMajorIter runs one sweep of the Brandes-Pich majoriser.
// For each node i it solves the local quadratic for the position
// that minimises the stress contribution from i with all other
// positions held fixed (Gauss-Seidel ordering). Returns the
// maximum single-node movement of the sweep so the caller can
// detect convergence.
func stressMajorIter(pos [][2]float64, d, w [][]float64, n int) float64 {
	maxMove := 0.0
	for i := 0; i < n; i++ {
		var numX, numY, den float64
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			dx := pos[i][0] - pos[j][0]
			dy := pos[i][1] - pos[j][1]
			euc := math.Sqrt(dx*dx + dy*dy)
			if euc < 1e-9 {
				euc = 1e-9
			}
			k := d[i][j] / euc
			numX += w[i][j] * (pos[j][0] + k*dx)
			numY += w[i][j] * (pos[j][1] + k*dy)
			den += w[i][j]
		}
		if den == 0 {
			continue
		}
		newX := numX / den
		newY := numY / den
		dx := newX - pos[i][0]
		dy := newY - pos[i][1]
		if mv := math.Sqrt(dx*dx + dy*dy); mv > maxMove {
			maxMove = mv
		}
		pos[i][0] = newX
		pos[i][1] = newY
	}
	return maxMove
}

// finalizePositions translates the floating-point stress output
// into NodePos values. It shifts the whole layout into the
// positive quadrant, snaps to a coarse grid so the orthogonal
// router gets clean integer coordinates, then returns the slice
// in input ID order. The resolveOverlaps pass in Layout() handles
// any residual overlap from snapping or from initial-condition
// pile-up.
func finalizePositions(coreIDs []string, pos [][2]float64, sizes map[string][2]int, opts Options) []NodePos {
	n := len(coreIDs)
	minX, minY := pos[0][0], pos[0][1]
	for _, p := range pos {
		if p[0] < minX {
			minX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
	}
	grid := opts.NodeSep / 4
	if grid < 8 {
		grid = 8
	}

	out := make([]NodePos, n)
	for i, id := range coreIDs {
		w, h := dim(sizes, id)
		xf := pos[i][0] - minX
		yf := pos[i][1] - minY
		x := int(math.Round(xf/float64(grid))) * grid
		y := int(math.Round(yf/float64(grid))) * grid
		out[i] = NodePos{ID: id, X: x, Y: y, W: w, H: h}
	}

	// Sort by Y then X for stable downstream iteration. Position
	// content is unchanged.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Y != out[j].Y {
			return out[i].Y < out[j].Y
		}
		return out[i].X < out[j].X
	})
	return out
}
