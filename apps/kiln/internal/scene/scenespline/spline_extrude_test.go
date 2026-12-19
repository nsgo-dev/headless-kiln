package scenespline

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBuildSplineExtrudeAllProfiles(t *testing.T) {
	openPts := [][3]float64{
		{0, 0, 0},
		{5, 0.4, 2},
		{10, 0.8, -1},
		{16, 0, 0},
	}
	customPoly := [][2]float64{
		{-0.4, 0},
		{0.4, 0},
		{0.25, 0.6},
		{-0.25, 0.6},
	}
	wantMats := map[string][]string{
		SplineProfileCurb:       {"concrete", "asphalt"},
		SplineProfileGuardrail:  {"galvanized_steel", "post_steel"},
		SplineProfileTrack:      {"ballast", "rail_steel", "wood_tie"},
		SplineProfilePipe:       {"pipe_steel", "flange_steel"},
		SplineProfileTrench:     {"earth", "timber", "sandbag"},
		SplineProfileArchTunnel: {"concrete", "stone_floor", "stone_trim"},
		SplineProfileMolding:    {"plaster", "gilt_trim"},
		SplineProfileCustom:     {"custom_surface"},
	}

	for _, prof := range SplineProfiles() {
		t.Run(prof, func(t *testing.T) {
			spec := SplineExtrudeSpec{
				Profile: prof,
				Points:  openPts,
				Subdiv:  10,
				UVScale: 1.0,
			}
			if prof == SplineProfileCustom {
				spec.ProfilePoints = customPoly
			}
			sc, stats, err := BuildSplineExtrude(spec)
			if err != nil {
				t.Fatalf("BuildSplineExtrude(%s): %v", prof, err)
			}
			if stats.Profile != prof {
				t.Errorf("Profile = %q, want %q", stats.Profile, prof)
			}
			if stats.ControlPoints != len(openPts) {
				t.Errorf("ControlPoints = %d, want %d", stats.ControlPoints, len(openPts))
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents {
				t.Errorf("expected glTF tangents for profile %s", prof)
			}
			if !stats.Capped {
				t.Errorf("expected open profile %s to be capped by default", prof)
			}
			if stats.ArcLength < 16.0 {
				t.Errorf("ArcLength = %v, expected >= 16.0", stats.ArcLength)
			}
			if !slices.Equal(stats.Materials, wantMats[prof]) {
				t.Errorf("Materials = %v, want %v", stats.Materials, wantMats[prof])
			}

			// Verify unit normals and valid triangle indices across all parts.
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) || len(p.Mesh.Tangents) != int(nVerts) {
						t.Fatalf("attribute length mismatch on part %s", p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: len=%v", p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestBuildSplineExtrudeOpenCapsVsClosedLoop(t *testing.T) {
	loopPts := [][3]float64{
		{0, 0, 0},
		{8, 0, 0},
		{8, 0, 8},
		{0, 0, 8},
	}
	capTrue := true
	capFalse := false

	_, cappedStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileArchTunnel,
		Points:  loopPts,
		Subdiv:  8,
		Cap:     &capTrue,
	})
	if err != nil {
		t.Fatalf("open capped: %v", err)
	}
	_, uncappedStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileArchTunnel,
		Points:  loopPts,
		Subdiv:  8,
		Cap:     &capFalse,
	})
	if err != nil {
		t.Fatalf("open uncapped: %v", err)
	}
	if !cappedStats.Capped || uncappedStats.Capped {
		t.Fatalf("unexpected cap flags: capped=%v uncapped=%v", cappedStats.Capped, uncappedStats.Capped)
	}
	if cappedStats.Triangles <= uncappedStats.Triangles {
		t.Errorf("capped triangles (%d) should exceed uncapped (%d)", cappedStats.Triangles, uncappedStats.Triangles)
	}

	closedScene, closedStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileArchTunnel,
		Points:  loopPts,
		Closed:  true,
		Subdiv:  8,
		Cap:     &capTrue,
	})
	if err != nil {
		t.Fatalf("closed loop: %v", err)
	}
	if !closedStats.Closed || closedStats.Capped {
		t.Fatalf("closed loop must have Closed=true and Capped=false, got %+v", closedStats)
	}
	if closedStats.SamplePoints != 4*8+1 {
		t.Errorf("closed SamplePoints = %d, want %d", closedStats.SamplePoints, 4*8+1)
	}

	// Verify closed loop start ring and end ring coincide in 3D space.
	part0 := closedScene.Built.Drawables[0].Parts[0]
	nRing := len(part0.Mesh.Positions) / closedStats.SamplePoints
	lastRingStart := (closedStats.SamplePoints - 1) * nRing
	for j := range nRing {
		a := part0.Mesh.Positions[j]
		b := part0.Mesh.Positions[lastRingStart+j]
		d := math.Sqrt(float64((a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) + (a.Z-b.Z)*(a.Z-b.Z)))
		if d > 1e-4 {
			t.Fatalf("closed loop seam mismatch at ring vertex %d: dist=%v", j, d)
		}
	}
}

