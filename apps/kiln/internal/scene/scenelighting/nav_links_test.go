package scenelighting

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

// navTestBoxTris returns 12 outward-facing world-space triangles for an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func navTestBoxTris(x0, y0, z0, x1, y1, z1 float64) [][3][3]float64 {
	v000 := [3]float64{x0, y0, z0}
	v100 := [3]float64{x1, y0, z0}
	v110 := [3]float64{x1, y1, z0}
	v010 := [3]float64{x0, y1, z0}
	v001 := [3]float64{x0, y0, z1}
	v101 := [3]float64{x1, y0, z1}
	v111 := [3]float64{x1, y1, z1}
	v011 := [3]float64{x0, y1, z1}
	return [][3][3]float64{
		// +Y (top, CCW from +Y)
		{v010, v011, v111}, {v010, v111, v110},
		// -Y (bottom)
		{v000, v100, v101}, {v000, v101, v001},
		// +X
		{v100, v110, v111}, {v100, v111, v101},
		// -X
		{v000, v001, v011}, {v000, v011, v010},
		// +Z
		{v001, v101, v111}, {v001, v111, v011},
		// -Z
		{v000, v010, v110}, {v000, v110, v100},
	}
}

func TestNavLinksJumpGapAndDeduplication(t *testing.T) {
	// Two 3m x 4m platforms at y=0 separated by a 2.0m chasm along X ([0,3] and [5,8]).
	var tris [][3][3]float64
	tris = append(tris, navTestBoxTris(0, -0.5, 0, 3, 0, 4)...)
	tris = append(tris, navTestBoxTris(5, -0.5, 0, 8, 0, 4)...)

	set, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles: %v", err)
	}
	if set.Stats.JumpGap == 0 {
		t.Fatalf("expected jump-gap links across 2m chasm, got stats=%+v", set.Stats)
	}
	if set.Stats.Regions != 2 {
		t.Fatalf("Regions = %d, want 2", set.Stats.Regions)
	}

	// Verify properties of jump-gap links and min-spacing deduplication (4m width at 1.5m spacing -> <= 3 links).
	if set.Stats.JumpGap > 3 {
		t.Fatalf("expected min-spacing deduplication to keep <= 3 parallel jump-gap links across 4m width, got %d", set.Stats.JumpGap)
	}
	for _, l := range set.Links {
		if l.Type != NavLinkJumpGap {
			continue
		}
		if !l.Bidirectional {
			t.Errorf("jump-gap link %d should be bidirectional", l.ID)
		}
		if l.HorizontalDist < 1.5 || l.HorizontalDist > DefaultNavLinkMaxJumpDist+1e-6 {
			t.Errorf("jump-gap HorizontalDist = %.3f out of range", l.HorizontalDist)
		}
		if math.Abs(l.VerticalDelta) > 1e-4 {
			t.Errorf("jump-gap VerticalDelta = %.3f, want 0", l.VerticalDelta)
		}
		if l.ArcApex[1] <= 0.3 {
			t.Errorf("jump-gap ArcApex.Y = %.3f, expected > 0.3", l.ArcApex[1])
		}
		if l.CostMultiplier <= 1.0 {
			t.Errorf("jump-gap CostMultiplier = %.3f, expected > 1.0", l.CostMultiplier)
		}
	}
}

func TestNavLinksJumpGapBlockedByObstacle(t *testing.T) {
	// Same two platforms at y=0 ([0,3] and [5,8]), but with a solid barrier spanning y=[0, 3.0] right in the middle of the gap.
	var tris [][3][3]float64
	tris = append(tris, navTestBoxTris(0, -0.5, 0, 3, 0, 4)...)
	tris = append(tris, navTestBoxTris(5, -0.5, 0, 8, 0, 4)...)
	// Floating obstacle blocking the jump arc at x=[3.8, 4.2], y=[0.6, 3.0], z=[-0.5, 4.5].
	tris = append(tris, navTestBoxTris(3.8, 0.6, -0.5, 4.2, 3.0, 4.5)...)

	set, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles: %v", err)
	}
	if set.Stats.JumpGap != 0 {
		t.Fatalf("expected 0 jump-gap links when obstacle blocks jump arc, got %d: %+v", set.Stats.JumpGap, set.Links)
	}
}

