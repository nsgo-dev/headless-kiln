package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

func TestMirrorCutInterpolatesColors(t *testing.T) {
	// A strip of two triangles crossing x = 0; the +X side holds most of the geometry, so it is kept and edge 0-2 is cut at f = 1/1.5.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 1}, {X: 1, Y: 1}, {X: -0.5}, {X: -0.5, Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 1}, {X: 1, Y: 1}, {}, {Y: 1}},
		Indices:   []uint32{0, 2, 1, 1, 2, 3},
		Colors:    []core.Color{0xFF0000FF, 0x00FF00FF, 0x0000FF80, 0x10203040},
	}
	vc := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: 0.5}, {X: 0.25, Y: 0.5, Z: 0.75, W: 1}}
	out, ex := mirrorMesh(m, "x", VertexExtras{Colors: vc})
	if len(out.Colors) != len(out.Positions) || len(ex.Colors) != len(out.Positions) {
		t.Fatalf("mirror kept %d colors and %d vertex colors for %d positions", len(out.Colors), len(ex.Colors), len(out.Positions))
	}
	const f = float32(1 / 1.5)
	wantC := lerpColor(m.Colors[0], m.Colors[2], f)
	if wantC != 0x5500AAAA {
		t.Fatalf("lerpColor = %#08x, want 0x5500aaaa", uint32(wantC))
	}
	wantVC := LerpVec4(vc[0], vc[2], f)
	found := false
	for i, p := range out.Positions {
		switch p {
		case math3d.Vec3{}:
			found = true
			if out.Colors[i] != wantC {
				t.Errorf("seam Mesh.Colors = %#08x, want %#08x", uint32(out.Colors[i]), uint32(wantC))
			}
			if ex.Colors[i] != wantVC {
				t.Errorf("seam VertexColors = %v, want %v", ex.Colors[i], wantVC)
			}
		case math3d.Vec3{X: 1}, math3d.Vec3{X: -1}:
			// The kept corner and its reflection both carry the corner's colours.
			if out.Colors[i] != m.Colors[0] || ex.Colors[i] != vc[0] {
				t.Errorf("vertex %v colours = %#08x %v, want %#08x %v", p, uint32(out.Colors[i]), ex.Colors[i], uint32(m.Colors[0]), vc[0])
			}
		}
	}
	if !found {
		t.Fatalf("no seam vertex at the origin in %v", out.Positions)
	}

	// A part without vertex colours stays without them.
	if _, ex := mirrorMesh(m, "x", VertexExtras{}); ex.Colors != nil {
		t.Errorf("mirror invented vertex colors: %v", ex.Colors)
	}
}

func TestSubdivideExtrasBlendsParentCorners(t *testing.T) {
	// A flat quad of two triangles: Loop's boundary rules keep the corners and put edge vertices at edge midpoints, so the blended colours there are exact.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	vc := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: 1}, {X: 1, Y: 1, W: 0}}
	sm, ex, err := SubdivideWithExtras(m, 1, VertexExtras{Colors: vc})
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Colors) != len(sm.Positions) {
		t.Fatalf("%d vertex colors for %d positions", len(ex.Colors), len(sm.Positions))
	}
	want := map[math3d.Vec3]math3d.Vec4{
		{}:               vc[0],
		{X: 1}:           vc[1],
		{X: 1, Y: 1}:     vc[2],
		{Y: 1}:           vc[3],
		{X: 0.5}:         LerpVec4(vc[0], vc[1], 0.5),
		{X: 1, Y: 0.5}:   LerpVec4(vc[1], vc[2], 0.5),
		{X: 0.5, Y: 1}:   LerpVec4(vc[2], vc[3], 0.5),
		{Y: 0.5}:         LerpVec4(vc[0], vc[3], 0.5),
		{X: 0.5, Y: 0.5}: LerpVec4(vc[0], vc[2], 0.5),
	}
	near := func(a, b math3d.Vec4) bool {
		return math.Abs(float64(a.X-b.X)) < 1e-5 && math.Abs(float64(a.Y-b.Y)) < 1e-5 && math.Abs(float64(a.Z-b.Z)) < 1e-5 && math.Abs(float64(a.W-b.W)) < 1e-5
	}
	for i, p := range sm.Positions {
		w, ok := want[p]
		if !ok {
			t.Errorf("unexpected subdivided vertex %v", p)
			continue
		}
		if !near(ex.Colors[i], w) {
			t.Errorf("vertex %v color = %v, want %v", p, ex.Colors[i], w)
		}
	}
}