func TestBuildSplineExtrudeBankingRollEffect(t *testing.T) {
	// Straight line should not bank even with BankDeg > 0.
	straightPts := [][3]float64{{0, 0, 0}, {5, 0, 0}, {10, 0, 0}}
	_, straightStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileTrack,
		Points:  straightPts,
		Subdiv:  8,
		BankDeg: 30,
	})
	if err != nil {
		t.Fatalf("straight banking: %v", err)
	}
	if straightStats.MaxBankDeg != 0 {
		t.Errorf("straight spline MaxBankDeg = %v, want 0", straightStats.MaxBankDeg)
	}

	// Curved racetrack loop with banking vs without banking.
	trackPts := [][3]float64{
		{0, 0, 0},
		{10, 0, 0},
		{16, 0, 8},
		{10, 0, 16},
		{0, 0, 16},
		{-6, 0, 8},
	}
	_, flatStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileTrack,
		Points:  trackPts,
		Closed:  true,
		Subdiv:  12,
		BankDeg: 0,
	})
	if err != nil {
		t.Fatalf("flat loop: %v", err)
	}
	_, bankedStats, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileTrack,
		Points:  trackPts,
		Closed:  true,
		Subdiv:  12,
		BankDeg: 25,
	})
	if err != nil {
		t.Fatalf("banked loop: %v", err)
	}
	if bankedStats.MaxBankDeg < 24.5 || bankedStats.MaxBankDeg > 25.5 {
		t.Errorf("banked MaxBankDeg = %v, want ~25", bankedStats.MaxBankDeg)
	}
	// Banking tilts the wide track cross-section so Y extent grows significantly compared to flat.
	flatYExtent := flatStats.Bounds.Max[1] - flatStats.Bounds.Min[1]
	bankedYExtent := bankedStats.Bounds.Max[1] - bankedStats.Bounds.Min[1]
	if bankedYExtent <= flatYExtent+0.5 {
		t.Errorf("expected banked Y extent (%v) > flat Y extent (%v) + 0.5", bankedYExtent, flatYExtent)
	}
}

func TestBuildSplineExtrudeArcLengthUVMonotonicity(t *testing.T) {
	pts := [][3]float64{
		{0, 0, 0},
		{4, 1, 2},
		{8, 0, 5},
		{12, 2, 3},
	}
	capFalse := false
	sc1, stats1, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile:       SplineProfileCustom,
		ProfilePoints: [][2]float64{{-0.5, 0}, {0.5, 0}, {0.5, 0.5}, {-0.5, 0.5}},
		Points:        pts,
		Subdiv:        12,
		Cap:           &capFalse,
		UVScale:       1.0,
	})
	if err != nil {
		t.Fatalf("uvScale=1: %v", err)
	}
	sc2, stats2, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile:       SplineProfileCustom,
		ProfilePoints: [][2]float64{{-0.5, 0}, {0.5, 0}, {0.5, 0.5}, {-0.5, 0.5}},
		Points:        pts,
		Subdiv:        12,
		Cap:           &capFalse,
		UVScale:       2.5,
	})
	if err != nil {
		t.Fatalf("uvScale=2.5: %v", err)
	}

	uv1 := sc1.Built.Drawables[0].Parts[0].Mesh.UVs
	uv2 := sc2.Built.Drawables[0].Parts[0].Mesh.UVs
	nRing := len(uv1) / stats1.SamplePoints
	if nRing < 2 {
		t.Fatalf("unexpected ring size %d", nRing)
	}

	prevV := float32(-1)
	for i := range stats1.SamplePoints {
		v := uv1[i*nRing].Y
		if v <= prevV {
			t.Fatalf("UV V not strictly monotonic at sample %d: prev=%v curr=%v", i, prevV, v)
		}
		prevV = v
	}
	maxV1 := float64(uv1[(stats1.SamplePoints-1)*nRing].Y)
	maxV2 := float64(uv2[(stats2.SamplePoints-1)*nRing].Y)
	if math.Abs(maxV1-stats1.ArcLength) > 1e-2 {
		t.Errorf("maxV1=%v, want ArcLength=%v", maxV1, stats1.ArcLength)
	}
	if math.Abs(maxV2-stats2.ArcLength*2.5) > 2e-2 {
		t.Errorf("maxV2=%v, want ArcLength*2.5=%v", maxV2, stats2.ArcLength*2.5)
	}
}

