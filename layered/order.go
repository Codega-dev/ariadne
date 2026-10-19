package layered

import "sort"

// sortByBarycenter reorders layer in-place using the barycenter heuristic.
// Each node's barycenter is its weight-averaged position among its
// neighbours in the reference adjacency (ref), with weights from wgt (a
// missing entry means 1, so unweighted graphs behave exactly as before).
// Nodes with no neighbours retain their current position so they don't all
// collapse to the same slot. The sort is stable so equal barycenters
// preserve the current relative order.
func sortByBarycenter(layer []int, ref [][]int, wgt map[[2]int]float64, posInLayer []int) {
	if len(layer) <= 1 {
		return
	}
	type pair struct {
		v    int
		bary float64
	}
	pairs := make([]pair, len(layer))
	for i, v := range layer {
		neigh := ref[v]
		if len(neigh) == 0 {
			pairs[i] = pair{v: v, bary: float64(posInLayer[v])}
			continue
		}
		sum, total := 0.0, 0.0
		for _, u := range neigh {
			w := wgt[[2]int{v, u}]
			if w <= 0 {
				w = 1
			}
			sum += w * float64(posInLayer[u])
			total += w
		}
		pairs[i] = pair{v: v, bary: sum / total}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].bary < pairs[j].bary })
	for i, p := range pairs {
		layer[i] = p.v
	}
}

// reduceCrossings reorders each layer by adjacent swaps until no swap
// strictly decreases the weighted crossing count over the fine-grained
// edges (real links plus dummy-lane segments, so long-edge channels
// straighten alongside real nodes). Crossing cost is weight-product, so
// swaps that would newly cross a boosted (spine/cluster) edge lose to
// ones that clear ordinary lanes. Terminates: every applied swap strictly
// decreases cost over a finite permutation space (maxPasses is a backstop),
// and only strict improvements apply, so the result is deterministic for a
// given input. layerOf maps every entry present in layers to its layer
// index; posInLayer is kept in sync on every applied swap.
func reduceCrossings(layers [][]int, fineAdj [][]int, fineW map[[2]int]float64, posInLayer []int, layerOf map[int]int) {
	weight := func(u, v int) float64 {
		if w := fineW[[2]int{u, v}]; w > 0 {
			return w
		}
		return 1
	}
	// crossingsBetween counts weighted crossings on fine edges running
	// from layer a down to layer b. Every fine edge spans exactly one
	// rank step, so only adjacent layers share edges.
	crossingsBetween := func(a, b int) float64 {
		type leg struct {
			u, v   int
			pu, pv int
			w      float64
		}
		var legs []leg
		for _, u := range layers[a] {
			for _, v := range fineAdj[u] {
				if layerOf[v] == b {
					legs = append(legs, leg{u, v, posInLayer[u], posInLayer[v], weight(u, v)})
				}
			}
		}
		var cost float64
		for i := 0; i < len(legs); i++ {
			for j := i + 1; j < len(legs); j++ {
				// Legs sharing an endpoint meet at their node — they
				// cannot cross no matter the neighbor order (this
				// spares fan-ins, fan-outs, and backbone chains).
				if legs[i].u == legs[j].u || legs[i].v == legs[j].v {
					continue
				}
				du := legs[i].pu - legs[j].pu
				dv := legs[i].pv - legs[j].pv
				if (du < 0 && dv > 0) || (du > 0 && dv < 0) {
					cost += legs[i].w * legs[j].w
				}
			}
		}
		return cost
	}
	layerCost := func(i int) float64 {
		c := 0.0
		if i > 0 {
			c += crossingsBetween(i-1, i)
		}
		if i+1 < len(layers) {
			c += crossingsBetween(i, i+1)
		}
		return c
	}
	const maxPasses = 24
	for pass := 0; pass < maxPasses; pass++ {
		improved := false
		for i := range layers {
			for j := 0; j+1 < len(layers[i]); j++ {
				x, y := layers[i][j], layers[i][j+1]
				before := layerCost(i)
				layers[i][j], layers[i][j+1] = y, x
				posInLayer[x], posInLayer[y] = j+1, j
				if after := layerCost(i); after < before {
					improved = true
				} else {
					layers[i][j], layers[i][j+1] = x, y
					posInLayer[x], posInLayer[y] = j, j+1
				}
			}
		}
		if !improved {
			break
		}
	}
}
