package sceneprop

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func TestBuildCableAllStyles(t *testing.T) {
	anchors := [][3]float64{{0, 4, 0}, {8, 4, 0}}

	for _, style := range CableStyles() {
		t.Run(style, func(t *testing.T) {
			count := 1
			if style == CableStylePowerline {
				count = 3
			}
			sc, stats, err := BuildCable(CableSpec{
				Style:      style,
				Anchors:    anchors,
				Sag:        0.9,
				Radius:     0.03,
				Segments:   28,
				Count:      count,
				Wind:       0.15,
				Seed:       7,
				WindColors: true,
			})
			if err != nil {
				t.Fatalf("BuildCable(%s) failed: %v", style, err)
			}
			if stats.Style != style {
				t.Fatalf("style = %q, want %q", stats.Style, style)
			}
			if stats.Spans != 1 || stats.Count != count {
				t.Fatalf("spans=%d count=%d, want 1 and %d", stats.Spans, stats.Count, count)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected geometry for %s, got verts=%d tris=%d", style, stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents || !stats.HasVertexColors {
				t.Fatalf("expected tangents and vertex colors for %s: %+v", style, stats)
			}
			if stats.ArcLength <= 8.0 {
				t.Fatalf("expected catenary arc length > chord 8.0m, got %v", stats.ArcLength)
			}

			// Verify every part has valid unit normals, tangents, and vertex colors in [0, 1].
			for _, dr := range sc.Built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("empty part in %s", style)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("attribute count mismatch in %s", style)
					}
					if len(m.LinearColors) != len(m.Positions) || len(part.VertexColors) != len(m.Positions) {
						t.Fatalf("vertex color count mismatch in %s", style)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s normal[%d] not unit length: %v (len=%v)", style, i, n, l)
						}
					}
					for i, vc := range m.LinearColors {
						if vc.X < -1e-5 || vc.X > 1.0+1e-5 {
							t.Fatalf("%s vertex color R[%d] out of [0,1]: %v", style, i, vc.X)
						}
					}
				}
			}

			// Verify GLB export succeeds cleanly.
			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s) failed: %v", style, err)
			}
			if len(glb) == 0 || rep.Meshes == 0 {
				t.Fatalf("ExportGLB(%s) produced empty output", style)
			}
		})
	}
}

func TestCatenaryExactEndpointsAndSagDepth(t *testing.T) {
	cases := []struct {
		name string
		p0   [3]float64
		p1   [3]float64
		sag  float64
	}{
		{name: "level", p0: [3]float64{0, 4, 0}, p1: [3]float64{8, 4, 0}, sag: 1.2},
		{name: "sloped_up", p0: [3]float64{-2, 2.5, 1}, p1: [3]float64{6, 5.5, 4}, sag: 0.75},
		{name: "sloped_down", p0: [3]float64{1, 7.0, -3}, p1: [3]float64{11, 3.0, 2}, sag: 2.0},
		{name: "taut_zero_sag", p0: [3]float64{0, 3, 0}, p1: [3]float64{5, 4, 2}, sag: 0.0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sp := solveCatenarySpan(tc.p0, tc.p1, tc.sag, 0)

			got0 := sp.Eval(0)
			got1 := sp.Eval(1)
			if scenescatter.SVecLen(cVecSub(got0, tc.p0)) > 1e-9 {
				t.Fatalf("start endpoint mismatch: got %v, want %v", got0, tc.p0)
			}
			if scenescatter.SVecLen(cVecSub(got1, tc.p1)) > 1e-9 {
				t.Fatalf("end endpoint mismatch: got %v, want %v", got1, tc.p1)
			}

			mid := sp.Eval(0.5)
			chordMidY := 0.5 * (tc.p0[1] + tc.p1[1])
			gotSag := chordMidY - mid[1]
			if math.Abs(gotSag-tc.sag) > 1e-5 {
				t.Fatalf("mid-span sag = %.8f, want %.8f", gotSag, tc.sag)
			}
		})
	}

	// Verify actual generated mesh bounds reflect the exact sag depth and endpoints.
	sag := 1.25
	r := 0.02
	sc, stats, err := BuildCable(CableSpec{
		Style:    CableStyleCable,
		Anchors:  [][3]float64{{0, 5, 0}, {10, 5, 0}},
		Sag:      sag,
		Radius:   r,
		Segments: 40,
		Count:    1,
	})
	if err != nil {
		t.Fatalf("BuildCable failed: %v", err)
	}
	for i, part := range sc.Built.Drawables[0].Parts {
		if stats.HasVertexColors || len(part.VertexColors) != 0 || len(part.Mesh.LinearColors) != 0 {
			t.Errorf("part %d has wind colors by default", i)
		}
	}
	wantMinY := 5.0 - sag - r
	if math.Abs(stats.Bounds.Min[1]-wantMinY) > 0.03 {
		t.Fatalf("mesh min Y = %.4f, want approx %.4f (anchor 5.0 - sag %.2f - r %.3f)", stats.Bounds.Min[1], wantMinY, sag, r)
	}
	// First and last swept rings on the main cable part must be centered at the anchors.
	cableMesh := sc.Built.Drawables[0].Parts[0].Mesh
	nRing := 13 // 12 radial segments + 1 seam vertex
	avgRing := func(start int) [3]float64 {
		var sum [3]float64
		for j := range 12 {
			p := cableMesh.Positions[start+j]
			sum[0] += float64(p.X)
			sum[1] += float64(p.Y)
			sum[2] += float64(p.Z)
		}
		return [3]float64{sum[0] / 12, sum[1] / 12, sum[2] / 12}
	}
	cStart := avgRing(0)
	cEnd := avgRing(40 * nRing)
	if scenescatter.SVecLen(cVecSub(cStart, [3]float64{0, 5, 0})) > 1e-4 {
		t.Fatalf("start ring center = %v, want [0 5 0]", cStart)
	}
	if scenescatter.SVecLen(cVecSub(cEnd, [3]float64{10, 5, 0})) > 1e-4 {
		t.Fatalf("end ring center = %v, want [10 5 0]", cEnd)
	}
}

