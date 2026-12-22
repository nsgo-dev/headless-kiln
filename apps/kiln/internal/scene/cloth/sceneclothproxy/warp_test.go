package sceneclothproxy

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func warpSpec(from, to [3]float64) WarpSpec {
	return WarpSpec{From: &from, To: &to}
}

func warpPositions(t *testing.T, opts WarpOptions) ([]math3d.Vec3, []math3d.Vec3, WarpReport) {
	t.Helper()
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{X: 5})
	rep, err := Warp(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	return m.Positions, m.Normals, rep
}

func TestWarpNoOpIsBitIdentical(t *testing.T) {
	rest := hookGrid(8)
	zero := warpSpec([3]float64{0, 0, 0}, [3]float64{0, 1, 0})
	zero.Strength = hookF(0)
	far := warpSpec([3]float64{10, 0, 0}, [3]float64{10, 3, 0})
	far.Falloff, far.Radius = HookFalloffSmooth, 1
	for name, spec := range map[string]WarpSpec{"strength 0": zero, "outside radius": far} {
		pos, nrm, rep := warpPositions(t, WarpOptions{Warp: spec})
		if !slices.Equal(pos, rest.Positions) || !slices.Equal(nrm, rest.Normals) || rep.Moved != 0 || len(rep.Warnings) == 0 {
			t.Fatalf("%s: moved %d, warnings %v; want the grid untouched", name, rep.Moved, rep.Warnings)
		}
	}
}

func TestWarpFullMovesFromOntoTo(t *testing.T) {
	// The grid vertex at (1, 0, 1) is the from point; with a 90 degree turn and scale 2 every vertex follows to·from⁻¹.
	spec := warpSpec([3]float64{1, 0, 1}, [3]float64{2, 3, -1})
	spec.Rotate, spec.Scale = hookV(0, 90, 0), hookV(2, 2, 2)
	for _, mode := range []WarpMode{WarpOffset, WarpTransform} {
		spec.Mode = mode
		pos, _, rep := warpPositions(t, WarpOptions{Warp: spec})
		rest := hookGrid(8).Positions
		corner := slices.Index(rest, math3d.Vec3{X: 1, Z: 1})
		if got := pos[corner]; math.Abs(float64(got.X)-2) > 1e-6 || math.Abs(float64(got.Y)-3) > 1e-6 || math.Abs(float64(got.Z)+1) > 1e-6 {
			t.Fatalf("%s: from vertex landed on %v, want (2, 3, -1)", mode, got)
		}
		// (0, 0, 1) is 1 m along -x from the from point: turned 90 degrees about y it points along +z, scaled 2.
		v := slices.Index(rest, math3d.Vec3{Z: 1})
		if got := pos[v]; math.Abs(float64(got.X)-2) > 1e-5 || math.Abs(float64(got.Z)-1) > 1e-5 {
			t.Fatalf("%s: vertex 1 m from the from point landed on %v, want (2, 3, 1)", mode, got)
		}
		if rep.Moved != len(rest) {
			t.Fatalf("%s: moved %d of %d", mode, rep.Moved, len(rest))
		}
	}
}

func TestWarpFalloffMonotone(t *testing.T) {
	for _, f := range HookFalloffs {
		if f == HookFalloffNone {
			continue
		}
		prev := math.Inf(1)
		for i := 0; i <= 100; i++ {
			d := 1.2 * float64(i) / 100
			w := HookFalloffWeight(f, d, 1)
			if w > prev+1e-12 || w < 0 || w > 1 {
				t.Fatalf("%s: weight %v at %v after %v, want non-increasing in [0, 1]", f, w, d, prev)
			}
			prev = w
		}
		if HookFalloffWeight(f, 0, 1) != 1 || HookFalloffWeight(f, 1.01, 1) != 0 {
			t.Fatalf("%s: weight 1 at the center and 0 past the radius", f)
		}
	}
	// The warp follows the curve: lifts shrink with the distance from the from point.
	spec := warpSpec([3]float64{-1, 0, 0}, [3]float64{-1, 1, 0})
	spec.Falloff, spec.Radius = HookFalloffSmooth, 2
	pos, _, _ := warpPositions(t, WarpOptions{Warp: spec})
	for v, p := range hookGrid(8).Positions {
		want := HookFalloffWeight(HookFalloffSmooth, math.Hypot(float64(p.X)+1, float64(p.Z)), 2)
		if math.Abs(float64(pos[v].Y)-want) > 1e-6 {
			t.Fatalf("vertex %d lifted %v, want %v", v, pos[v].Y, want)
		}
	}
}

