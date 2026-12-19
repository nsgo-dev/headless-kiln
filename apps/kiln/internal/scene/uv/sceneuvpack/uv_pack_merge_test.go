package sceneuvpack

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// uvMergeQuad appends a unit quad at world x offset ox whose UVs span [u0,u0+s]x[v0,v0+s] to m and returns the world positions of its vertices.
func uvMergeQuad(m *render3d.Mesh, ox float32, u0, v0, s float32) [][3]float64 {
	base := uint32(len(m.Positions))
	ps := []math3d.Vec3{{X: ox}, {X: ox + 1}, {X: ox + 1, Y: 1}, {X: ox, Y: 1}}
	uvs := []math3d.Vec2{{X: u0, Y: v0}, {X: u0 + s, Y: v0}, {X: u0 + s, Y: v0 + s}, {X: u0, Y: v0 + s}}
	m.Positions = append(m.Positions, ps...)
	m.UVs = append(m.UVs, uvs...)
	m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	out := make([][3]float64, len(ps))
	for i, p := range ps {
		out[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	return out
}

// uvMergeFixture is two parts: part 0 holds an island and a second one stacked on it slightly offset (no UV shared exactly), plus a lone island; part 1 holds one island stacked exactly on part 0's first island, as a repeated prop sharing texels.
func uvMergeFixture() ([]*render3d.Mesh, [][][3]float64) {
	a, b := &render3d.Mesh{}, &render3d.Mesh{}
	var pa, pb [][3]float64
	pa = append(pa, uvMergeQuad(a, 0, 0.1, 0.1, 0.3)...)
	pa = append(pa, uvMergeQuad(a, 2, 0.12, 0.11, 0.3)...)
	pa = append(pa, uvMergeQuad(a, 4, 0.6, 0.6, 0.3)...)
	pb = append(pb, uvMergeQuad(b, 6, 0.1, 0.1, 0.3)...)
	return []*render3d.Mesh{a, b}, [][][3]float64{pa, pb}
}

func cloneUVMeshes(ms []*render3d.Mesh) []*render3d.Mesh {
	out := make([]*render3d.Mesh, len(ms))
	for i, m := range ms {
		c := *m
		c.UVs = slices.Clone(m.UVs)
		out[i] = &c
	}
	return out
}

func TestPackUVChartsMergeOverlapping(t *testing.T) {
	meshes, pos := uvMergeFixture()

	plain := cloneUVMeshes(meshes)
	rep, err := PackUVCharts(plain, pos, UVPackOptions{Size: 256, Margin: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Charts != 4 || rep.MergedIslands != 0 {
		t.Fatalf("plain pack: want 4 charts and no merges, got %+v", rep)
	}
	if plain[0].UVs[0] == plain[1].UVs[0] {
		t.Fatalf("plain pack should separate the stacked parts, both at %v", plain[0].UVs[0])
	}

	merged := cloneUVMeshes(meshes)
	rep, err = PackUVCharts(merged, pos, UVPackOptions{Size: 256, Margin: 2, MergeOverlapping: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Charts != 2 || rep.MergedIslands != 2 {
		t.Fatalf("merged pack: want 2 charts with 2 merged islands, got %+v", rep)
	}
	// The exactly stacked island of part 1 stays on part 0's first island.
	for k := range 4 {
		if d := merged[0].UVs[k].Sub(merged[1].UVs[k]); d.Len() > 1e-6 {
			t.Errorf("vertex %d: part 0 UV %v and part 1 UV %v should stay stacked", k, merged[0].UVs[k], merged[1].UVs[k])
		}
	}
	// The offset island keeps its offset relative to the first, scaled uniformly.
	d0 := merged[0].UVs[4].Sub(merged[0].UVs[0]).Len()
	side := merged[0].UVs[1].Sub(merged[0].UVs[0]).Len()
	if side <= 0 || d0 <= 0 || d0 > side {
		t.Errorf("offset island moved apart: offset %v, side %v", d0, side)
	}
	for _, m := range merged {
		for _, uv := range m.UVs {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Fatalf("UV %v outside [0,1]^2", uv)
			}
		}
	}

	again := cloneUVMeshes(meshes)
	if _, err := PackUVCharts(again, pos, UVPackOptions{Size: 256, Margin: 2, MergeOverlapping: true}); err != nil {
		t.Fatal(err)
	}
	for i := range merged {
		if !slices.Equal(merged[i].UVs, again[i].UVs) {
			t.Fatalf("part %d: merged pack is not deterministic", i)
		}
	}
}

func TestPackUVChartsMergeOverlappingTouchingIslandsStayApart(t *testing.T) {
	m := &render3d.Mesh{}
	var p [][3]float64
	p = append(p, uvMergeQuad(m, 0, 0.1, 0.1, 0.3)...)
	p = append(p, uvMergeQuad(m, 2, 0.4, 0.1000001, 0.3)...)
	rep, err := PackUVCharts([]*render3d.Mesh{m}, [][][3]float64{p}, UVPackOptions{Size: 256, Margin: 2, MergeOverlapping: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Charts != 2 || rep.MergedIslands != 0 {
		t.Fatalf("islands touching along an edge should not merge, got %+v", rep)
	}
}
