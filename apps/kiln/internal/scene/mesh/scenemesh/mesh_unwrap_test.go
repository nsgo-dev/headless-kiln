package scenemesh

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// A quad of two triangles sharing an edge: welded inside one chart its shared corners stay one vertex each, across a seam they split, and unwelded every corner has its own vertex, each keeping its own UV and source vertex.
func TestExpandUnwrappedCornersWeldsInsideCharts(t *testing.T) {
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	uv := func(src int) math3d.Vec2 {
		return math3d.Vec2{X: quad.Positions[src].X / 2, Y: quad.Positions[src].Y / 2}
	}
	oneChart := make([]math3d.Vec2, 6)
	for c, src := range quad.Indices {
		oneChart[c] = uv(int(src))
	}
	seam := append([]math3d.Vec2(nil), oneChart...)
	for c := 3; c < 6; c++ { // the second triangle in a chart of its own on the right half
		seam[c].X += 0.5
	}
	for _, tc := range []struct {
		name  string
		uv    []math3d.Vec2
		weld  bool
		verts int
	}{{"one chart", oneChart, true, 4}, {"seam", seam, true, 6}, {"unwelded", oneChart, false, 6}} {
		t.Run(tc.name, func(t *testing.T) {
			out, srcIdx := expandUnwrappedCorners(quad, lightbake.UnwrapResult{UV2: tc.uv, PerCorner: true}, tc.weld)
			if len(out.Positions) != tc.verts || len(srcIdx) != tc.verts || len(out.Indices) != 6 {
				t.Fatalf("%d vertices, %d sources, %d indices; want %d, %d and 6", len(out.Positions), len(srcIdx), len(out.Indices), tc.verts, tc.verts)
			}
			for c, vi := range out.Indices {
				src := int(quad.Indices[c])
				if srcIdx[vi] != src || out.Positions[vi] != quad.Positions[src] || out.UVs[vi] != tc.uv[c] || out.UV2s[vi] != tc.uv[c] {
					t.Errorf("corner %d: vertex %d from source %d at %v with UV %v, want source %d at %v with UV %v", c, vi, srcIdx[vi], out.Positions[vi], out.UVs[vi], src, quad.Positions[src], tc.uv[c])
				}
			}
		})
	}
}

// TestUnwrapReadsUnmirrored counts triangles whose UVs, V pointing down, show a texture mirrored on a tetrahedron seen from outside, under a plain world and one that mirrors it, which turns its winding inwards.
func TestUnwrapReadsUnmirrored(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}},
		Indices:   []uint32{0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3},
	}
	for _, x := range []float32{1, -1} {
		world := math3d.Scale(math3d.Vec3{X: x, Y: 1, Z: 1})
		for _, unfold := range []bool{false, true} {
			unwrap := func() (lightbake.UnwrapResult, error) { return UnwrapMesh(m, world, 64, 2, 1024) }
			if unfold {
				unwrap = func() (lightbake.UnwrapResult, error) { return NewUnfoldUnwrapper(m, world).Unwrap(64, 2, 1024) }
			}
			res, err := unwrap()
			if err != nil {
				t.Fatal(err)
			}
			out, _, err := ApplyUnwrappedUV(m, res, false)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < len(out.Indices); i += 3 {
				a, p, q := out.UVs[out.Indices[i]], out.UVs[out.Indices[i+1]], out.UVs[out.Indices[i+2]]
				if area := ((p.X-a.X)*(q.Y-a.Y) - (p.Y-a.Y)*(q.X-a.X)) * x; area >= 0 {
					t.Errorf("world scaled %v along X, unfolded %v: triangle %d has UV area %v as seen, want it below 0", x, unfold, i/3, area)
				}
			}
			for i, c := range res.Charts {
				if c.Rect.Y < 0 || c.Rect.Y+c.Rect.H > res.Height {
					t.Errorf("chart %d at %+v leaves the atlas, %d tall", i, c.Rect, res.Height)
				}
			}
		}
	}
}
