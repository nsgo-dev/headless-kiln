package authormeshdecimate

import (
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestSimplifyLockedBorders decimates a domed 10x10 terrain tile to a third of its triangles and checks every one of its 40 border vertices stays where it was, and that an error bound is refused.
func TestSimplifyLockedBorders(t *testing.T) {
	const n = 10
	var m render3d.Mesh
	for iz := 0; iz <= n; iz++ {
		for ix := 0; ix <= n; ix++ {
			u, v := float64(ix)/n, float64(iz)/n
			m.Positions = append(m.Positions, math3d.Vec3{X: float32((u - 0.5) * 4), Y: float32(0.35 * math.Sin(u*math.Pi) * math.Sin(v*math.Pi)), Z: float32((v - 0.5) * 4)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for iz := 0; iz < n; iz++ {
		for ix := 0; ix < n; ix++ {
			i0, i1 := uint32(iz*(n+1)+ix), uint32(iz*(n+1)+ix+1)
			i2, i3 := uint32((iz+1)*(n+1)+ix), uint32((iz+1)*(n+1)+ix+1)
			m.Indices = append(m.Indices, i0, i2, i1, i1, i2, i3)
		}
	}

	out, err := SimplifyLockedBorders(m, render3d.SimplifyOptions{Ratio: 0.35})
	if err != nil {
		t.Fatalf("SimplifyLockedBorders: %v", err)
	}
	if tris := len(out.Indices) / 3; tris >= 2*n*n || tris == 0 {
		t.Fatalf("decimated to %d triangles of %d", tris, 2*n*n)
	}
	if len(out.UVs) != len(out.Positions) || len(out.Normals) != len(out.Positions) {
		t.Fatalf("lost attributes: %d positions, %d UVs, %d normals", len(out.Positions), len(out.UVs), len(out.Normals))
	}
	for _, p := range m.Positions {
		if math.Abs(float64(p.X)) < 2-1e-4 && math.Abs(float64(p.Z)) < 2-1e-4 {
			continue
		}
		found := false
		for _, q := range out.Positions {
			if q.Sub(p).LenSq() < 1e-10 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("border vertex %v moved or went", p)
		}
	}

	if _, err := SimplifyLockedBorders(m, render3d.SimplifyOptions{Ratio: 0.5, MaxError: 0.01}); !errors.Is(err, render3d.ErrInvalidSimplifyOptions) {
		t.Fatalf("MaxError: got %v, want ErrInvalidSimplifyOptions", err)
	}
}
