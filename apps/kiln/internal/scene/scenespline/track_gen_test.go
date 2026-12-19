package scenespline

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func TestBuildTrackAllLayouts(t *testing.T) {
	customPts := [][3]float64{
		{0, 0, -40},
		{45, 2, -25},
		{50, 4, 25},
		{0, 1, 45},
		{-45, 0, 20},
		{-45, 0, -25},
	}

	for _, layout := range TrackLayouts() {
		t.Run(layout, func(t *testing.T) {
			spec := TrackSpec{
				Layout:  layout,
				Theme:   TrackThemeAsphalt,
				Samples: 144,
				Seed:    7,
			}
			if layout == TrackLayoutCustom {
				spec.Points = customPts
			}

			res, err := BuildTrack(spec)
			if err != nil {
				t.Fatalf("BuildTrack(%s) failed: %v", layout, err)
			}
			if res.Scene == nil || res.Scene.Built == nil {
				t.Fatalf("BuildTrack(%s) returned nil scene", layout)
			}
			if res.Stats.Vertices == 0 || res.Stats.Triangles == 0 {
				t.Fatalf("BuildTrack(%s) produced empty geometry: %+v", layout, res.Stats)
			}
			if !res.Stats.HasTangents {
				t.Fatalf("BuildTrack(%s) missing tangents", layout)
			}
			if res.Stats.LapLength < 80 {
				t.Fatalf("BuildTrack(%s) lap length too small: %v", layout, res.Stats.LapLength)
			}
			if res.Stats.KerbSegments == 0 {
				t.Fatalf("BuildTrack(%s) expected corner kerbs, got 0", layout)
			}
			if res.Stats.CheckpointCount < 4 {
				t.Fatalf("BuildTrack(%s) expected >= 4 checkpoints, got %d", layout, res.Stats.CheckpointCount)
			}

			// Verify every vertex position/normal/UV/tangent is finite and triangle winding matches normals.
			for _, dr := range res.Scene.Built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("part %s has invalid mesh counts: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("part %s vertex %d non-finite: %+v", part.Material.Name, i, p)
						}
					}
					for tIdx := 0; tIdx < len(m.Indices); tIdx += 3 {
						i0, i1, i2 := m.Indices[tIdx], m.Indices[tIdx+1], m.Indices[tIdx+2]
						p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
						e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
						e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
						fn := scenescatter.SVecCross(e1, e2)
						if scenescatter.SVecLen(fn) < 1e-10 {
							continue
						}
						fn = scenescatter.CVecNormalize(fn)
						vn := [3]float64{
							float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
							float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
							float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
						}
						if scenescatter.SVecLen(vn) > 1e-9 && scenescatter.CVecDot(fn, scenescatter.CVecNormalize(vn)) < -0.1 {
							t.Fatalf("part %s triangle %d has inverted winding (dot=%.3f)", part.Material.Name, tIdx/3, scenescatter.CVecDot(fn, scenescatter.CVecNormalize(vn)))
						}
					}
				}
			}
		})
	}
}

func TestBuildTrackFigure8BridgeClearance(t *testing.T) {
	res, err := BuildTrack(TrackSpec{
		Layout:  TrackLayoutFigure8,
		Theme:   TrackThemeAsphalt,
		Scale:   1.0,
		Samples: 200,
	})
	if err != nil {
		t.Fatalf("BuildTrack(figure8) failed: %v", err)
	}

	// Find the two distinct passes nearest to the crossing origin (0, *, 0) in XZ.
	wps := res.Waypoints.Waypoints
	var nearOrigin []TrackWaypoint
	for _, wp := range wps {
		if math.Hypot(wp.Position[0], wp.Position[2]) < 8.0 {
			nearOrigin = append(nearOrigin, wp)
		}
	}
	if len(nearOrigin) < 2 {
		t.Fatalf("expected two passes near (0,*,0), found %d waypoints", len(nearOrigin))
	}

	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, wp := range nearOrigin {
		minY = min(minY, wp.Position[1])
		maxY = max(maxY, wp.Position[1])
	}
	clearance := maxY - minY
	if clearance < 6.0 {
		t.Fatalf("figure8 overpass vertical clearance too small: %.2f m (minY=%.2f, maxY=%.2f)", clearance, minY, maxY)
	}
}

