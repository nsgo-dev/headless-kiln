package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildFirestationAllPresets(t *testing.T) {
	presets := []string{"brick", "modern", "rural", "airport", "victorian"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			w, d, h, bays, th := MeshFirestationPresetDefaults(preset)
			opts := DefaultMeshFirestationOptions()
			opts.Preset = preset
			opts.Width = w
			opts.Depth = d
			opts.Height = h
			opts.Bays = bays
			opts.TowerHeight = th

			built, rep, err := BuildMeshFirestation(opts)
			if err != nil {
				t.Fatalf("BuildMeshFirestation(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Bays != bays {
				t.Fatalf("got bays %d, want %d", rep.Bays, bays)
			}
			if rep.Submeshes != 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 7 {
				t.Fatalf("expected 7 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < h-0.1 {
				t.Fatalf("%s boundsMax.Y=%v unexpectedly below building height %v", preset, rep.BoundsMax[1], h)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected emissive light material", preset)
			}
		})
	}
}

func TestBuildFirestationParameters(t *testing.T) {
	// More bays increases triangle count.
	oneBay := DefaultMeshFirestationOptions()
	oneBay.Preset = "modern"
	oneBay.Bays = 1
	_, repOne, err := BuildMeshFirestation(oneBay)
	if err != nil {
		t.Fatalf("1 bay: %v", err)
	}
	fourBays := oneBay
	fourBays.Bays = 4
	_, repFour, err := BuildMeshFirestation(fourBays)
	if err != nil {
		t.Fatalf("4 bays: %v", err)
	}
	if repFour.Triangles <= repOne.Triangles {
		t.Fatalf("expected 4 bays to have more triangles than 1 bay: 4=%d 1=%d", repFour.Triangles, repOne.Triangles)
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshFirestationOptions()
	coarse.Preset = "brick"
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshFirestation(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshFirestation(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// TowerHeight changes vertical bounds.
	tall := DefaultMeshFirestationOptions()
	tall.Preset = "brick"
	tall.TowerHeight = 20.0
	_, repTall, err := BuildMeshFirestation(tall)
	if err != nil {
		t.Fatalf("tall tower: %v", err)
	}
	if math.Abs(repTall.BoundsMax[1]-20.0) > 0.1 {
		t.Fatalf("expected tall tower boundsMax.Y near 20.0, got %v", repTall.BoundsMax[1])
	}

	// DoorOpen changes generated door geometry.
	closed := DefaultMeshFirestationOptions()
	closed.Preset = "modern"
	closed.DoorOpen = 0.0
	_, repClosed, err := BuildMeshFirestation(closed)
	if err != nil {
		t.Fatalf("closed door: %v", err)
	}
	opened := closed
	opened.DoorOpen = 0.85
	_, repOpened, err := BuildMeshFirestation(opened)
	if err != nil {
		t.Fatalf("opened door: %v", err)
	}
	if repClosed.Triangles == repOpened.Triangles {
		t.Fatalf("expected modern overhead door open state to change geometry: closed=%d opened=%d", repClosed.Triangles, repOpened.Triangles)
	}
}

func TestBuildFirestationDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "station_a.glb")
	outB := filepath.Join(dir, "station_b.glb")
	outC := filepath.Join(dir, "station_c.glb")

	opts := DefaultMeshFirestationOptions()
	opts.Preset = "victorian"
	opts.Width = 14.0
	opts.Depth = 12.0
	opts.Height = 9.0
	opts.Bays = 2
	opts.TowerHeight = 14.5
	opts.DoorOpen = 0.4
	opts.WallColor = "#92382b"
	opts.DoorColor = "#c41e18"
	opts.TrimColor = "#c07855"
	opts.RoofColor = "#343038"
	opts.LightColor = "#ffbb44"
	opts.Seed = 19

	repA, err := WriteMeshFirestationGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFirestationGLB A: %v", err)
	}
	repB, err := WriteMeshFirestationGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFirestationGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Different seed produces distinct deterministic GLB bytes.
	optsDiff := opts
	optsDiff.Seed = 77
	if _, err := WriteMeshFirestationGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshFirestationGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Round-trip through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildFirestationValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshFirestationOptions)
	}{
		{"bad preset", func(o *MeshFirestationOptions) { o.Preset = "castle" }},
		{"neg width", func(o *MeshFirestationOptions) { o.Width = -1 }},
		{"nan width", func(o *MeshFirestationOptions) { o.Width = math.NaN() }},
		{"neg depth", func(o *MeshFirestationOptions) { o.Depth = -2 }},
		{"inf height", func(o *MeshFirestationOptions) { o.Height = math.Inf(1) }},
		{"too many bays", func(o *MeshFirestationOptions) { o.Bays = 7 }},
		{"neg bays", func(o *MeshFirestationOptions) { o.Bays = -1 }},
		{"neg tower height", func(o *MeshFirestationOptions) { o.TowerHeight = -3 }},
		{"door open < 0", func(o *MeshFirestationOptions) { o.DoorOpen = -0.1 }},
		{"door open > 1", func(o *MeshFirestationOptions) { o.DoorOpen = 1.2 }},
		{"low segments", func(o *MeshFirestationOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshFirestationOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshFirestationOptions) { o.WallColor = "red" }},
		{"bad door color", func(o *MeshFirestationOptions) { o.DoorColor = "#12345" }},
		{"bad trim color", func(o *MeshFirestationOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad roof color", func(o *MeshFirestationOptions) { o.RoofColor = "gray" }},
		{"bad light color", func(o *MeshFirestationOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFirestationOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshFirestation(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFirestationGLB("   ", DefaultMeshFirestationOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
