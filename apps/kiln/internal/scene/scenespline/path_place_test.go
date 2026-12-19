package scenespline

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildPathPlacementStraightExactArcLength(t *testing.T) {
	res, err := BuildPathPlacement(PathPlaceSpec{
		Asset:   "streetlamp.glb",
		Points:  [][3]float64{{0, 0, 0}, {12, 0, 0}},
		Spacing: 4.0,
	}, nil)
	if err != nil {
		t.Fatalf("BuildPathPlacement failed: %v", err)
	}
	if got := len(res.Manifest.Instances); got != 4 {
		t.Fatalf("expected 4 instances on 12m line at 4m spacing, got %d", got)
	}
	if math.Abs(res.Manifest.ArcLength-12.0) > 1e-3 {
		t.Fatalf("expected arc length 12.0, got %v", res.Manifest.ArcLength)
	}

	for i, inst := range res.Manifest.Instances {
		wantS := float64(i) * 4.0
		if math.Abs(inst.ArcLength-wantS) > 1e-3 {
			t.Errorf("instance %d arcLength=%v, want %v", i, inst.ArcLength, wantS)
		}
		if math.Abs(inst.Position[0]-wantS) > 1e-3 || math.Abs(inst.Position[1]) > 1e-3 || math.Abs(inst.Position[2]) > 1e-3 {
			t.Errorf("instance %d pos=%v, want [%v, 0, 0]", i, inst.Position, wantS)
		}
		// Tangent is +X => yaw should be +90 deg so local +Z rotates onto +X.
		if math.Abs(inst.RotationDeg[1]-90.0) > 1e-2 {
			t.Errorf("instance %d yaw=%v, want 90", i, inst.RotationDeg[1])
		}
		if inst.Side != PathSideCenter {
			t.Errorf("instance %d side=%q, want center", i, inst.Side)
		}
	}

	if err := sceneformat.Validate(res.SceneDoc); err != nil {
		t.Fatalf("sceneformat.Validate failed: %v", err)
	}
	parsed, err := sceneformat.ParseWith(res.SceneYAML, sceneformat.ParseOptions{File: "path.scene.yaml"})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith failed: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("parsed sceneformat.Validate failed: %v", err)
	}
}

func TestBuildPathPlacementCurvedExactArcLength(t *testing.T) {
	curvedPts := [][3]float64{
		{0, 0, 0},
		{5, 0.5, 4},
		{10, 1.0, 0},
		{15, 0.2, -5},
	}

	// Count mode on open curved spline: exact equal arc-length intervals.
	resCount, err := BuildPathPlacement(PathPlaceSpec{
		Asset:  "bollard.glb",
		Points: curvedPts,
		Count:  6,
	}, nil)
	if err != nil {
		t.Fatalf("BuildPathPlacement(count) failed: %v", err)
	}
	if len(resCount.Manifest.Instances) != 6 {
		t.Fatalf("expected 6 instances, got %d", len(resCount.Manifest.Instances))
	}
	wantStep := resCount.Manifest.ArcLength / 5.0
	for i := 1; i < len(resCount.Manifest.Instances); i++ {
		delta := resCount.Manifest.Instances[i].ArcLength - resCount.Manifest.Instances[i-1].ArcLength
		if math.Abs(delta-wantStep) > 1e-3 {
			t.Errorf("curved count step %d->%d = %v, want %v", i-1, i, delta, wantStep)
		}
	}
	if math.Abs(resCount.Manifest.Instances[5].ArcLength-resCount.Manifest.ArcLength) > 1e-3 {
		t.Errorf("last instance arcLength=%v, want total %v", resCount.Manifest.Instances[5].ArcLength, resCount.Manifest.ArcLength)
	}

	// Spacing mode on curved spline: exact 3.5m arc-length deltas.
	resSpace, err := BuildPathPlacement(PathPlaceSpec{
		Asset:   "bollard.glb",
		Points:  curvedPts,
		Spacing: 3.5,
	}, nil)
	if err != nil {
		t.Fatalf("BuildPathPlacement(spacing) failed: %v", err)
	}
	if len(resSpace.Manifest.Instances) < 4 {
		t.Fatalf("expected at least 4 instances, got %d", len(resSpace.Manifest.Instances))
	}
	for i := 1; i < len(resSpace.Manifest.Instances); i++ {
		delta := resSpace.Manifest.Instances[i].ArcLength - resSpace.Manifest.Instances[i-1].ArcLength
		if math.Abs(delta-3.5) > 1e-3 {
			t.Errorf("curved spacing step %d->%d = %v, want 3.5", i-1, i, delta)
		}
	}
}