func TestBuildTrackAllThemes(t *testing.T) {
	wantMat := map[string]string{
		TrackThemeAsphalt:    "armco_steel",
		TrackThemeDirt:       "wood_rail",
		TrackThemeFuturistic: "neon_rail_cyan",
	}

	for _, theme := range TrackThemes() {
		t.Run(theme, func(t *testing.T) {
			res, err := BuildTrack(TrackSpec{
				Layout:  TrackLayoutGP,
				Theme:   theme,
				Samples: 120,
				Seed:    3,
			})
			if err != nil {
				t.Fatalf("BuildTrack(%s) failed: %v", theme, err)
			}
			if !slices.Contains(res.Stats.Materials, wantMat[theme]) {
				t.Errorf("theme %s missing expected material %q; got %v", theme, wantMat[theme], res.Stats.Materials)
			}

			if theme == TrackThemeFuturistic {
				foundEmissive := false
				for _, dr := range res.Scene.Built.Drawables {
					for _, part := range dr.Parts {
						em := part.Material.Emissive
						if em.X > 0.5 || em.Y > 0.5 || em.Z > 0.5 {
							foundEmissive = true
						}
					}
				}
				if !foundEmissive {
					t.Errorf("futuristic theme expected emissive neon materials, found none")
				}
			}
			if theme == TrackThemeDirt {
				if !slices.Contains(res.Stats.Materials, "tire_stack") {
					t.Errorf("dirt theme expected tire_stack material on corners; got %v", res.Stats.Materials)
				}
			}
		})
	}
}

func TestBuildTrackBankingAccuracy(t *testing.T) {
	// Zero banking should keep surface normals vertical on a flat oval.
	flat, err := BuildTrack(TrackSpec{
		Layout:  TrackLayoutOval,
		BankDeg: 0,
		BankSet: true,
		Samples: 120,
	})
	if err != nil {
		t.Fatalf("BuildTrack(bank=0) failed: %v", err)
	}
	if flat.Stats.MaxBankDeg != 0 {
		t.Fatalf("expected MaxBankDeg=0, got %v", flat.Stats.MaxBankDeg)
	}
	for i, wp := range flat.Waypoints.Waypoints {
		if math.Abs(wp.BankDeg) > 1e-6 || math.Abs(wp.Up[1]-1.0) > 1e-4 {
			t.Fatalf("waypoint %d expected flat bank=0 up.y=1, got bank=%v up=%v", i, wp.BankDeg, wp.Up)
		}
	}

	// Explicit 18-degree banking on oval should hit ~18 deg at peak corner curvature and lean inward.
	banked, err := BuildTrack(TrackSpec{
		Layout:  TrackLayoutOval,
		BankDeg: 18.0,
		BankSet: true,
		Samples: 160,
	})
	if err != nil {
		t.Fatalf("BuildTrack(bank=18) failed: %v", err)
	}
	if math.Abs(banked.Stats.MaxBankDeg-18.0) > 0.25 {
		t.Fatalf("expected MaxBankDeg ~= 18.0, got %.4f", banked.Stats.MaxBankDeg)
	}
	// Verify up vector tilts by BankDeg relative to world +Y on a flat banked oval.
	checkedCorner := false
	for _, wp := range banked.Waypoints.Waypoints {
		if math.Abs(wp.BankDeg) < 10.0 {
			continue
		}
		checkedCorner = true
		tiltDeg := math.Acos(scenescatter.ClampFloat(wp.Up[1], -1, 1)) * 180.0 / math.Pi
		if math.Abs(tiltDeg-math.Abs(wp.BankDeg)) > 0.5 {
			t.Fatalf("waypoint %d tilt %.2f deg does not match BankDeg %.2f deg", wp.Index, tiltDeg, wp.BankDeg)
		}
	}
	if !checkedCorner {
		t.Fatal("expected at least one corner waypoint with |BankDeg| >= 10 deg")
	}
}