func TestWarpGroupMasks(t *testing.T) {
	spec := warpSpec([3]float64{0, 0, 0}, [3]float64{0, 1, 0})
	pos, _, rep := warpPositions(t, WarpOptions{Warp: spec, Group: "group:right", Groups: map[string]scenecore5.MaskSpec{"right": {Type: MaskBox, Min: [3]float64{0.1, -1, -2}, Max: [3]float64{2, 1, 2}}}})
	for v, p := range hookGrid(8).Positions {
		inside := p.X >= 0.1
		if moved := pos[v].Y != 0; moved != inside {
			t.Fatalf("vertex %d at %v moved %v, want only x >= 0.1", v, p, moved)
		}
	}
	if rep.Weighted == 0 || rep.Weighted == rep.Vertices {
		t.Fatalf("weighted %d of %d", rep.Weighted, rep.Vertices)
	}
}

func TestWarpTransformModeRotatesAboutFrom(t *testing.T) {
	// At strength 0.5 a 120 degree turn about (1, 0, 0) moves (2, 0, 0) 60 degrees along the arc, and halfway along the straight line to its full turn.
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: 2}}}
	for mode, want := range map[WarpMode][3]float64{WarpTransform: {1.5, 0, -math.Sqrt(3) / 2}, WarpOffset: {1.25, 0, -math.Sqrt(3) / 4}} {
		spec := warpSpec([3]float64{1, 0, 0}, [3]float64{1, 0, 0})
		spec.Rotate, spec.Strength, spec.Mode = hookV(0, 120, 0), hookF(0.5), mode
		x, err := resolveWarp(hookScene(t, math3d.Vec3{}, math3d.Vec3{}), spec)
		if err != nil {
			t.Fatal(err)
		}
		got := scenesurfacedeform.SdefVec(warpMesh(m, x, nil).Positions[0])
		if scenesculpt.Norm3(scenecore3.Sub3(got, want)) > 1e-5 {
			t.Fatalf("%s: got %v, want %v", mode, got, want)
		}
	}
}

func TestWarpNodesAndDeterminism(t *testing.T) {
	spec := WarpSpec{FromNode: "Empty", To: &[3]float64{5, 2, 0}, Falloff: HookFalloffSphere, Radius: 5, Mode: WarpTransform, Rotate: hookV(10, 20, 30)}
	a, _, ra := warpPositions(t, WarpOptions{Warp: spec})
	b, _, rb := warpPositions(t, WarpOptions{Warp: spec})
	if !slices.Equal(a, b) || ra.Moved != rb.Moved || ra.Moved == 0 {
		t.Fatalf("two runs differ or move nothing: %d vs %d", ra.Moved, rb.Moved)
	}
}