func TestBuildPathPlacementClosedLoop(t *testing.T) {
	loopPts := [][3]float64{
		{0, 0, 0},
		{10, 0, 0},
		{10, 0, 10},
		{0, 0, 10},
	}
	res, err := BuildPathPlacement(PathPlaceSpec{
		Asset:  "torch.glb",
		Points: loopPts,
		Closed: true,
		Count:  8,
	}, nil)
	if err != nil {
		t.Fatalf("BuildPathPlacement(closed) failed: %v", err)
	}
	if len(res.Manifest.Instances) != 8 {
		t.Fatalf("expected 8 instances around closed loop, got %d", len(res.Manifest.Instances))
	}
	step := res.Manifest.ArcLength / 8.0
	for i, inst := range res.Manifest.Instances {
		wantS := float64(i) * step
		if math.Abs(inst.ArcLength-wantS) > 1e-3 {
			t.Errorf("loop instance %d arcLength=%v, want %v", i, inst.ArcLength, wantS)
		}
	}
	// Ensure first and last instances do not overlap at seam.
	first := res.Manifest.Instances[0].Position
	last := res.Manifest.Instances[7].Position
	if scenecore1.CVecDist(first, last) < step*0.5 {
		t.Errorf("closed loop seam instances too close: dist=%v, step=%v", scenecore1.CVecDist(first, last), step)
	}
}

func TestBuildPathPlacementSidesAndFaceInward(t *testing.T) {
	// Straight line along +X from (0,0,0) to (8,0,0) with spacing 4m -> 3 stations (x=0, 4, 8).
	// Under right-handed +Y up: right = cross(+X, +Y) = +Z, left = -Z.
	pts := [][3]float64{{0, 0, 0}, {8, 0, 0}}

	// Left side with default side-offset (2.5m).
	leftRes, err := BuildPathPlacement(PathPlaceSpec{
		Asset:   "lamp.glb",
		Points:  pts,
		Spacing: 4.0,
		Side:    PathSideLeft,
	}, nil)
	if err != nil {
		t.Fatalf("left side failed: %v", err)
	}
	if len(leftRes.Manifest.Instances) != 3 {
		t.Fatalf("expected 3 left instances, got %d", len(leftRes.Manifest.Instances))
	}
	for i, inst := range leftRes.Manifest.Instances {
		if inst.Side != PathSideLeft {
			t.Errorf("left[%d] side=%q", i, inst.Side)
		}
		if math.Abs(inst.Position[2]-(-DefaultPathPlaceSideOffset)) > 1e-3 {
			t.Errorf("left[%d] z=%v, want %v", i, inst.Position[2], -DefaultPathPlaceSideOffset)
		}
	}

	// Right side with custom side-offset (3.0m).
	rightRes, err := BuildPathPlacement(PathPlaceSpec{
		Asset:         "lamp.glb",
		Points:        pts,
		Spacing:       4.0,
		Side:          PathSideRight,
		SideOffset:    3.0,
		SideOffsetSet: true,
	}, nil)
	if err != nil {
		t.Fatalf("right side failed: %v", err)
	}
	for i, inst := range rightRes.Manifest.Instances {
		if inst.Side != PathSideRight {
			t.Errorf("right[%d] side=%q", i, inst.Side)
		}
		if math.Abs(inst.Position[2]-3.0) > 1e-3 {
			t.Errorf("right[%d] z=%v, want 3.0", i, inst.Position[2])
		}
	}

	// Both sides with -face-inward: paired left & right at each station with opposite yaws (180 deg apart).
	bothRes, err := BuildPathPlacement(PathPlaceSpec{
		Asset:         "lamp.glb",
		Points:        pts,
		Spacing:       4.0,
		Side:          PathSideBoth,
		SideOffset:    2.0,
		SideOffsetSet: true,
		FaceInward:    true,
	}, nil)
	if err != nil {
		t.Fatalf("both sides failed: %v", err)
	}
	if len(bothRes.Manifest.Instances) != 6 {
		t.Fatalf("expected 6 paired instances, got %d", len(bothRes.Manifest.Instances))
	}
	for s := range 3 {
		lInst := bothRes.Manifest.Instances[s*2]
		rInst := bothRes.Manifest.Instances[s*2+1]
		if lInst.Side != PathSideLeft || rInst.Side != PathSideRight {
			t.Fatalf("station %d sides = (%q, %q), want (left, right)", s, lInst.Side, rInst.Side)
		}
		if math.Abs(lInst.Position[2]-(-2.0)) > 1e-3 || math.Abs(rInst.Position[2]-2.0) > 1e-3 {
			t.Errorf("station %d z=(%v, %v), want (-2, 2)", s, lInst.Position[2], rInst.Position[2])
		}
		// Left at z=-2 facing inward (+Z) => yaw = 0 deg.
		// Right at z=+2 facing inward (-Z) => yaw = 180 deg.
		if math.Abs(lInst.RotationDeg[1]-0.0) > 1e-2 {
			t.Errorf("station %d left inward yaw=%v, want 0", s, lInst.RotationDeg[1])
		}
		if math.Abs(math.Abs(rInst.RotationDeg[1])-180.0) > 1e-2 {
			t.Errorf("station %d right inward yaw=%v, want +/-180", s, rInst.RotationDeg[1])
		}
		diff := math.Abs(wrapPathAngleDeg(rInst.RotationDeg[1] - lInst.RotationDeg[1]))
		if math.Abs(diff-180.0) > 1e-2 {
			t.Errorf("station %d opposite yaw diff=%v, want 180", s, diff)
		}
	}

	// Alternate sides: left, right, left.
	altRes, err := BuildPathPlacement(PathPlaceSpec{
		Asset:         "lamp.glb",
		Points:        pts,
		Spacing:       4.0,
		Side:          PathSideAlternate,
		SideOffset:    2.0,
		SideOffsetSet: true,
	}, nil)
	if err != nil {
		t.Fatalf("alternate sides failed: %v", err)
	}
	wantSides := []string{PathSideLeft, PathSideRight, PathSideLeft}
	if len(altRes.Manifest.Instances) != len(wantSides) {
		t.Fatalf("expected %d alternate instances, got %d", len(wantSides), len(altRes.Manifest.Instances))
	}
	for i, want := range wantSides {
		if altRes.Manifest.Instances[i].Side != want {
			t.Errorf("alternate[%d] side=%q, want %q", i, altRes.Manifest.Instances[i].Side, want)
		}
	}
}

