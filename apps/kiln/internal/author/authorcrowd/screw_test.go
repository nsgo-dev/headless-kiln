package authorcrowd

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func assertValidScrewMesh(t *testing.T, m render3d.Mesh) {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Indices) == 0 {
		t.Fatalf("empty screw mesh: pos=%d idx=%d", n, len(m.Indices))
	}
	if len(m.Normals) != n {
		t.Fatalf("Normals len=%d, want %d", len(m.Normals), n)
	}
	if len(m.UVs) != n {
		t.Fatalf("UVs len=%d, want %d", len(m.UVs), n)
	}
	if len(m.Tangents) != n {
		t.Fatalf("Tangents len=%d, want %d", len(m.Tangents), n)
	}
	if len(m.Indices)%3 != 0 {
		t.Fatalf("Indices len=%d not divisible by 3", len(m.Indices))
	}
	for i, p := range m.Positions {
		if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
			math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
			t.Fatalf("vertex %d non-finite position: %v", i, p)
		}
	}
	for i, norm := range m.Normals {
		l := math.Sqrt(float64(norm.X)*float64(norm.X) + float64(norm.Y)*float64(norm.Y) + float64(norm.Z)*float64(norm.Z))
		if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("vertex %d normal not unit length: %v (len=%v)", i, norm, l)
		}
	}
	for i, uv := range m.UVs {
		if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
			t.Fatalf("vertex %d non-finite UV: %v", i, uv)
		}
	}
	for i, tg := range m.Tangents {
		l := math.Sqrt(float64(tg.X)*float64(tg.X) + float64(tg.Y)*float64(tg.Y) + float64(tg.Z)*float64(tg.Z))
		if math.IsNaN(l) || math.IsInf(l, 0) || l < 0.5 || math.IsNaN(float64(tg.W)) {
			t.Fatalf("vertex %d invalid tangent: %v (len=%v)", i, tg, l)
		}
	}
	for ti := 0; ti < len(m.Indices); ti += 3 {
		i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			t.Fatalf("tri %d out of range index: %d %d %d (n=%d)", ti/3, i0, i1, i2, n)
		}
		p0 := [3]float64{float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z)}
		p1 := [3]float64{float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z)}
		p2 := [3]float64{float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z)}
		area := screwTriArea64(p0, p1, p2)
		if area <= screwMinArea {
			t.Fatalf("tri %d degenerate area=%g", ti/3, area)
		}
	}
}

func screwSignedVolume(m render3d.Mesh) float64 {
	vol := 0.0
	for ti := 0; ti < len(m.Indices); ti += 3 {
		p0 := m.Positions[m.Indices[ti]]
		p1 := m.Positions[m.Indices[ti+1]]
		p2 := m.Positions[m.Indices[ti+2]]
		a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		b := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		vol += screwDot3(a, screwCross3(b, c)) / 6.0
	}
	return vol
}

