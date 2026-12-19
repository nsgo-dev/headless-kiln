package sceneuvminimize

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMinimizeStretchMonotonic(t *testing.T) {
	prev := math.Inf(1)
	var first UVMinimizeStretchReport
	for i, iters := range []int{1, 2, 4, 8, 16, 32} {
		b := makeBuiltSingle("strip", makeCurvedQuadStripMesh(8, 4))
		rep, err := MinimizeBuiltUVStretch(b, "", UVMinimizeStretchOptions{Iterations: iters})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = rep
		}
		if rep.Before != first.Before {
			t.Fatalf("stretch before differs between runs: %v vs %v", rep.Before, first.Before)
		}
		if rep.After > prev {
			t.Errorf("%d iterations: L2 stretch %.4f, above %.4f after fewer iterations", iters, rep.After, prev)
		}
		prev = rep.After
		mesh := b.Drawables[0].Parts[0].Mesh
		for tri := range len(mesh.Indices) / 3 {
			a, b, c := mesh.UVs[mesh.Indices[3*tri]], mesh.UVs[mesh.Indices[3*tri+1]], mesh.UVs[mesh.Indices[3*tri+2]]
			if (b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X) <= 0 {
				t.Fatalf("%d iterations flipped triangle %d", iters, tri)
			}
		}
	}
	if prev >= first.Before {
		t.Errorf("L2 stretch %.4f -> %.4f, want lower", first.Before, prev)
	}
}

func TestMinimizeStretchPinnedBoundaryAndBlend(t *testing.T) {
	const cols, rows = 8, 4
	orig := makeCurvedQuadStripMesh(cols, rows)
	b := makeBuiltSingle("strip", makeCurvedQuadStripMesh(cols, rows))
	rep, err := MinimizeBuiltUVStretch(b, "", UVMinimizeStretchOptions{Iterations: 20, PinBoundary: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.After >= rep.Before {
		t.Errorf("pinned L2 stretch %.4f -> %.4f, want lower", rep.Before, rep.After)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	interiorMoved := false
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			v := r*(cols+1) + c
			onBoundary := r == 0 || r == rows || c == 0 || c == cols
			if onBoundary && mesh.UVs[v] != orig.UVs[v] {
				t.Errorf("boundary vertex %d moved: %v -> %v", v, orig.UVs[v], mesh.UVs[v])
			}
			if !onBoundary && mesh.UVs[v] != orig.UVs[v] {
				interiorMoved = true
			}
			if mesh.UV2s[v] != mesh.UVs[v] {
				t.Errorf("vertex %d UV2 %v not kept in step with UV %v", v, mesh.UV2s[v], mesh.UVs[v])
			}
		}
	}
	if !interiorMoved {
		t.Error("no interior vertex moved")
	}
	if len(mesh.Tangents) != len(mesh.Positions) {
		t.Errorf("tangents not regenerated: %d for %d vertices", len(mesh.Tangents), len(mesh.Positions))
	}

	kept := makeBuiltSingle("strip", makeCurvedQuadStripMesh(cols, rows))
	if _, err := MinimizeBuiltUVStretch(kept, "", UVMinimizeStretchOptions{Iterations: 20, Blend: 1}); err != nil {
		t.Fatal(err)
	}
	for v, uv := range kept.Drawables[0].Parts[0].Mesh.UVs {
		if d := math.Hypot(float64(uv.X-orig.UVs[v].X), float64(uv.Y-orig.UVs[v].Y)); d > 1e-6 {
			t.Fatalf("blend 1 moved vertex %d by %g", v, d)
		}
	}
}

func TestMinimizeStretchKeepsIslandArea(t *testing.T) {
	b := makeBuiltSingle("strip", makeCurvedQuadStripMesh(8, 4))
	before := sceneuvstretch.ComputeMeshUVStretch(b.Drawables[0].Parts[0].Mesh, math3d.Mat4Identity())
	if _, err := MinimizeBuiltUVStretch(b, "", UVMinimizeStretchOptions{Iterations: 30}); err != nil {
		t.Fatal(err)
	}
	after := sceneuvstretch.ComputeMeshUVStretch(b.Drawables[0].Parts[0].Mesh, math3d.Mat4Identity())
	if r := after.TotalAreaUV / before.TotalAreaUV; math.Abs(r-1) > 1e-4 {
		t.Errorf("island UV area changed by a factor %.6f", r)
	}
	d, ok := MeasureBuiltUVDistortion(b, "")
	if !ok || d.L2Stretch < 1 {
		t.Errorf("MeasureBuiltUVDistortion = %+v, %v; want L2 stretch >= 1", d, ok)
	}
}

func TestMinimizeStretchRejectsBadOptions(t *testing.T) {
	b := makeBuiltSingle("strip", makeCurvedQuadStripMesh(2, 2))
	for _, o := range []UVMinimizeStretchOptions{{Iterations: -1}, {Blend: -0.1}, {Blend: 1.5}, {Blend: math.NaN()}} {
		if _, err := MinimizeBuiltUVStretch(b, "", o); err == nil {
			t.Errorf("options %+v: want an error", o)
		}
	}
	if _, err := MinimizeBuiltUVStretch(b, "nope", UVMinimizeStretchOptions{}); err == nil {
		t.Error("unknown object: want an error")
	}
}
