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
