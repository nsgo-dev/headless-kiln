package scenemesh

import (
	"slices"
	"testing"
)

// TestOptimizeVertexCacheTuned checks that the tuned order is deterministic, keeps every triangle and its winding, and cuts the misses of each cache size it is tuned for.
func TestOptimizeVertexCacheTuned(t *testing.T) {
	m := makeGridMesh(32, 32, true)
	for _, size := range []int{MinTunedCacheSize, 16, 32, MaxTunedCacheSize} {
		before := MeasureVertexCache(m, size)
		opt := OptimizeVertexCacheTuned(m.Indices, len(m.Positions), size)
		if !slices.Equal(opt, OptimizeVertexCacheTuned(m.Indices, len(m.Positions), size)) {
			t.Fatalf("cache %d: OptimizeVertexCacheTuned is not deterministic", size)
		}
		tris := map[[3]uint32]int{}
		for i := 0; i < len(m.Indices); i += 3 {
			tris[[3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}]++
		}
		for i := 0; i < len(opt); i += 3 {
			k := [3]uint32{opt[i], opt[i+1], opt[i+2]}
			if tris[k]--; tris[k] < 0 {
				t.Fatalf("cache %d: unexpected triangle %v", size, k)
			}
		}
		if len(opt) != len(m.Indices) {
			t.Fatalf("cache %d: %d indices, want %d", size, len(opt), len(m.Indices))
		}
		after := m
		after.Indices = opt
		if got := MeasureVertexCache(after, size); got.ACMR >= before.ACMR*0.5 {
			t.Fatalf("cache %d: acmr %.4f -> %.4f, want at least halved", size, before.ACMR, got.ACMR)
		}
	}
}

// TestOptimizeMeshSkipOrders checks that SkipCacheOrder and SkipFetchOrder leave the triangle and vertex orders as they were.
func TestOptimizeMeshSkipOrders(t *testing.T) {
	src := makeGridMesh(8, 8, true)
	m := src
	m.Indices = slices.Clone(src.Indices)
	m.Positions = slices.Clone(src.Positions)
	OptimizeMesh(&m, &VertexFetchAttachments{}, OptimizeOptions{SkipCacheOrder: true, SkipFetchOrder: true})
	if !slices.Equal(m.Indices, src.Indices) || !slices.Equal(m.Positions, src.Positions) {
		t.Fatal("SkipCacheOrder and SkipFetchOrder changed the mesh")
	}
	m = src
	m.Indices = slices.Clone(src.Indices)
	m.Positions = slices.Clone(src.Positions)
	OptimizeMesh(&m, &VertexFetchAttachments{}, OptimizeOptions{SkipFetchOrder: true})
	if slices.Equal(m.Indices, src.Indices) || !slices.Equal(m.Positions, src.Positions) {
		t.Fatal("SkipFetchOrder alone should reorder triangles and keep the vertices")
	}
}