func TestNavLinksDropDownAndClimbUp(t *testing.T) {
	// Lower floor [0,6]x[0,3] at y=0 and elevated ledge [0,2]x[0,3] at y=1.8 (within MaxClimb=2.5 and MaxDrop=4.0).
	var tris [][3][3]float64
	tris = append(tris, navTestBoxTris(0, -0.5, 0, 6, 0, 3)...)
	tris = append(tris, navTestBoxTris(0, 0, 0, 2, 1.8, 3)...)

	set, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles: %v", err)
	}
	if set.Stats.DropDown == 0 {
		t.Fatalf("expected drop-down links from y=1.8 ledge to y=0 floor, got stats=%+v", set.Stats)
	}
	if set.Stats.ClimbUp == 0 {
		t.Fatalf("expected climb-up links from y=0 floor to y=1.8 ledge, got stats=%+v", set.Stats)
	}

	for _, l := range set.Links {
		switch l.Type {
		case NavLinkDropDown:
			if l.Bidirectional {
				t.Errorf("drop-down link %d must be one-way", l.ID)
			}
			if l.VerticalDelta >= -1.0 {
				t.Errorf("drop-down VerticalDelta = %.3f, expected around -1.8", l.VerticalDelta)
			}
			if l.Start[1] <= l.End[1] {
				t.Errorf("drop-down start Y (%.2f) should be > end Y (%.2f)", l.Start[1], l.End[1])
			}
		case NavLinkClimbUp:
			if l.Bidirectional {
				t.Errorf("climb-up link %d must be one-way", l.ID)
			}
			if l.VerticalDelta <= 1.0 {
				t.Errorf("climb-up VerticalDelta = %.3f, expected around +1.8", l.VerticalDelta)
			}
			if l.End[1] <= l.Start[1] {
				t.Errorf("climb-up end Y (%.2f) should be > start Y (%.2f)", l.End[1], l.Start[1])
			}
		}
	}

	// Raise ledge to y=3.2 (> MaxClimb=2.5, <= MaxDrop=4.0): drop-down should exist, climb-up should not.
	var tallTris [][3][3]float64
	tallTris = append(tallTris, navTestBoxTris(0, -0.5, 0, 6, 0, 3)...)
	tallTris = append(tallTris, navTestBoxTris(0, 0, 0, 2, 3.2, 3)...)
	tallSet, err := BuildNavLinksTriangles(tallTris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles (tall): %v", err)
	}
	if tallSet.Stats.DropDown == 0 {
		t.Fatalf("expected drop-down from y=3.2 ledge, got stats=%+v", tallSet.Stats)
	}
	if tallSet.Stats.ClimbUp != 0 {
		t.Fatalf("expected 0 climb-up links for y=3.2 ledge (> MaxClimb=2.5), got %d", tallSet.Stats.ClimbUp)
	}
}

func TestNavLinksVaultBarrier(t *testing.T) {
	// Continuous floor [0,6]x[0,3] at y=0 divided by a waist-high wall at x=[2.85, 3.15], y=[0, 0.9], z=[0,3].
	var tris [][3][3]float64
	tris = append(tris, navTestBoxTris(0, -0.5, 0, 6, 0, 3)...)
	tris = append(tris, navTestBoxTris(2.85, 0, 0, 3.15, 0.9, 3)...)

	set, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles: %v", err)
	}
	if set.Stats.Vault == 0 {
		t.Fatalf("expected vault links over 0.9m waist-high wall, got stats=%+v", set.Stats)
	}
	for _, l := range set.Links {
		if l.Type != NavLinkVault {
			continue
		}
		if !l.Bidirectional {
			t.Errorf("vault link %d should be bidirectional", l.ID)
		}
		if l.ArcApex[1] <= 0.9 {
			t.Errorf("vault ArcApex.Y = %.3f, expected > barrier height 0.9", l.ArcApex[1])
		}
	}

	// Tall wall (2.2m) should NOT generate vault links.
	var tallWallTris [][3][3]float64
	tallWallTris = append(tallWallTris, navTestBoxTris(0, -0.5, 0, 6, 0, 3)...)
	tallWallTris = append(tallWallTris, navTestBoxTris(2.85, 0, 0, 3.15, 2.2, 3)...)
	tallSet, err := BuildNavLinksTriangles(tallWallTris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("BuildNavLinksTriangles (tall wall): %v", err)
	}
	if tallSet.Stats.Vault != 0 {
		t.Fatalf("expected 0 vault links over 2.2m wall, got %d", tallSet.Stats.Vault)
	}
}

func TestNavLinksDebugGLBAndDeterminism(t *testing.T) {
	// Combined arena with jump-gap, drop-down + climb-up, and vault barrier.
	var tris [][3][3]float64
	// Floor A [0,6]x[0,4] at y=0 with waist-high wall at x=[2.85, 3.15]
	tris = append(tris, navTestBoxTris(0, -0.5, 0, 6, 0, 4)...)
	tris = append(tris, navTestBoxTris(2.85, 0, 0, 3.15, 0.9, 4)...)
	// Elevated ledge [0,1.5]x[0,4] at y=1.5
	tris = append(tris, navTestBoxTris(0, 0, 0, 1.5, 1.5, 4)...)
	// Separated platform B [8,11]x[0,4] at y=0 across 2m gap
	tris = append(tris, navTestBoxTris(8, -0.5, 0, 11, 0, 4)...)

	set1, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	set2, err := BuildNavLinksTriangles(tris, DefaultNavLinkOptions())
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if set1.Stats.JumpGap == 0 || set1.Stats.DropDown == 0 || set1.Stats.Vault == 0 || set1.Stats.ClimbUp == 0 {
		t.Fatalf("expected all 4 link types in combined arena, got stats=%+v", set1.Stats)
	}

	b1, err := json.Marshal(set1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := json.Marshal(set2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic NavLinkSet JSON across identical runs")
	}

	glb1, err := EncodeNavLinksDebugGLB(set1)
	if err != nil {
		t.Fatalf("EncodeNavLinksDebugGLB 1: %v", err)
	}
	glb2, err := EncodeNavLinksDebugGLB(set2)
	if err != nil {
		t.Fatalf("EncodeNavLinksDebugGLB 2: %v", err)
	}
	if len(glb1) < 12 || string(glb1[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(glb1))
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic debug GLB output across identical runs")
	}
}