func TestCableMultiSpanAndVertexColorSwayWeights(t *testing.T) {
	anchors := [][3]float64{
		{0, 4, 0},
		{6, 4.5, 0},
		{12, 3.8, 3},
	}
	sc, stats, err := BuildCable(CableSpec{
		Style:      CableStyleCable,
		Anchors:    anchors,
		Sag:        0.9,
		Radius:     0.025,
		Segments:   24,
		Count:      1,
		Wind:       0.4,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildCable multi-span failed: %v", err)
	}
	if stats.Spans != 2 {
		t.Fatalf("spans = %d, want 2", stats.Spans)
	}

	// Check vertex-color R sway weights on the main cable part:
	// - Near every anchor (start, middle pole, end): R must be 0.
	// - At mid-spans: max R must be ~1.0 (> 0.95).
	mainPart := sc.Built.Drawables[0].Parts[0]
	var maxSway float32
	anchorPinnedHits := make([]int, len(anchors))
	for i, p := range mainPart.Mesh.Positions {
		rWeight := mainPart.VertexColors[i].X
		if rWeight > maxSway {
			maxSway = rWeight
		}
		pos := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for ai, anc := range anchors {
			if scenescatter.SVecLen(cVecSub(pos, anc)) <= 0.04 {
				anchorPinnedHits[ai]++
				if rWeight > 1e-5 {
					t.Fatalf("vertex near anchor %d has non-zero sway weight R=%v", ai, rWeight)
				}
			}
		}
	}
	for ai, hits := range anchorPinnedHits {
		if hits == 0 {
			t.Fatalf("expected vertices anchored at anchor %d (%v), found 0", ai, anchors[ai])
		}
	}
	if maxSway < 0.95 {
		t.Fatalf("expected mid-span sway weight close to 1.0, got max R=%v", maxSway)
	}

	// Verify lateral wind displaced the cable in Z (span 0 runs along +X, so wind pushes along +Z).
	if stats.Bounds.Max[2] < 3.0 {
		t.Fatalf("expected bounds max Z >= 3.0, got %v", stats.Bounds.Max[2])
	}
	// Check continuous arc-length UVs across multi-span.
	maxV := float32(0)
	for _, uv := range mainPart.Mesh.UVs {
		if uv.Y > maxV {
			maxV = uv.Y
		}
	}
	if math.Abs(float64(maxV)-stats.ArcLength) > 0.05 {
		t.Fatalf("max UV.Y = %.4f, want approx arcLength %.4f", maxV, stats.ArcLength)
	}
}

func TestBuildCableDeterminism(t *testing.T) {
	spec := CableSpec{
		Style:    CableStyleBunting,
		Anchors:  [][3]float64{{0, 4, 0}, {5, 3.6, 1}, {10, 4.2, 0}},
		Sag:      0.7,
		Radius:   0.025,
		Segments: 24,
		Count:    2,
		Wind:     0.2,
		Seed:     42,
	}
	scA, stA, err := BuildCable(spec)
	if err != nil {
		t.Fatalf("BuildCable A failed: %v", err)
	}
	scB, stB, err := BuildCable(spec)
	if err != nil {
		t.Fatalf("BuildCable B failed: %v", err)
	}
	if stA.Vertices != stB.Vertices || stA.Triangles != stB.Triangles || stA.Bounds != stB.Bounds {
		t.Fatalf("stats differ: %+v vs %+v", stA, stB)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("cable GLB outputs are not byte-identical")
	}
}

func TestBuildCableValidationErrors(t *testing.T) {
	cases := []CableSpec{
		{Style: "unknown", Anchors: [][3]float64{{0, 4, 0}, {8, 4, 0}}},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}}},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}, {0, 4, 0}}},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}, {8, 4, 0}}, Sag: -0.5},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}, {8, 4, 0}}, Radius: -0.1},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}, {8, 4, 0}}, Segments: 1},
		{Style: CableStyleCable, Anchors: [][3]float64{{0, 4, 0}, {8, 4, 0}}, Count: 20},
	}
	for i, tc := range cases {
		if _, _, err := BuildCable(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