func TestScrewAllPresets(t *testing.T) {
	presets := ScrewPresets()
	if len(presets) != 16 {
		t.Fatalf("expected 16 presets, got %d: %v", len(presets), presets)
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := GenerateScrew(ScrewOptions{Preset: preset})
			if err != nil {
				t.Fatalf("GenerateScrew(%q): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Errorf("report preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Axis != "y" {
				t.Errorf("report axis = %q, want y", rep.Axis)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
				t.Fatalf("expected 1 drawable with 1 part")
			}
			mesh := built.Drawables[0].Parts[0].Mesh
			assertValidScrewMesh(t, mesh)

			if rep.Vertices != len(mesh.Positions) || rep.Triangles != len(mesh.Indices)/3 {
				t.Errorf("report counts (%d, %d) != mesh (%d, %d)", rep.Vertices, rep.Triangles, len(mesh.Positions), len(mesh.Indices)/3)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-5 {
				t.Errorf("preset %q not grounded at y=0: minY=%g", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Size[1] <= 0.05 {
				t.Errorf("preset %q suspiciously flat: sizeY=%g", preset, rep.Bounds.Size[1])
			}
			if h, ok := screwHelicalPresets[preset]; ok && (rep.ScrewPitch != h.pitch || rep.Iterations != h.iterations) {
				t.Errorf("%s defaults to pitch %v and %d turns, want %v and %d", preset, rep.ScrewPitch, rep.Iterations, h.pitch, h.iterations)
			}
			if preset == "spring-coil" {
				if rep.ScrewPitch != DefaultSpringCoilPitch {
					t.Errorf("spring-coil default pitch = %v, want %v", rep.ScrewPitch, DefaultSpringCoilPitch)
				}
				if rep.Iterations != DefaultSpringCoilIterations {
					t.Errorf("spring-coil default iterations = %v, want %v", rep.Iterations, DefaultSpringCoilIterations)
				}
			}
			// Every watertight preset should have positive signed volume.
			if vol := screwSignedVolume(mesh); vol <= 0 {
				t.Errorf("preset %q signed volume = %g, want > 0", preset, vol)
			}
		})
	}
}

func TestScrewCustomCylinderBoundsAndVolume(t *testing.T) {
	mesh, rep, err := GenerateScrewMesh(ScrewOptions{
		Profile: "0.5,0;0.5,1",
		Steps:   64,
	})
	if err != nil {
		t.Fatalf("GenerateScrewMesh: %v", err)
	}
	assertValidScrewMesh(t, mesh)

	if rep.Preset != "custom" {
		t.Errorf("preset = %q, want custom", rep.Preset)
	}
	if rep.ProfilePoints != 2 {
		t.Errorf("profilePoints = %d, want 2", rep.ProfilePoints)
	}

	const eps = 1e-4
	wantMin := [3]float64{-0.5, 0.0, -0.5}
	wantMax := [3]float64{0.5, 1.0, 0.5}
	for k := 0; k < 3; k++ {
		if math.Abs(rep.Bounds.Min[k]-wantMin[k]) > eps {
			t.Errorf("bounds.Min[%d] = %g, want %g", k, rep.Bounds.Min[k], wantMin[k])
		}
		if math.Abs(rep.Bounds.Max[k]-wantMax[k]) > eps {
			t.Errorf("bounds.Max[%d] = %g, want %g", k, rep.Bounds.Max[k], wantMax[k])
		}
	}

	// Exact cylinder volume is pi * r^2 * h = pi * 0.25. With 64 steps, inscribed polygon is within 0.2%.
	wantVol := math.Pi * 0.25
	gotVol := screwSignedVolume(mesh)
	if math.Abs(gotVol-wantVol)/wantVol > 0.01 {
		t.Errorf("cylinder signed volume = %g, want ~%g", gotVol, wantVol)
	}
}

func TestScrewPartialSweep(t *testing.T) {
	mesh, rep, err := GenerateScrewMesh(ScrewOptions{
		Profile:  "0.5,0;0.5,1",
		Steps:    32,
		AngleDeg: 180,
	})
	if err != nil {
		t.Fatalf("GenerateScrewMesh partial sweep: %v", err)
	}
	assertValidScrewMesh(t, mesh)

	// 180-degree sweep spans z in [0, 0.5], x in [-0.5, 0.5], y in [0, 1].
	if rep.Bounds.Min[2] < -1e-4 || math.Abs(rep.Bounds.Max[2]-0.5) > 1e-3 {
		t.Errorf("180-deg sweep Z bounds = [%g, %g], want [0, 0.5]", rep.Bounds.Min[2], rep.Bounds.Max[2])
	}
	wantVol := 0.5 * math.Pi * 0.25
	gotVol := screwSignedVolume(mesh)
	if math.Abs(gotVol-wantVol)/wantVol > 0.02 {
		t.Errorf("half-cylinder signed volume = %g, want ~%g", gotVol, wantVol)
	}

	// Also verify concave preset with partial sweep caps cleanly.
	concaveMesh, _, err := GenerateScrewMesh(ScrewOptions{
		Preset:   "chalice",
		Steps:    24,
		AngleDeg: 270,
	})
	if err != nil {
		t.Fatalf("GenerateScrewMesh partial chalice: %v", err)
	}
	assertValidScrewMesh(t, concaveMesh)
	if vol := screwSignedVolume(concaveMesh); vol <= 0 {
		t.Errorf("partial chalice signed volume = %g, want > 0", vol)
	}
}

func TestScrewHelicalCoil(t *testing.T) {
	mesh, rep, err := GenerateScrewMesh(ScrewOptions{
		Preset:        "spring-coil",
		Steps:         24,
		ScrewPitch:    0.4,
		ScrewPitchSet: true,
		Iterations:    3,
		IterationsSet: true,
	})
	if err != nil {
		t.Fatalf("GenerateScrewMesh helical: %v", err)
	}
	assertValidScrewMesh(t, mesh)

	if rep.ScrewPitch != 0.4 || rep.Iterations != 3 {
		t.Errorf("report pitch=%v iters=%d, want 0.4, 3", rep.ScrewPitch, rep.Iterations)
	}
	// Height should be 3 * 0.4 + 2 * 0.045 = 1.29 m.
	wantHeight := 3*0.4 + 2*0.045
	if math.Abs(rep.Bounds.Size[1]-wantHeight) > 1e-3 {
		t.Errorf("helical height = %g, want ~%g", rep.Bounds.Size[1], wantHeight)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-5 {
		t.Errorf("helical coil not grounded: minY=%g", rep.Bounds.Min[1])
	}
	if vol := screwSignedVolume(mesh); vol <= 0 {
		t.Errorf("helical coil signed volume = %g, want > 0", vol)
	}
}

func TestScrewAxes(t *testing.T) {
	for _, tc := range []struct {
		axis        string
		longAxisIdx int
	}{
		{"y", 1},
		{"x", 0},
		{"z", 2},
	} {
		t.Run(tc.axis, func(t *testing.T) {
			mesh, rep, err := GenerateScrewMesh(ScrewOptions{
				Profile: "0.2,0;0.2,2.0",
				Steps:   24,
				Axis:    tc.axis,
			})
			if err != nil {
				t.Fatalf("GenerateScrewMesh axis=%s: %v", tc.axis, err)
			}
			assertValidScrewMesh(t, mesh)
			if rep.Axis != tc.axis {
				t.Errorf("report axis = %q, want %q", rep.Axis, tc.axis)
			}
			if math.Abs(rep.Bounds.Size[tc.longAxisIdx]-2.0) > 1e-3 {
				t.Errorf("axis %s length along dim %d = %g, want 2.0", tc.axis, tc.longAxisIdx, rep.Bounds.Size[tc.longAxisIdx])
			}
			// Right-handed rotation preserves positive signed volume.
			if vol := screwSignedVolume(mesh); vol <= 0 {
				t.Errorf("axis %s signed volume = %g, want > 0", tc.axis, vol)
			}
		})
	}
}

func TestScrewFlatNormalsAndUncapped(t *testing.T) {
	meshSmooth, _, err := GenerateScrewMesh(ScrewOptions{
		Profile: "0.5,0;0.5,1",
		Steps:   16,
	})
	if err != nil {
		t.Fatalf("smooth cylinder: %v", err)
	}
	meshFlat, _, err := GenerateScrewMesh(ScrewOptions{
		Profile:          "0.5,0;0.5,1",
		Steps:            16,
		SmoothNormals:    false,
		SmoothNormalsSet: true,
	})
	if err != nil {
		t.Fatalf("flat cylinder: %v", err)
	}
	assertValidScrewMesh(t, meshFlat)
	if len(meshFlat.Positions) <= len(meshSmooth.Positions) {
		t.Errorf("expected flat shading to split vertices: flat=%d smooth=%d", len(meshFlat.Positions), len(meshSmooth.Positions))
	}

	meshUncapped, repUncapped, err := GenerateScrewMesh(ScrewOptions{
		Profile:    "0.5,0;0.5,1",
		Steps:      16,
		CapEnds:    false,
		CapEndsSet: true,
	})
	if err != nil {
		t.Fatalf("uncapped cylinder: %v", err)
	}
	assertValidScrewMesh(t, meshUncapped)
	if repUncapped.Triangles != 32 {
		t.Errorf("uncapped 16-step cylinder triangles = %d, want 32", repUncapped.Triangles)
	}
}

func TestScrewGLBRoundTripAndDeterminism(t *testing.T) {
	opts := ScrewOptions{
		Preset:       "chalice",
		Steps:        24,
		Color:        "#c08830",
		Metallic:     0.9,
		MetallicSet:  true,
		Roughness:    0.2,
		RoughnessSet: true,
	}
	b1, rep1, err := GenerateScrew(opts)
	if err != nil {
		t.Fatalf("GenerateScrew #1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}

	b2, rep2, err := GenerateScrew(opts)
	if err != nil {
		t.Fatalf("GenerateScrew #2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}

	if rep1 != rep2 {
		t.Errorf("reports differ across identical runs: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (len1=%d len2=%d)", len(glb1), len(glb2))
	}

	loaded, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected gltf mesh count: %d", len(loaded.Meshes))
	}
	prim := loaded.Meshes[0].Primitives[0]
	if len(prim.Positions) != rep1.Vertices {
		t.Errorf("round-trip vertices = %d, want %d", len(prim.Positions), rep1.Vertices)
	}
	if len(prim.Indices)/3 != rep1.Triangles {
		t.Errorf("round-trip triangles = %d, want %d", len(prim.Indices)/3, rep1.Triangles)
	}
}

func TestScrewValidationAndClamping(t *testing.T) {
	// Steps clamped to [3, 256] and iterations clamped to [1, 32].
	_, rep, err := GenerateScrewMesh(ScrewOptions{
		Profile:       "0.5,0;0.5,1",
		Steps:         2,
		Iterations:    99,
		IterationsSet: true,
	})
	if err != nil {
		t.Fatalf("clamped options should succeed: %v", err)
	}
	if rep.Steps != MinScrewSteps {
		t.Errorf("steps = %d, want %d", rep.Steps, MinScrewSteps)
	}
	if rep.Iterations != MaxScrewIterations {
		t.Errorf("iterations = %d, want %d", rep.Iterations, MaxScrewIterations)
	}

	badCases := []struct {
		name string
		opts ScrewOptions
	}{
		{"unknown preset", ScrewOptions{Preset: "teapot"}},
		{"negative radius", ScrewOptions{Profile: "-0.5,0;0.5,1"}},
		{"single point", ScrewOptions{Profile: "0.5,0"}},
		{"all zero radius", ScrewOptions{Profile: "0,0;0,1"}},
		{"bad syntax", ScrewOptions{Profile: "0.5;0.5,1"}},
		{"bad axis", ScrewOptions{Axis: "w"}},
		{"infinite angle", ScrewOptions{AngleDeg: math.Inf(-1)}},
		{"negative scale", ScrewOptions{Scale: -1}},
		{"bad r:y syntax", ScrewOptions{Profile: "0.5:0:1,0.5:1"}},
		{"bad color", ScrewOptions{Color: "not-a-color"}},
		{"bad metallic", ScrewOptions{Metallic: 1.5, MetallicSet: true}},
		{"bad roughness", ScrewOptions{Roughness: -0.1, RoughnessSet: true}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateScrew(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

// TestScrewNegativeAngleMirrors checks that a negative angle sweeps the other way: the mesh is the positive sweep mirrored through the plane of the axis and the profile, still facing out, and its helix the other hand.
func TestScrewNegativeAngleMirrors(t *testing.T) {
	opts := ScrewOptions{Preset: "spring", AngleDeg: 270}
	fwd, fwdRep, err := GenerateScrewMesh(opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.AngleDeg = -270
	rev, revRep, err := GenerateScrewMesh(opts)
	if err != nil {
		t.Fatal(err)
	}
	if revRep.AngleDeg != -270 || fwdRep.AngleDeg != 270 {
		t.Fatalf("reported angles %v and %v, want 270 and -270", fwdRep.AngleDeg, revRep.AngleDeg)
	}
	if len(rev.Positions) != len(fwd.Positions) || len(rev.Indices) != len(fwd.Indices) {
		t.Fatalf("mirrored mesh has %d vertices and %d indices, want %d and %d", len(rev.Positions), len(rev.Indices), len(fwd.Positions), len(fwd.Indices))
	}
	for i, p := range fwd.Positions {
		if q := rev.Positions[i]; q.X != p.X || q.Y != p.Y || q.Z != -p.Z {
			t.Fatalf("vertex %d at %v, want %v mirrored in Z", i, q, p)
		}
	}
	assertValidScrewMesh(t, rev)
	if fv, rv := screwSignedVolume(fwd), screwSignedVolume(rev); math.Abs(fv-rv) > 1e-9*math.Max(1, math.Abs(fv)) {
		t.Fatalf("signed volumes %g and %g differ: the mirrored mesh no longer faces out", fv, rv)
	}
}

// TestScrewScaleAndColonProfile checks that -scale multiplies the profile and pitch, and that r:y profile points read as r,y ones.
func TestScrewScaleAndColonProfile(t *testing.T) {
	base := ScrewOptions{Profile: "0.2,0;0.3,0.5;0.1,1", ScrewPitch: 0.25, ScrewPitchSet: true, Iterations: 2, IterationsSet: true}
	plain, plainRep, err := GenerateScrewMesh(base)
	if err != nil {
		t.Fatal(err)
	}
	if plainRep.Scale != 0 {
		t.Fatalf("unscaled report has scale %v, want it left out", plainRep.Scale)
	}
	colon := base
	colon.Profile = "0.2:0,0.3:0.5,0.1:1"
	same, _, err := GenerateScrewMesh(colon)
	if err != nil {
		t.Fatal(err)
	}
	if len(same.Positions) != len(plain.Positions) || same.Positions[len(same.Positions)/2] != plain.Positions[len(plain.Positions)/2] {
		t.Fatal("an r:y profile builds a different mesh from the same r,y profile")
	}

	scaled := base
	scaled.Scale = 2
	big, bigRep, err := GenerateScrewMesh(scaled)
	if err != nil {
		t.Fatal(err)
	}
	if bigRep.Scale != 2 || bigRep.ScrewPitch != 0.5 {
		t.Fatalf("scaled report scale %v, pitch %v, want 2 and 0.5", bigRep.Scale, bigRep.ScrewPitch)
	}
	for k := range 3 {
		if got, want := bigRep.Bounds.Size[k], 2*plainRep.Bounds.Size[k]; math.Abs(got-want) > 1e-9 {
			t.Fatalf("scaled size[%d] = %g, want %g", k, got, want)
		}
	}
	if len(big.Positions) != len(plain.Positions) {
		t.Fatalf("scaling changed the vertex count from %d to %d", len(plain.Positions), len(big.Positions))
	}
}
