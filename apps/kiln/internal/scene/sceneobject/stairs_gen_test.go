package sceneobject

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestStairsGenAllTypesAndCollisionExport(t *testing.T) {
	types := StairsTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 stairs types, got %d: %v", len(types), types)
	}

	for _, stType := range types {
		t.Run(stType, func(t *testing.T) {
			visual, col, stats, err := BuildStairs(StairsSpec{
				Type:       stType,
				Style:      StairsStyleStone,
				Height:     3.0,
				StepHeight: 0.18,
				StepDepth:  0.28,
				Railings:   StairsRailingsBoth,
			})
			if err != nil {
				t.Fatalf("BuildStairs(%s): %v", stType, err)
			}
			if stats.Type != stType || stats.Style != StairsStyleStone {
				t.Fatalf("unexpected type/style: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 || !stats.HasTangents {
				t.Fatalf("expected valid visual geometry and tangents: %+v", stats)
			}
			if math.Abs(stats.EntryAnchor[1]) > 1e-6 {
				t.Errorf("entry anchor Y = %v, want 0", stats.EntryAnchor[1])
			}
			if math.Abs(stats.ExitAnchor[1]-3.0) > 1e-6 {
				t.Errorf("exit anchor Y = %v, want 3.0", stats.ExitAnchor[1])
			}
			if stats.SlopeAngleDeg <= 0 || stats.SlopeAngleDeg > 90.0 {
				t.Errorf("slope angle = %v, want in (0, 90]", stats.SlopeAngleDeg)
			}

			// Validate all visual mesh parts have unit normals, UVs, and tangents.
			parts := visual.Built.Drawables[0].Parts
			if len(parts) == 0 {
				t.Fatalf("no visual parts for %s", stType)
			}
			for i, p := range parts {
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
					}
				}
			}

			visGLB, report, err := sceneexportglb.ExportGLB(visual.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(visual %s): %v", stType, err)
			}
			if len(visGLB) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected visual GLB export: bytes=%d mats=%d", len(visGLB), report.Materials)
			}

			// Validate simplified smooth collision proxy mesh.
			if col == nil || len(col.Built.Drawables) == 0 || len(col.Built.Drawables[0].Parts) != 1 {
				t.Fatalf("expected single-part collision scene for %s", stType)
			}
			colPart := col.Built.Drawables[0].Parts[0]
			if colPart.Material.Name != "collision" {
				t.Errorf("collision material = %q, want collision", colPart.Material.Name)
			}
			if len(colPart.Mesh.Positions) != stats.CollisionVertices || len(colPart.Mesh.Indices)/3 != stats.CollisionTriangles {
				t.Errorf("collision stats mismatch: stats=(%d,%d) mesh=(%d,%d)",
					stats.CollisionVertices, stats.CollisionTriangles, len(colPart.Mesh.Positions), len(colPart.Mesh.Indices)/3)
			}
			if stats.CollisionTriangles <= 0 || stats.CollisionTriangles >= stats.Triangles {
				t.Errorf("collision tris = %d should be > 0 and < visual tris (%d)", stats.CollisionTriangles, stats.Triangles)
			}
			if len(colPart.Mesh.Tangents) != len(colPart.Mesh.Positions) {
				t.Errorf("collision tangents mismatch")
			}
			colMaxY := math.Inf(-1)
			for _, p := range colPart.Mesh.Positions {
				colMaxY = max(colMaxY, float64(p.Y))
			}
			if math.Abs(colMaxY-3.0) > 0.08 {
				t.Errorf("collision maxY = %.4f, want ~3.0", colMaxY)
			}
			colGLB, _, err := sceneexportglb.ExportGLB(col.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(collision %s): %v", stType, err)
			}
			if len(colGLB) == 0 {
				t.Fatalf("empty collision GLB for %s", stType)
			}
		})
	}
}

func TestStairsGenAllStyles(t *testing.T) {
	styles := StairsStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 stairs styles, got %d: %v", len(styles), styles)
	}
	wantMats := []string{"tread", "structure", "railing", "accent"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			sc, _, stats, err := BuildStairs(StairsSpec{
				Type:  StairsTypeStraight,
				Style: style,
			})
			if err != nil {
				t.Fatalf("BuildStairs(style=%s): %v", style, err)
			}
			if !slices.Equal(stats.Materials, wantMats) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats)
			}
			parts := sc.Built.Drawables[0].Parts
			if style == StairsStyleMetal && parts[0].Material.Metallic < 0.7 {
				t.Errorf("metal tread metallic = %v, want >= 0.7", parts[0].Material.Metallic)
			}
			if style == StairsStyleSciFi {
				accent := parts[3].Material
				if accent.Emissive.Y <= 0.5 {
					t.Errorf("scifi accent expected emissive glow, got %+v", accent.Emissive)
				}
			}
		})
	}
}

