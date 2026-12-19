package scenescatter

import (
	"reflect"
	"testing"
)

func TestMeshCurveTJunctionSplitsIntoThreePaths(t *testing.T) {
	// 0-1-2 is the bar of the T and 1-3-4 its stem; vertex 1 is the junction.
	edges := [][2]int32{{0, 1}, {1, 2}, {1, 3}, {3, 4}}
	chains, junctions := ChainMeshEdges(5, edges)
	if junctions != 1 {
		t.Fatalf("junctions = %d, want 1", junctions)
	}
	var got [][]int32
	for _, c := range chains {
		if c.Closed {
			t.Fatalf("T-junction chain %v closed", c.Verts)
		}
		got = append(got, c.Verts)
	}
	want := [][]int32{{0, 1}, {1, 2}, {1, 3, 4}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chains = %v, want %v", got, want)
	}
}
