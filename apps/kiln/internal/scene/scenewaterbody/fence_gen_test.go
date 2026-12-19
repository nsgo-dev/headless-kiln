package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBuildFenceAllSevenStyles(t *testing.T) {
	wantMats := map[string][]string{
		FenceStyleStoneWall:    {"stone", "stone_trim"},
		FenceStyleWoodenFence:  {"wood", "metal"},
		FenceStyleIronRailing:  {"stone", "stone_trim", "metal"},
		FenceStyleChainlink:    {"stone", "metal", "wire"},
		FenceStylePalisade:     {"wood", "rope"},
		FenceStyleSciFiBarrier: {"metal", "concrete", "emissive"},
		FenceStyleHedge:        {"stone", "foliage"},
	}

	pts := FenceRectPoints(8, 6)
	for _, style := range FenceStyles() {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildFence(FenceSpec{
				Style:      style,
				Points:     pts,
				Closed:     true,
				Height:     1.8,
				SegmentLen: 2.0,
				Thickness:  0.25,
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("BuildFence(%s): %v", style, err)
			}
			if stats.Style != style || !stats.Closed {
				t.Fatalf("unexpected stats header: %+v", stats)
			}
			if math.Abs(stats.Perimeter-28.0) > 1e-6 {
				t.Errorf("perimeter = %v, want 28.0", stats.Perimeter)
			}
			if stats.CornerPosts != 4 {
				t.Errorf("cornerPosts = %d, want 4", stats.CornerPosts)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 || !stats.HasTangents {
				t.Fatalf("invalid geometry stats: %+v", stats)
			}
			if !slices.Equal(stats.Materials, wantMats[style]) {
				t.Errorf("materials = %v, want %v", stats.Materials, wantMats[style])
			}

			// Verify unit normals, finite UVs, and emissive material on scifi-barrier.
			foundEmissive := false
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					if part.Material.Name == "emissive" && (part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0) {
						foundEmissive = true
					}
					if len(part.Mesh.Tangents) != len(part.Mesh.Positions) {
						t.Errorf("part %s missing tangents", part.Material.Name)
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 0.02 {
							t.Fatalf("part %s normal[%d] not unit length: %v", part.Material.Name, i, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv[%d] non-finite: %+v", part.Material.Name, i, uv)
						}
					}
				}
			}
			if style == FenceStyleSciFiBarrier && !foundEmissive {
				t.Errorf("scifi-barrier expected non-zero emissive hazard material")
			}

			// Verify GLB export succeeds.
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil || len(glb) == 0 {
				t.Fatalf("ExportGLB(%s): err=%v len=%d", style, err, len(glb))
			}
		})
	}
}

func TestBuildFenceOpenClosedRectCircle(t *testing.T) {
	// Open 3D sloped polyline.
	openPts := [][3]float64{{0, 0, 0}, {4, 0.5, 0}, {4, 1.0, 4}}
	_, openStats, err := BuildFence(FenceSpec{
		Style:  FenceStyleWoodenFence,
		Points: openPts,
		Closed: false,
	})
	if err != nil {
		t.Fatalf("open polyline: %v", err)
	}
	if openStats.Closed || openStats.CornerPosts != 3 {
		t.Fatalf("open stats mismatch: %+v", openStats)
	}
	if openStats.Bounds.Max[1] < 2.6 {
		t.Errorf("expected sloped 3D fence top > 2.6m, got %.2f", openStats.Bounds.Max[1])
	}

	// Closed polyline with 3 points.
	triPts := [][3]float64{{0, 0, 0}, {6, 0, 0}, {3, 0, 5}}
	_, closedStats, err := BuildFence(FenceSpec{
		Style:  FenceStyleStoneWall,
		Points: triPts,
		Closed: true,
	})
	if err != nil {
		t.Fatalf("closed triangle: %v", err)
	}
	if !closedStats.Closed || closedStats.CornerPosts != 3 {
		t.Fatalf("closed stats mismatch: %+v", closedStats)
	}

	// Circle perimeter.
	circPts := FenceCirclePoints(5.0, 2.0)
	_, circStats, err := BuildFence(FenceSpec{
		Style:  FenceStyleChainlink,
		Points: circPts,
		Closed: true,
	})
	if err != nil {
		t.Fatalf("circle fence: %v", err)
	}
	wantCirc := 2.0 * math.Pi * 5.0
	if math.Abs(circStats.Perimeter-wantCirc) > 0.4 {
		t.Errorf("circle perimeter = %.2f, want ~%.2f", circStats.Perimeter, wantCirc)
	}
	if circStats.Bounds.Min[0] > -4.8 || circStats.Bounds.Max[0] < 4.8 {
		t.Errorf("circle X bounds too narrow: [%.2f, %.2f]", circStats.Bounds.Min[0], circStats.Bounds.Max[0])
	}
}