func TestStairsGenRiserComplianceAndExactHeight(t *testing.T) {
	cases := []struct {
		stType     string
		height     float64
		stepHeight float64
	}{
		{StairsTypeStraight, 3.0, 0.18},
		{StairsTypeStraight, 4.25, 0.16},
		{StairsTypeLShaped, 3.2, 0.18},
		{StairsTypeUShaped, 3.6, 0.175},
		{StairsTypeSpiral, 3.5, 0.18},
	}

	for _, tc := range cases {
		_, _, stats, err := BuildStairs(StairsSpec{
			Type:       tc.stType,
			Height:     tc.height,
			StepHeight: tc.stepHeight,
			StepDepth:  0.28,
		})
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if stats.RiserHeight > tc.stepHeight+1e-9 {
			t.Errorf("%s h=%.2f target=%.3f: riserHeight=%.6f exceeds max step-height", tc.stType, tc.height, tc.stepHeight, stats.RiserHeight)
		}
		totalRise := float64(stats.StepCount) * stats.RiserHeight
		if math.Abs(totalRise-tc.height) > 1e-9 {
			t.Errorf("%s: stepCount(%d)*riserHeight(%.6f) = %.6f != %.6f", tc.stType, stats.StepCount, stats.RiserHeight, totalRise, tc.height)
		}
		if math.Abs(stats.ExitAnchor[1]-tc.height) > 1e-9 {
			t.Errorf("%s: exitAnchor Y = %.6f != %.6f", tc.stType, stats.ExitAnchor[1], tc.height)
		}
	}
}

