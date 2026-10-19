package layered

import (
	"reflect"
	"testing"
)

// TestReduceCrossings_RemovesCrossing pins the repair on a single
// crossing: a→y and b→x across [[a b] [x y]] must uncross, and the fix
// lands in layer 0 (scan order is top-down, pairs left-to-right, so the
// outcome is deterministic, not first-fit luck).
func TestReduceCrossings_RemovesCrossing(t *testing.T) {
	layers := [][]int{{0, 1}, {2, 3}}
	fineAdj := [][]int{{3}, {2}, {}, {}}
	fineW := map[[2]int]float64{}
	pos := []int{0, 1, 0, 1}
	layerOf := map[int]int{0: 0, 1: 0, 2: 1, 3: 1}
	reduceCrossings(layers, fineAdj, fineW, pos, layerOf)
	if !reflect.DeepEqual(layers, [][]int{{1, 0}, {2, 3}}) {
		t.Errorf("layers = %v, want [[1 0] [2 3]]", layers)
	}
	if !reflect.DeepEqual(pos, []int{1, 0, 0, 1}) {
		t.Errorf("posInLayer = %v, want [1 0 0 1]", pos)
	}
}

// TestReduceCrossings_CleanStaysPut pins the strict-improvement rule: an
// already-clean order (including a heavy straight edge and a shared-
// endpoint fan, which must never count as crossings) comes back
// byte-identical.
func TestReduceCrossings_CleanStaysPut(t *testing.T) {
	layers := [][]int{{0, 1}, {2, 3}}
	fineAdj := [][]int{{2, 3}, {3}, {}, {}}
	fineW := map[[2]int]float64{{0, 2}: 16}
	pos := []int{0, 1, 0, 1}
	layerOf := map[int]int{0: 0, 1: 0, 2: 1, 3: 1}
	reduceCrossings(layers, fineAdj, fineW, pos, layerOf)
	if !reflect.DeepEqual(layers, [][]int{{0, 1}, {2, 3}}) {
		t.Errorf("layers = %v, want unchanged [[0 1] [2 3]]", layers)
	}
	if !reflect.DeepEqual(pos, []int{0, 1, 0, 1}) {
		t.Errorf("posInLayer = %v, want unchanged [0 1 0 1]", pos)
	}
}