func TestBuildPathPlacementPreservesBaseSceneAndDeterminism(t *testing.T) {
	fov := float32(55)
	base := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Existing Level",
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "main_cam",
						X:    0,
						Y:    5,
						PosZ: 12,
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Current: true,
						},
					},
					{
						ID:    "lamp_001",
						Model: "existing_lamp.glb",
					},
				},
			},
		},
	}

	spec := PathPlaceSpec{
		Asset:        "lamp.glb",
		Points:       [][3]float64{{0, 0, 0}, {5, 0, 3}, {10, 0, 0}},
		Count:        4,
		Side:         PathSideAlternate,
		FaceInward:   true,
		YawOffsetDeg: 15,
		YawJitterDeg: 10,
		ScaleMin:     0.85,
		ScaleMax:     1.15,
		PosJitter:    0.25,
		Seed:         42,
	}

	res1, err := BuildPathPlacement(spec, base)
	if err != nil {
		t.Fatalf("BuildPathPlacement(base) failed: %v", err)
	}
	if err := sceneformat.Validate(res1.SceneDoc); err != nil {
		t.Fatalf("merged sceneformat.Validate failed: %v", err)
	}
	objs := res1.SceneDoc.Layers[0].Objects
	if len(objs) != 2+4 {
		t.Fatalf("expected 6 objects (2 existing + 4 placed), got %d", len(objs))
	}
	if objs[0].ID != "main_cam" || objs[1].ID != "lamp_001" || objs[1].Model != "existing_lamp.glb" {
		t.Fatalf("existing objects were modified: %+v, %+v", objs[0], objs[1])
	}
	// First placed ID must skip existing lamp_001 and start at lamp_002.
	if objs[2].ID != "lamp_002" {
		t.Errorf("expected collision-free ID lamp_002, got %q", objs[2].ID)
	}

	// Verify determinism on fresh runs with the same seed.
	a, err := BuildPathPlacement(spec, nil)
	if err != nil {
		t.Fatalf("run A failed: %v", err)
	}
	b, err := BuildPathPlacement(spec, nil)
	if err != nil {
		t.Fatalf("run B failed: %v", err)
	}
	if !bytes.Equal(a.SceneYAML, b.SceneYAML) {
		t.Fatalf("same-seed runs produced different YAML")
	}

	// Verify scale bounds.
	for i, inst := range a.Manifest.Instances {
		if inst.Scale[0] < 0.85-1e-4 || inst.Scale[0] > 1.15+1e-4 {
			t.Errorf("instance %d scale=%v out of [0.85, 1.15]", i, inst.Scale[0])
		}
	}
}

func TestBuildPathPlacementValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec PathPlaceSpec
	}{
		{
			name: "empty asset",
			spec: PathPlaceSpec{Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}},
		},
		{
			name: "too few points open",
			spec: PathPlaceSpec{Asset: "a.glb", Points: [][3]float64{{0, 0, 0}}},
		},
		{
			name: "too few points closed",
			spec: PathPlaceSpec{Asset: "a.glb", Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}, Closed: true},
		},
		{
			name: "invalid side",
			spec: PathPlaceSpec{Asset: "a.glb", Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}, Side: "diagonal"},
		},
		{
			name: "spacing and count together",
			spec: PathPlaceSpec{Asset: "a.glb", Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}, Spacing: 2, Count: 3},
		},
		{
			name: "bad scale range",
			spec: PathPlaceSpec{Asset: "a.glb", Points: [][3]float64{{0, 0, 0}, {5, 0, 0}}, ScaleMin: 1.5, ScaleMax: 1.0},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildPathPlacement(tc.spec, nil); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