func TestBuildTrackWaypointsContinuityAndLapLength(t *testing.T) {
	res, err := BuildTrack(TrackSpec{
		Layout:  TrackLayoutRally,
		Theme:   TrackThemeDirt,
		Width:   10.5,
		Samples: 180,
	})
	if err != nil {
		t.Fatalf("BuildTrack(rally) failed: %v", err)
	}

	wf := res.Waypoints
	if !wf.Closed || len(wf.Waypoints) != 180 {
		t.Fatalf("unexpected waypoints header: closed=%v count=%d", wf.Closed, len(wf.Waypoints))
	}
	if !wf.Waypoints[0].IsCheckpoint || wf.Waypoints[0].S != 0 {
		t.Fatalf("waypoint 0 should be start/finish checkpoint at s=0: %+v", wf.Waypoints[0])
	}

	totalPolyLen := 0.0
	minSpeed, maxSpeed := 1.0, 0.0
	for i, wp := range wf.Waypoints {
		if wp.Index != i {
			t.Fatalf("waypoint %d index mismatch: %d", i, wp.Index)
		}
		if i > 0 && wp.S <= wf.Waypoints[i-1].S {
			t.Fatalf("non-monotonic S at %d: %v <= %v", i, wp.S, wf.Waypoints[i-1].S)
		}
		if math.Abs(wp.Width-10.5) > 1e-6 {
			t.Fatalf("waypoint %d width mismatch: %v", i, wp.Width)
		}
		if wp.SuggestedSpeedFraction < 0.25-1e-6 || wp.SuggestedSpeedFraction > 1.0+1e-6 {
			t.Fatalf("waypoint %d speed fraction out of [0.25, 1.0]: %v", i, wp.SuggestedSpeedFraction)
		}
		minSpeed = min(minSpeed, wp.SuggestedSpeedFraction)
		maxSpeed = max(maxSpeed, wp.SuggestedSpeedFraction)

		// Check orthonormality of (Tangent, Right, Up).
		for _, v := range [][3]float64{wp.Tangent, wp.Right, wp.Up} {
			if math.Abs(scenescatter.SVecLen(v)-1.0) > 1e-3 {
				t.Fatalf("waypoint %d basis vector not unit length: %v (len=%v)", i, v, scenescatter.SVecLen(v))
			}
		}
		if math.Abs(scenescatter.CVecDot(wp.Tangent, wp.Right)) > 1e-3 ||
			math.Abs(scenescatter.CVecDot(wp.Tangent, wp.Up)) > 1e-3 ||
			math.Abs(scenescatter.CVecDot(wp.Right, wp.Up)) > 1e-3 {
			t.Fatalf("waypoint %d basis not orthogonal", i)
		}

		next := wf.Waypoints[(i+1)%len(wf.Waypoints)]
		totalPolyLen += scenecore1.CVecDist(wp.Position, next.Position)
	}

	if math.Abs(totalPolyLen-wf.LapLength) > 0.5 {
		t.Fatalf("closed polygon length %.2f differs from LapLength %.2f", totalPolyLen, wf.LapLength)
	}
	if maxSpeed-minSpeed < 0.15 {
		t.Fatalf("expected speed variation between straights and corners, got min=%.3f max=%.3f", minSpeed, maxSpeed)
	}
}

func TestBuildTrackGLBRoundTripAndDeterminism(t *testing.T) {
	spec := TrackSpec{
		Layout:  TrackLayoutKart,
		Theme:   TrackThemeFuturistic,
		Scale:   1.2,
		Width:   10.0,
		BankDeg: 10.0,
		BankSet: true,
		Samples: 100,
		Seed:    42,
	}

	res1, err := BuildTrack(spec)
	if err != nil {
		t.Fatalf("BuildTrack #1 failed: %v", err)
	}
	res2, err := BuildTrack(spec)
	if err != nil {
		t.Fatalf("BuildTrack #2 failed: %v", err)
	}

	glb1, _, err := sceneexportglb.ExportGLB(res1.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1 failed: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(res2.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2 failed: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatal("BuildTrack GLB output is not deterministic")
	}

	wp1, err := json.Marshal(res1.Waypoints)
	if err != nil {
		t.Fatalf("marshal waypoints #1: %v", err)
	}
	wp2, err := json.Marshal(res2.Waypoints)
	if err != nil {
		t.Fatalf("marshal waypoints #2: %v", err)
	}
	if !bytes.Equal(wp1, wp2) {
		t.Fatal("BuildTrack waypoints JSON is not deterministic")
	}

	// Write GLB and reload it to verify glTF round-trip integrity.
	outPath := filepath.Join(t.TempDir(), "kart.glb")
	if err := mediaexr.WriteFile(outPath, glb1); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	reloaded, err := LoadDeformMesh(outPath)
	if err != nil {
		t.Fatalf("LoadDeformMesh round-trip failed: %v", err)
	}
	reloadedTris := 0
	for _, dr := range reloaded.Built.Drawables {
		for _, p := range dr.Parts {
			reloadedTris += len(p.Mesh.Indices) / 3
		}
	}
	if reloadedTris != res1.Stats.Triangles {
		t.Fatalf("round-trip triangle count mismatch: got %d, want %d", reloadedTris, res1.Stats.Triangles)
	}
}

func TestBuildTrackValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec TrackSpec
	}{
		{name: "bad layout", spec: TrackSpec{Layout: "monaco"}},
		{name: "bad theme", spec: TrackSpec{Layout: TrackLayoutOval, Theme: "ice"}},
		{name: "bad scale", spec: TrackSpec{Layout: TrackLayoutOval, Scale: -1}},
		{name: "bad width", spec: TrackSpec{Layout: TrackLayoutOval, Width: 1.0}},
		{name: "bad bank", spec: TrackSpec{Layout: TrackLayoutOval, BankDeg: 60, BankSet: true}},
		{name: "bad samples", spec: TrackSpec{Layout: TrackLayoutOval, Samples: 10}},
		{name: "custom too few points", spec: TrackSpec{Layout: TrackLayoutCustom, Points: [][3]float64{{0, 0, 0}, {10, 0, 0}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildTrack(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