func TestStairsGenTurnDirectionsAndSpiralTurns(t *testing.T) {
	// L-shaped left vs right mirror exit X.
	_, _, lRight, err := BuildStairs(StairsSpec{Type: StairsTypeLShaped, Turn: StairsTurnRight, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	_, _, lLeft, err := BuildStairs(StairsSpec{Type: StairsTypeLShaped, Turn: StairsTurnLeft, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	if lRight.ExitAnchor[0] >= 0 || lLeft.ExitAnchor[0] <= 0 {
		t.Errorf("expected L-shaped right X < 0 and left X > 0, got right=%v left=%v", lRight.ExitAnchor, lLeft.ExitAnchor)
	}
	if math.Abs(lRight.ExitAnchor[0]+lLeft.ExitAnchor[0]) > 1e-6 {
		t.Errorf("L-shaped left/right exit X not mirrored: right=%v left=%v", lRight.ExitAnchor, lLeft.ExitAnchor)
	}

	// U-shaped left vs right mirror exit X.
	_, _, uRight, err := BuildStairs(StairsSpec{Type: StairsTypeUShaped, Turn: StairsTurnRight, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	_, _, uLeft, err := BuildStairs(StairsSpec{Type: StairsTypeUShaped, Turn: StairsTurnLeft, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(uRight.ExitAnchor[0]+uLeft.ExitAnchor[0]) > 1e-6 || uRight.ExitAnchor[0] == 0 {
		t.Errorf("U-shaped left/right exit X not mirrored: right=%v left=%v", uRight.ExitAnchor, uLeft.ExitAnchor)
	}

	// Spiral 0.5 turns should exit opposite to entry (-X), 1.0 turns should exit above entry (+X).
	_, _, halfSpiral, err := BuildStairs(StairsSpec{Type: StairsTypeSpiral, Turns: 0.5, Radius: 1.6, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(halfSpiral.EntryAnchor[0]+halfSpiral.ExitAnchor[0]) > 1e-6 || math.Abs(halfSpiral.ExitAnchor[2]) > 1e-6 {
		t.Errorf("0.5-turn spiral exit should be opposite entry: entry=%v exit=%v", halfSpiral.EntryAnchor, halfSpiral.ExitAnchor)
	}
	_, _, fullSpiral, err := BuildStairs(StairsSpec{Type: StairsTypeSpiral, Turns: 1.0, Radius: 1.6, Height: 3.0})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(fullSpiral.EntryAnchor[0]-fullSpiral.ExitAnchor[0]) > 1e-6 || math.Abs(fullSpiral.ExitAnchor[2]) > 1e-6 {
		t.Errorf("1.0-turn spiral exit should align above entry: entry=%v exit=%v", fullSpiral.EntryAnchor, fullSpiral.ExitAnchor)
	}
}

func TestStairsGenRampSlopeLadderTiltAndRailings(t *testing.T) {
	// Ramp with explicit length reports exact slope angle.
	_, _, rampStats, err := BuildStairs(StairsSpec{Type: StairsTypeRamp, Height: 2.0, Length: 10.0})
	if err != nil {
		t.Fatal(err)
	}
	wantSlope := math.Atan2(2.0, 10.0) * 180.0 / math.Pi
	if math.Abs(rampStats.SlopeAngleDeg-wantSlope) > 1e-6 {
		t.Errorf("ramp slope = %.6f, want %.6f", rampStats.SlopeAngleDeg, wantSlope)
	}
	if math.Abs(rampStats.ExitAnchor[2]-10.0) > 1e-6 {
		t.Errorf("ramp exit Z = %.6f, want 10.0", rampStats.ExitAnchor[2])
	}

	// Ladder with 15 deg tilt.
	_, _, ladStats, err := BuildStairs(StairsSpec{Type: StairsTypeLadder, Height: 4.0, TiltDeg: 15.0})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(ladStats.SlopeAngleDeg-75.0) > 1e-6 {
		t.Errorf("ladder slope = %.6f, want 75.0", ladStats.SlopeAngleDeg)
	}
	wantZ := 4.0 * math.Tan(15.0*math.Pi/180.0)
	if math.Abs(ladStats.ExitAnchor[2]-wantZ) > 1e-6 {
		t.Errorf("ladder exit Z = %.6f, want %.6f", ladStats.ExitAnchor[2], wantZ)
	}

	// Railings=none omits railing material and lowers triangle count.
	_, _, withRails, err := BuildStairs(StairsSpec{Type: StairsTypeStraight, Railings: StairsRailingsBoth, TopLanding: 1.2, BottomLanding: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	_, _, noRails, err := BuildStairs(StairsSpec{Type: StairsTypeStraight, Railings: StairsRailingsNone, TopLanding: 1.2, BottomLanding: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(noRails.Materials, "railing") {
		t.Errorf("railings=none should not include railing material: %v", noRails.Materials)
	}
	if noRails.Triangles >= withRails.Triangles {
		t.Errorf("railings=none tris (%d) should be < railings=both (%d)", noRails.Triangles, withRails.Triangles)
	}
}

func TestStairsGenDeterminism(t *testing.T) {
	spec := StairsSpec{
		Type:          StairsTypeSpiral,
		Style:         StairsStyleSciFi,
		Height:        3.6,
		StepHeight:    0.18,
		Turns:         1.25,
		Radius:        1.8,
		Railings:      StairsRailingsBoth,
		RailingHeight: 1.05,
	}
	v1, c1, s1, err := BuildStairs(spec)
	if err != nil {
		t.Fatal(err)
	}
	v2, c2, s2, err := BuildStairs(spec)
	if err != nil {
		t.Fatal(err)
	}
	if s1.Vertices != s2.Vertices || s1.Triangles != s2.Triangles || s1.Bounds != s2.Bounds || s1.ExitAnchor != s2.ExitAnchor {
		t.Fatalf("non-deterministic stats: %+v vs %+v", s1, s2)
	}
	vb1, _, err := sceneexportglb.ExportGLB(v1.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	vb2, _, err := sceneexportglb.ExportGLB(v2.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(vb1, vb2) {
		t.Fatalf("visual GLB bytes not deterministic")
	}
	cb1, _, err := sceneexportglb.ExportGLB(c1.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	cb2, _, err := sceneexportglb.ExportGLB(c2.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cb1, cb2) {
		t.Fatalf("collision GLB bytes not deterministic")
	}
}

func TestStairsGenValidationErrors(t *testing.T) {
	badSpecs := []StairsSpec{
		{Type: "escalator"},
		{Style: "glass"},
		{Height: -1},
		{Width: 0.1},
		{StepHeight: 0.01},
		{StepDepth: 0.02},
		{Railings: "center"},
		{RailingHeight: 0.1},
		{Turn: "up"},
		{Turns: 10.0},
		{Radius: 0.2},
		{Type: StairsTypeRamp, Length: -2},
		{Type: StairsTypeLadder, TiltDeg: 45},
		{BottomLanding: -0.5},
		{TopLanding: -0.5},
	}
	for _, spec := range badSpecs {
		if _, _, _, err := BuildStairs(spec); err == nil {
			t.Errorf("expected error for invalid spec %+v", spec)
		}
	}
}

// TestStairsSteps holds -steps to the exact count on every type that has steps.
func TestStairsSteps(t *testing.T) {
	for _, stType := range StairsTypes() {
		_, _, stats, err := BuildStairs(StairsSpec{Type: stType, Steps: 9})
		if stType == StairsTypeRamp {
			if err == nil {
				t.Error("a ramp takes steps")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if stats.StepCount != 9 || math.Abs(stats.RiserHeight*9-stats.Height) > 1e-9 {
			t.Errorf("%s: %d steps of %v m, want 9 up to %v m", stType, stats.StepCount, stats.RiserHeight, stats.Height)
		}
	}
}

// TestStairsSupport holds a solid staircase to one closed body on the ground under its steps and floating treads to nothing but treads.
func TestStairsSupport(t *testing.T) {
	for _, stType := range []string{StairsTypeStraight, StairsTypeLShaped, StairsTypeUShaped, StairsTypeSpiral} {
		visual, _, stats, err := BuildStairs(StairsSpec{Type: stType, Support: StairsSupportSolid, Railings: StairsRailingsNone, TopLanding: 1})
		if err != nil {
			t.Fatal(err)
		}
		if stats.Support != StairsSupportSolid || math.Abs(stats.Bounds.Min[1]) > 1e-6 {
			t.Errorf("solid %s: support %q from y %v, want solid from 0", stType, stats.Support, stats.Bounds.Min[1])
		}
		for _, p := range visual.Built.Drawables[0].Parts {
			if p.Material.Name != "structure" {
				continue
			}
			// Every edge of a closed surface is shared by two triangles that run along it in opposite directions.
			edges := map[[6]int]int{}
			um := func(v float32) int { return int(math.Round(float64(v) * 1e6)) } // the seam of the newel column meets within rounding, which differs by processor
			for i := 0; i < len(p.Mesh.Indices); i += 3 {
				for k := range 3 {
					a, b := p.Mesh.Positions[p.Mesh.Indices[i+k]], p.Mesh.Positions[p.Mesh.Indices[i+(k+1)%3]]
					edges[[6]int{um(a.X), um(a.Y), um(a.Z), um(b.X), um(b.Y), um(b.Z)}]++
					edges[[6]int{um(b.X), um(b.Y), um(b.Z), um(a.X), um(a.Y), um(a.Z)}]--
				}
			}
			open := 0
			for _, n := range edges {
				if n != 0 {
					open++
				}
			}
			if open > 0 {
				t.Errorf("solid %s: %d open edges", stType, open)
			}
		}
	}
	visual, _, _, err := BuildStairs(StairsSpec{Support: StairsSupportNone, Railings: StairsRailingsNone})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range visual.Built.Drawables[0].Parts {
		if p.Material.Name == "structure" {
			t.Error("floating treads have a structure")
		}
	}
	for _, bad := range []StairsSpec{{Support: "air"}, {Type: StairsTypeRamp, Support: StairsSupportSolid}, {Type: StairsTypeLadder, Support: StairsSupportNone}, {Type: StairsTypeSpiral, Turns: 1.5, Support: StairsSupportSolid}, {Steps: 129}, {Type: StairsTypeSpiral, Steps: 3}, {Type: "l-turn"}, {BaseColor: "red"}} {
		if _, _, _, err := BuildStairs(bad); err == nil {
			t.Errorf("%+v is accepted", bad)
		}
	}
}

// TestStairsColors holds the base color to the treads and structure and the rail color to the railings.
func TestStairsColors(t *testing.T) {
	visual, _, _, err := BuildStairs(StairsSpec{BaseColor: "#ff0000", RailColor: "#0000ff"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range visual.Built.Drawables[0].Parts {
		c := p.Material.BaseColor
		switch p.Material.Name {
		case "tread", "structure":
			if c.X != 1 || c.Z != 0 {
				t.Errorf("%s is %v, want red", p.Material.Name, c)
			}
		case "railing":
			if c.X != 0 || c.Z != 1 {
				t.Errorf("the railing is %v, want blue", c)
			}
		}
	}
}