func TestBuildSplineExtrudeGLBRoundTripAndDeterminism(t *testing.T) {
	spec := SplineExtrudeSpec{
		Profile: SplineProfilePipe,
		Points: [][3]float64{
			{0, 0, 0},
			{3, 1.2, 1},
			{6, 0.5, 4},
			{9, 2.0, 4},
		},
		Subdiv:  10,
		Width:   0.8,
		Height:  0.8,
		BankDeg: 15,
		UVScale: 1.5,
	}

	scA, statsA, err := BuildSplineExtrude(spec)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	scB, statsB, err := BuildSplineExtrude(spec)
	if err != nil {
		t.Fatalf("build B: %v", err)
	}

	glbA, repA, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
	if statsA.Vertices != statsB.Vertices || statsA.Triangles != statsB.Triangles || statsA.Bounds != statsB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", statsA, statsB)
	}
	if repA.Meshes != 1 || repA.Materials != len(statsA.Materials) {
		t.Errorf("GLB export report meshes=%d mats=%d, want meshes=1 mats=%d", repA.Meshes, repA.Materials, len(statsA.Materials))
	}

	// Write GLB to temp file and round-trip load it back.
	glbPath := filepath.Join(t.TempDir(), "pipe.glb")
	if err := os.WriteFile(glbPath, glbA, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	loaded, err := LoadDeformMesh(glbPath)
	if err != nil {
		t.Fatalf("round-trip LoadDeformMesh: %v", err)
	}
	loadedTris := 0
	for _, d := range loaded.Built.Drawables {
		for _, p := range d.Parts {
			loadedTris += len(p.Mesh.Indices) / 3
		}
	}
	if loadedTris != statsA.Triangles {
		t.Errorf("round-trip triangles = %d, want %d", loadedTris, statsA.Triangles)
	}
}

func TestParseSplineFlagsAndValidation(t *testing.T) {
	pts, err := ParseSplinePointsFlag("0,0,0; 2.5, 1.0, -3; 5,0,0")
	if err != nil || len(pts) != 3 {
		t.Fatalf("ParseSplinePointsFlag valid: pts=%v err=%v", pts, err)
	}
	if _, err := ParseSplinePointsFlag("0,0;1,1"); err == nil {
		t.Errorf("expected error for 2D points in ParseSplinePointsFlag")
	}
	if _, err := ParseSplinePointsFlag("0,0,0"); err == nil {
		t.Errorf("expected error for single control point")
	}

	ppts, err := ParseSplineProfilePointsFlag("-0.5,0;0.5,0;0.5,1;-0.5,1")
	if err != nil || len(ppts) != 4 {
		t.Fatalf("ParseSplineProfilePointsFlag valid: pts=%v err=%v", ppts, err)
	}
	if _, err := ParseSplineProfilePointsFlag("0,0,0;1,1,1"); err == nil {
		t.Errorf("expected error for 3D coords in ParseSplineProfilePointsFlag")
	}

	if _, _, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: "unknown-profile",
		Points:  [][3]float64{{0, 0, 0}, {5, 0, 0}},
	}); err == nil {
		t.Errorf("expected error for unknown profile")
	}
	if _, _, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileCurb,
		Points:  [][3]float64{{0, 0, 0}, {5, 0, 0}},
		Closed:  true,
	}); err == nil {
		t.Errorf("expected error for closed spline with only 2 points")
	}
	if _, _, err := BuildSplineExtrude(SplineExtrudeSpec{
		Profile: SplineProfileCurb,
		Points:  [][3]float64{{0, 0, 0}, {5, 0, 0}},
		BankDeg: 95,
	}); err == nil {
		t.Errorf("expected error for out-of-range bank angle")
	}
}
