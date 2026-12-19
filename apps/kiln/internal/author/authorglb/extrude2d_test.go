package authorglb

import (
	"bytes"
	"math"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func assertValidExtrude2DMesh(t *testing.T, m render3d.Mesh) {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Indices) == 0 {
		t.Fatalf("empty extrude mesh: pos=%d idx=%d", n, len(m.Indices))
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
		if area := ext2dTriArea64(p0, p1, p2); area <= ext2dMinArea {
			t.Fatalf("tri %d degenerate area=%g", ti/3, area)
		}
	}
}

func ext2dSignedVolume(m render3d.Mesh) float64 {
	vol := 0.0
	for ti := 0; ti < len(m.Indices); ti += 3 {
		p0 := m.Positions[m.Indices[ti]]
		p1 := m.Positions[m.Indices[ti+1]]
		p2 := m.Positions[m.Indices[ti+2]]
		a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		b := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		cr := ext2dCross3(b, c)
		vol += (a[0]*cr[0] + a[1]*cr[1] + a[2]*cr[2]) / 6.0
	}
	return vol
}

func TestExtrude2DAllPresets(t *testing.T) {
	presets := Extrude2DPresets()
	if len(presets) != 10 {
		t.Fatalf("expected 10 presets, got %d: %v", len(presets), presets)
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := GenerateExtrude2D(Extrude2DOptions{Preset: preset})
			if err != nil {
				t.Fatalf("GenerateExtrude2D(%q): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Errorf("report preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Axis != "z" {
				t.Errorf("report axis = %q, want z", rep.Axis)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
				t.Fatalf("expected 1 drawable with 1 part")
			}
			mesh := built.Drawables[0].Parts[0].Mesh
			assertValidExtrude2DMesh(t, mesh)

			if rep.Vertices != len(mesh.Positions) || rep.Triangles != len(mesh.Indices)/3 {
				t.Errorf("report counts (%d, %d) != mesh (%d, %d)", rep.Vertices, rep.Triangles, len(mesh.Positions), len(mesh.Indices)/3)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-5 {
				t.Errorf("preset %q not grounded at y=0: minY=%g", preset, rep.Bounds.Min[1])
			}
			if math.Abs(rep.Bounds.Size[2]-DefaultExtrude2DDepth) > 1e-4 {
				t.Errorf("preset %q Z thickness = %g, want %g", preset, rep.Bounds.Size[2], DefaultExtrude2DDepth)
			}
			if vol := ext2dSignedVolume(mesh); vol <= 0 {
				t.Errorf("preset %q signed volume = %g, want > 0", preset, vol)
			}
		})
	}
}

func TestExtrude2DCustomUnitSquareVolume(t *testing.T) {
	for _, tc := range []struct {
		name   string
		points string
	}{
		{"ccw", "0,0;1,0;1,1;0,1"},
		{"cw", "0,0;0,1;1,1;1,0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mesh, rep, err := GenerateExtrude2DMesh(Extrude2DOptions{
				Points:   tc.points,
				Depth:    0.5,
				Bevel:    0,
				BevelSet: true,
			})
			if err != nil {
				t.Fatalf("GenerateExtrude2DMesh: %v", err)
			}
			assertValidExtrude2DMesh(t, mesh)

			if rep.Preset != "custom" || rep.ContourPoints != 4 {
				t.Errorf("unexpected report: preset=%q pts=%d", rep.Preset, rep.ContourPoints)
			}
			vol := ext2dSignedVolume(mesh)
			if math.Abs(vol-0.5) > 1e-3 {
				t.Errorf("unit square volume = %g, want 0.5 ± 1e-3", vol)
			}
			if math.Abs(rep.Bounds.Size[0]-1.0) > 1e-4 || math.Abs(rep.Bounds.Size[1]-1.0) > 1e-4 || math.Abs(rep.Bounds.Size[2]-0.5) > 1e-4 {
				t.Errorf("unexpected size: %v", rep.Bounds.Size)
			}
		})
	}
}

func TestExtrude2DConcaveAreaAndVolume(t *testing.T) {
	for _, tc := range []struct {
		preset string
		teeth  int
	}{
		{"star", 0},
		{"gear", 12},
		{"gear", 24},
		{"bolt", 0},
		{"crown", 0},
		{"key", 0},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			teeth := tc.teeth
			if teeth == 0 {
				teeth = DefaultExtrude2DTeeth
			}
			contour, ok := ext2dPresetContour(tc.preset, teeth)
			if !ok {
				t.Fatalf("missing preset %q", tc.preset)
			}
			wantArea := math.Abs(ext2dSignedArea2(contour))
			const depth = 0.25

			mesh, _, err := GenerateExtrude2DMesh(Extrude2DOptions{
				Preset:   tc.preset,
				Teeth:    tc.teeth,
				Depth:    depth,
				Bevel:    0,
				BevelSet: true,
			})
			if err != nil {
				t.Fatalf("GenerateExtrude2DMesh(%q): %v", tc.preset, err)
			}
			assertValidExtrude2DMesh(t, mesh)

			gotVol := ext2dSignedVolume(mesh)
			wantVol := wantArea * depth
			if math.Abs(gotVol-wantVol) > 1e-4 {
				t.Errorf("concave %q volume = %g, want exact area*depth = %g (diff=%g)", tc.preset, gotVol, wantVol, math.Abs(gotVol-wantVol))
			}
		})
	}
}