func TestBuildFenceGateOpeningClearance(t *testing.T) {
	gateAt := 0.5
	gateWidth := 2.4
	pts := [][3]float64{{-6, 0, 0}, {6, 0, 0}}

	for _, style := range FenceStyles() {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildFence(FenceSpec{
				Style:      style,
				Points:     pts,
				Closed:     false,
				Height:     1.8,
				SegmentLen: 2.0,
				Thickness:  0.25,
				GateAt:     &gateAt,
				GateWidth:  gateWidth,
				Seed:       3,
			})
			if err != nil {
				t.Fatalf("BuildFence(%s with gate): %v", style, err)
			}
			if !stats.HasGate || stats.GateWidth != gateWidth {
				t.Fatalf("gate stats missing: %+v", stats)
			}

			// Verify clear opening around X = 0: no geometry should intrude into (-1.12, +1.12).
			// (Allow a tiny cap overhang margin of 0.08m at the gatepost inner edge.)
			clearHalf := gateWidth*0.5 - 0.08
			leftMaxX := math.Inf(-1)
			rightMinX := math.Inf(1)
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					for _, v := range part.Mesh.Positions {
						x := float64(v.X)
						if x > -clearHalf && x < clearHalf {
							t.Fatalf("style %s: vertex at X=%.3f intrudes into clear gate opening (-%.2f, +%.2f)", style, x, clearHalf, clearHalf)
						}
						if x <= -clearHalf && x > leftMaxX {
							leftMaxX = x
						}
						if x >= clearHalf && x < rightMinX {
							rightMinX = x
						}
					}
				}
			}
			actualClear := rightMinX - leftMaxX
			if actualClear < gateWidth-0.16 {
				t.Errorf("style %s: actual gate clearance = %.3fm, want >= %.3fm", style, actualClear, gateWidth-0.16)
			}
		})
	}

	// Also verify gate wrapping at gateAt=0.0 on a closed rectangle.
	zero := 0.0
	_, wrapStats, err := BuildFence(FenceSpec{
		Style:     FenceStyleIronRailing,
		Points:    FenceRectPoints(10, 8),
		Closed:    true,
		GateAt:    &zero,
		GateWidth: 2.0,
	})
	if err != nil {
		t.Fatalf("wrapped gate: %v", err)
	}
	if !wrapStats.HasGate || wrapStats.CornerPosts != 3 {
		t.Errorf("expected corner 0 swallowed by gate at 0.0 (3 corner posts left), got %+v", wrapStats)
	}
}

func TestBuildFenceDamageAndDeterminism(t *testing.T) {
	pts := FenceRectPoints(10, 8)
	scClean, cleanStats, err := BuildFence(FenceSpec{
		Style:  FenceStyleWoodenFence,
		Points: pts,
		Closed: true,
		Damage: 0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("clean fence: %v", err)
	}
	scDamagedA, dmgStatsA, err := BuildFence(FenceSpec{
		Style:  FenceStyleWoodenFence,
		Points: pts,
		Closed: true,
		Damage: 0.75,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("damaged fence A: %v", err)
	}
	scDamagedB, dmgStatsB, err := BuildFence(FenceSpec{
		Style:  FenceStyleWoodenFence,
		Points: pts,
		Closed: true,
		Damage: 0.75,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("damaged fence B: %v", err)
	}

	if cleanStats.Triangles == dmgStatsA.Triangles {
		t.Errorf("expected damage=0.75 to drop/alter pickets relative to damage=0 (both %d tris)", cleanStats.Triangles)
	}
	if dmgStatsA.Triangles != dmgStatsB.Triangles || dmgStatsA.Vertices != dmgStatsB.Vertices || dmgStatsA.Bounds != dmgStatsB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", dmgStatsA, dmgStatsB)
	}

	glbClean, _, err := sceneexportglb.ExportGLB(scClean.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB clean: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scDamagedA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scDamagedB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if bytes.Equal(glbClean, glbA) {
		t.Errorf("clean and damaged GLBs should differ")
	}
	if !bytes.Equal(glbA, glbB) {
		t.Errorf("damaged GLB outputs are not byte-identical")
	}
}

func TestBuildFenceValidationErrors(t *testing.T) {
	badGate := 1.5
	wideGate := 0.5
	cases := []struct {
		name string
		spec FenceSpec
	}{
		{"bad style", FenceSpec{Style: "laser-wall", Points: FenceRectPoints(6, 6), Closed: true}},
		{"too few open points", FenceSpec{Style: FenceStyleStoneWall, Points: [][3]float64{{0, 0, 0}}}},
		{"too few closed points", FenceSpec{Style: FenceStyleStoneWall, Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}, Closed: true}},
		{"low height", FenceSpec{Style: FenceStyleStoneWall, Points: FenceRectPoints(6, 6), Closed: true, Height: 0.1}},
		{"bad damage", FenceSpec{Style: FenceStyleStoneWall, Points: FenceRectPoints(6, 6), Closed: true, Damage: 1.5}},
		{"gate-at out of range", FenceSpec{Style: FenceStyleStoneWall, Points: FenceRectPoints(6, 6), Closed: true, GateAt: &badGate}},
		{"gate too wide", FenceSpec{Style: FenceStyleStoneWall, Points: [][3]float64{{0, 0, 0}, {2, 0, 0}}, GateAt: &wideGate, GateWidth: 1.9}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildFence(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