func TestWarpErrors(t *testing.T) {
	p := &[3]float64{}
	for _, tc := range []struct {
		spec WarpSpec
		want string
	}{
		{WarpSpec{To: p}, "from and fromNode"},
		{WarpSpec{From: p, FromNode: "x", To: p}, "from and fromNode"},
		{WarpSpec{From: p}, "to and toNode"},
		{WarpSpec{From: p, To: p, Falloff: "wobbly"}, "falloff"},
		{WarpSpec{From: p, To: p, Falloff: HookFalloffLinear}, "radius > 0"},
		{WarpSpec{From: p, To: p, Mode: "bend"}, "mode"},
		{WarpSpec{From: p, To: p, Strength: hookF(math.NaN())}, "strength"},
		{WarpSpec{From: p, To: p, Scale: hookV(1, 0, 1)}, "scale"},
	} {
		if err := ValidateWarpSpec(tc.spec); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v: err %v, want %q", tc.spec, err, tc.want)
		}
	}
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	if _, err := Warp(b, WarpOptions{Warp: WarpSpec{FromNode: "Nope", To: p}}); err == nil || !strings.Contains(err.Error(), "no node named") {
		t.Fatalf("missing node: %v", err)
	}
	if _, err := Warp(b, WarpOptions{Warp: warpSpec(*p, *p), Group: "group:none"}); err == nil || !strings.Contains(err.Error(), "unknown vertex group") {
		t.Fatalf("missing group: %v", err)
	}
}

func TestWarpModifierStackStep(t *testing.T) {
	spec, err := ParseModifierStackYAML([]byte(`vertexGroups:
  right: {type: box, min: [0.1, -1, -2], max: [2, 1, 2]}
modifiers:
  - type: warp
    mask: right
    warp: {from: [0, 0, 0], to: [0, 1, 0]}
`))
	if err != nil {
		t.Fatal(err)
	}
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{X: 5})
	if _, err := ApplyModifierStack(b, spec); err != nil {
		t.Fatal(err)
	}
	for v, p := range hookGrid(8).Positions {
		got := b.Drawables[0].Parts[0].Mesh.Positions[v]
		want := float32(0)
		if p.X >= 0.1 {
			want = 1
		}
		if math.Abs(float64(got.Y-want)) > 1e-6 {
			t.Fatalf("vertex %d at %v: y %v, want %v", v, p, got.Y, want)
		}
	}
	if _, err := ParseModifierStackYAML([]byte("modifiers:\n  - type: warp\n")); err == nil || !strings.Contains(err.Error(), "warp block") {
		t.Fatalf("missing warp block: %v", err)
	}
}

func TestUVWarpModifierStackStep(t *testing.T) {
	spec, err := ParseModifierStackYAML([]byte(`vertexGroups:
  far: {type: box, min: [0.5, -1, -1], max: [2, 1, 2]}
modifiers:
  - type: uv_warp
    mask: far
    uvWarp: {offset: [0.25, 0], from: [0, 0, 0], to: [0, 0, 0.5], axisU: z}
`))
	if err != nil {
		t.Fatal(err)
	}
	m := makeQuadMesh(1, 1)
	b := wrapSinglePartBuilt(m, nil, nil)
	if _, err := ApplyModifierStack(b, spec); err != nil {
		t.Fatal(err)
	}
	for v, uv := range m.UVs {
		got := b.Drawables[0].Parts[0].Mesh.UVs[v]
		want := uv
		if m.Positions[v].X >= 0.5 {
			// The offset moves U by 0.25 and the to frame, half a unit along Z read as U, back by 0.5.
			want.X -= 0.25
		}
		if math.Abs(float64(got.X-want.X)) > 1e-6 || math.Abs(float64(got.Y-want.Y)) > 1e-6 {
			t.Fatalf("vertex %d: uv %v, want %v", v, got, want)
		}
	}
	for _, bad := range []string{
		"modifiers:\n  - type: uv_warp\n",
		"modifiers:\n  - type: uv_warp\n    uvWarp: {from: [0, 0, 0]}\n",
		"modifiers:\n  - type: uv_warp\n    uvWarp: {axisU: y}\n",
		"modifiers:\n  - type: warp\n    warp: {from: [0, 0, 0], to: [0, 0, 0]}\n    uvWarp: {}\n",
	} {
		if _, err := ParseModifierStackYAML([]byte(bad)); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}