func TestExtrude2DBevelIncreasesComplexity(t *testing.T) {
	flat, flatRep, err := GenerateExtrude2DMesh(Extrude2DOptions{
		Preset:   "star",
		Depth:    0.2,
		Bevel:    0,
		BevelSet: true,
	})
	if err != nil {
		t.Fatalf("flat star: %v", err)
	}
	bevel1, bevel1Rep, err := GenerateExtrude2DMesh(Extrude2DOptions{
		Preset:     "star",
		Depth:      0.2,
		Bevel:      0.02,
		BevelSet:   true,
		BevelSteps: 1,
	})
	if err != nil {
		t.Fatalf("bevel1 star: %v", err)
	}
	bevel4, bevel4Rep, err := GenerateExtrude2DMesh(Extrude2DOptions{
		Preset:     "star",
		Depth:      0.2,
		Bevel:      0.02,
		BevelSet:   true,
		BevelSteps: 4,
	})
	if err != nil {
		t.Fatalf("bevel4 star: %v", err)
	}
	assertValidExtrude2DMesh(t, flat)
	assertValidExtrude2DMesh(t, bevel1)
	assertValidExtrude2DMesh(t, bevel4)

	if bevel1Rep.Vertices <= flatRep.Vertices || bevel1Rep.Triangles <= flatRep.Triangles {
		t.Errorf("expected bevel1 (%d verts, %d tris) > flat (%d verts, %d tris)",
			bevel1Rep.Vertices, bevel1Rep.Triangles, flatRep.Vertices, flatRep.Triangles)
	}
	if bevel4Rep.Vertices <= bevel1Rep.Vertices || bevel4Rep.Triangles <= bevel1Rep.Triangles {
		t.Errorf("expected bevel4 (%d verts, %d tris) > bevel1 (%d verts, %d tris)",
			bevel4Rep.Vertices, bevel4Rep.Triangles, bevel1Rep.Vertices, bevel1Rep.Triangles)
	}
	// Bevel removes corner material so volume should be slightly less than flat prism.
	flatVol := ext2dSignedVolume(flat)
	bevelVol := ext2dSignedVolume(bevel4)
	if bevelVol <= 0 || bevelVol >= flatVol {
		t.Errorf("expected 0 < bevelVol (%g) < flatVol (%g)", bevelVol, flatVol)
	}
}

func TestExtrude2DAxisYAndGround(t *testing.T) {
	mesh, rep, err := GenerateExtrude2DMesh(Extrude2DOptions{
		Preset: "hex-tile",
		Depth:  0.15,
		Axis:   "y",
	})
	if err != nil {
		t.Fatalf("GenerateExtrude2DMesh axis y: %v", err)
	}
	assertValidExtrude2DMesh(t, mesh)

	if rep.Axis != "y" {
		t.Errorf("axis = %q, want y", rep.Axis)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-5 {
		t.Errorf("axis y grounded minY = %g, want 0", rep.Bounds.Min[1])
	}
	if math.Abs(rep.Bounds.Size[1]-0.15) > 1e-4 {
		t.Errorf("axis y height = %g, want 0.15", rep.Bounds.Size[1])
	}
	if vol := ext2dSignedVolume(mesh); vol <= 0 {
		t.Errorf("axis y signed volume = %g, want > 0", vol)
	}

	// Ungrounded axis y should be centered at y = 0.
	_, ungroundedRep, err := GenerateExtrude2DMesh(Extrude2DOptions{
		Preset:    "hex-tile",
		Depth:     0.2,
		Axis:      "y",
		Ground:    false,
		GroundSet: true,
	})
	if err != nil {
		t.Fatalf("ungrounded axis y: %v", err)
	}
	if math.Abs(ungroundedRep.Bounds.Min[1]+0.1) > 1e-4 || math.Abs(ungroundedRep.Bounds.Max[1]-0.1) > 1e-4 {
		t.Errorf("ungrounded Y bounds = [%g, %g], want [-0.1, 0.1]", ungroundedRep.Bounds.Min[1], ungroundedRep.Bounds.Max[1])
	}
}

func TestExtrude2DGLBRoundTripAndDeterminism(t *testing.T) {
	opts := Extrude2DOptions{
		Preset:   "shield",
		Depth:    0.18,
		Bevel:    0.02,
		BevelSet: true,
		Color:    "#3366cc",
		Emissive: "#112244",
	}
	b1, _, err := GenerateExtrude2D(opts)
	if err != nil {
		t.Fatalf("GenerateExtrude2D run 1: %v", err)
	}
	b2, _, err := GenerateExtrude2D(opts)
	if err != nil {
		t.Fatalf("GenerateExtrude2D run 2: %v", err)
	}

	mat := b1.Drawables[0].Parts[0].Material
	if mat.Emissive.X <= 0 && mat.Emissive.Y <= 0 && mat.Emissive.Z <= 0 {
		t.Errorf("expected non-zero emissive on material, got %v", mat.Emissive)
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is non-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
	loaded, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Materials) != 1 {
		t.Errorf("unexpected loaded glTF counts: meshes=%d mats=%d", len(loaded.Meshes), len(loaded.Materials))
	}
}

func TestExtrude2DValidationErrors(t *testing.T) {
	cases := []Extrude2DOptions{
		{Preset: "nonexistent"},
		{Points: "0,0;1,0"},
		{Points: "0,0;1,0;2,0"},
		{Points: "bad"},
		{Depth: -0.1},
		{Bevel: -0.01, BevelSet: true},
		{Scale: -1},
		{Axis: "x"},
		{Color: "nothex"},
		{Emissive: "#12"},
		{Metallic: 1.5, MetallicSet: true},
		{Roughness: -0.2, RoughnessSet: true},
	}
	for i, tc := range cases {
		if _, _, err := GenerateExtrude2D(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
