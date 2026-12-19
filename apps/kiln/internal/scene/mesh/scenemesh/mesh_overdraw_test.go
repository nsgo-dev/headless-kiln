package scenemesh

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// overdrawQuads returns two unit quads facing +z at z=0 (back) and z=1 (front), drawn back first.
func overdrawQuads() render3d.Mesh {
	var m render3d.Mesh
	for _, z := range []float32{0, 1} {
		base := uint32(len(m.Positions))
		m.Positions = append(m.Positions, math3d.Vec3{Z: z}, math3d.Vec3{X: 1, Z: z}, math3d.Vec3{X: 1, Y: 1, Z: z}, math3d.Vec3{Y: 1, Z: z})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// overdrawSpheres returns a row of UV spheres along x, a mesh whose parts occlude each other from the x views.
func overdrawSpheres(count, segs, rings int) render3d.Mesh {
	var m render3d.Mesh
	for s := range count {
		base := uint32(len(m.Positions))
		for r := 0; r <= rings; r++ {
			phi := math.Pi * float64(r) / float64(rings)
			for g := 0; g <= segs; g++ {
				theta := 2 * math.Pi * float64(g) / float64(segs)
				m.Positions = append(m.Positions, math3d.Vec3{
					X: float32(float64(s)*1.5 + math.Sin(phi)*math.Cos(theta)),
					Y: float32(math.Cos(phi)),
					Z: float32(math.Sin(phi) * math.Sin(theta)),
				})
			}
		}
		row := uint32(segs + 1)
		for r := range uint32(rings) {
			for g := range uint32(segs) {
				a, b := base+r*row+g, base+r*row+g+1
				c, d := a+row, b+row
				m.Indices = append(m.Indices, a, b, d, a, d, c)
			}
		}
	}
	return m
}

func TestMeasureOverdrawCountsDepthOrder(t *testing.T) {
	back := overdrawQuads()
	got := MeasureOverdraw(back)
	if got.Covered == 0 || got.Overdraw != 2 {
		t.Fatalf("back-to-front overdraw = %+v, want 2 over a covered view", got)
	}
	front := back
	front.Indices = append(slices.Clone(back.Indices[6:]), back.Indices[:6]...)
	if got := MeasureOverdraw(front); got.Overdraw != 1 {
		t.Fatalf("front-to-back overdraw = %+v, want 1", got)
	}
}

func TestOptimizeOverdrawDrawsOuterClustersFirst(t *testing.T) {
	m := overdrawQuads()
	got := OptimizeOverdraw(m.Indices, m.Positions, 16, DefaultOverdrawThreshold)
	want := append(slices.Clone(m.Indices[6:]), m.Indices[:6]...)
	if !slices.Equal(got, want) {
		t.Fatalf("OptimizeOverdraw = %v, want the front quad first %v", got, want)
	}
}

func TestOptimizeOverdrawReducesOverdraw(t *testing.T) {
	m := overdrawSpheres(4, 24, 12)
	cacheOrder := OptimizeVertexCache(m.Indices, len(m.Positions))
	cached := m
	cached.Indices = cacheOrder
	before := MeasureOverdraw(cached)
	cacheACMR := MeasureVertexCache(cached, 16).ACMR

	got := OptimizeOverdraw(cacheOrder, m.Positions, 16, DefaultOverdrawThreshold)
	if again := OptimizeOverdraw(cacheOrder, m.Positions, 16, DefaultOverdrawThreshold); !slices.Equal(got, again) {
		t.Fatal("OptimizeOverdraw is not deterministic")
	}
	if !sameTriangles(cacheOrder, got) {
		t.Fatal("OptimizeOverdraw changed the triangle set or a winding")
	}
	opt := m
	opt.Indices = got
	after := MeasureOverdraw(opt)
	acmr := MeasureVertexCache(opt, 16).ACMR
	t.Logf("overdraw %.4f -> %.4f, acmr %.4f -> %.4f", before.Overdraw, after.Overdraw, cacheACMR, acmr)
	if after.Covered != before.Covered {
		t.Fatalf("covered pixels changed %d -> %d", before.Covered, after.Covered)
	}
	if after.Overdraw >= before.Overdraw-0.05 {
		t.Fatalf("overdraw %.4f -> %.4f, want a reduction of at least 0.05", before.Overdraw, after.Overdraw)
	}
	if acmr > cacheACMR*DefaultOverdrawThreshold*1.05 {
		t.Fatalf("acmr %.4f -> %.4f grew past the %.2f threshold", cacheACMR, acmr, DefaultOverdrawThreshold)
	}
}

func TestOptimizeMeshReportsOverdraw(t *testing.T) {
	m := overdrawSpheres(3, 16, 8)
	plain := m
	plain.Indices = slices.Clone(m.Indices)
	plain.Positions = slices.Clone(m.Positions)
	if rep := OptimizeMesh(&plain, nil, OptimizeOptions{CacheSize: 16}); rep.Overdraw != nil {
		t.Fatalf("overdraw reported without OverdrawThreshold: %+v", rep.Overdraw)
	}
	rep := OptimizeMesh(&m, nil, OptimizeOptions{CacheSize: 16, OverdrawThreshold: DefaultOverdrawThreshold})
	if rep.Overdraw == nil || rep.Overdraw.Threshold != DefaultOverdrawThreshold {
		t.Fatalf("overdraw report = %+v", rep.Overdraw)
	}
	if rep.Overdraw.After != MeasureOverdraw(m) {
		t.Fatalf("reported after %+v, measured %+v", rep.Overdraw.After, MeasureOverdraw(m))
	}
	if rep.Overdraw.After.Overdraw >= MeasureOverdraw(plain).Overdraw {
		t.Fatalf("overdraw %.4f not below cache-only order %.4f", rep.Overdraw.After.Overdraw, MeasureOverdraw(plain).Overdraw)
	}
	if rep.Triangles != len(m.Indices)/3 || rep.Vertices != len(m.Positions) {
		t.Fatalf("report counts %d/%d, mesh %d/%d", rep.Triangles, rep.Vertices, len(m.Indices)/3, len(m.Positions))
	}
}

// sameTriangles reports whether b holds exactly the triangles of a, each with its winding, in any order.
func sameTriangles(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	count := map[[3]uint32]int{}
	for i := 0; i+2 < len(a); i += 3 {
		count[canonicalCyclicTri(a[i], a[i+1], a[i+2])]++
	}
	for i := 0; i+2 < len(b); i += 3 {
		k := canonicalCyclicTri(b[i], b[i+1], b[i+2])
		if count[k] == 0 {
			return false
		}
		count[k]--
	}
	return true
}
