package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildWarehouseAllPresets(t *testing.T) {
	presets := []string{"logistics", "brick", "quonset", "sawtooth", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshWarehouseOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshWarehouse(opts)
			if err != nil {
				t.Fatalf("BuildMeshWarehouse(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
			}

			foundAccentEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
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
				if part.Material.Name == "warehouse_accent" &&
					(part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0) {
					foundAccentEmissive = true
				}
			}
			if preset == "scifi" && !foundAccentEmissive {
				t.Fatalf("scifi preset expected positive emissive on warehouse_accent material")
			}
		})
	}
}

func TestBuildWarehouseParameters(t *testing.T) {
	// More dock bays yields more triangles.
	lowBays := DefaultMeshWarehouseOptions()
	lowBays.Preset = "logistics"
	lowBays.DockBays = 2
	_, repLow, err := BuildMeshWarehouse(lowBays)
	if err != nil {
		t.Fatalf("low bays: %v", err)
	}
	highBays := lowBays
	highBays.DockBays = 6
	_, repHigh, err := BuildMeshWarehouse(highBays)
	if err != nil {
		t.Fatalf("high bays: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more dock bays to yield more triangles: bays6=%d bays2=%d", repHigh.Triangles, repLow.Triangles)
	}

	// Steeper roof pitch increases peak Y on brick and sawtooth presets.
	for _, preset := range []string{"brick", "sawtooth"} {
		flat := DefaultMeshWarehouseOptions()
		flat.Preset = preset
		flat.RoofPitch = 12
		_, repFlat, err := BuildMeshWarehouse(flat)
		if err != nil {
			t.Fatalf("%s flat pitch: %v", preset, err)
		}
		steep := flat
		steep.RoofPitch = 42
		_, repSteep, err := BuildMeshWarehouse(steep)
		if err != nil {
			t.Fatalf("%s steep pitch: %v", preset, err)
		}
		if repSteep.BoundsMax[1] <= repFlat.BoundsMax[1]+0.3 {
			t.Fatalf("%s expected steeper roof pitch to raise peak Y: steep=%v flat=%v",
				preset, repSteep.BoundsMax[1], repFlat.BoundsMax[1])
		}
	}

	// More segments yields more triangles on quonset arch.
	coarse := DefaultMeshWarehouseOptions()
	coarse.Preset = "quonset"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshWarehouse(coarse)
	if err != nil {
		t.Fatalf("coarse quonset: %v", err)
	}
	fine := coarse
	fine.Segments = 36
	_, repFine, err := BuildMeshWarehouse(fine)
	if err != nil {
		t.Fatalf("fine quonset: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// DoorOpen changes generated GLB bytes.
	dir := t.TempDir()
	closedOpts := DefaultMeshWarehouseOptions()
	closedOpts.Preset = "scifi"
	closedOpts.DoorOpen = 0.0
	openOpts := closedOpts
	openOpts.DoorOpen = 0.85

	outClosed := filepath.Join(dir, "closed.glb")
	outOpen := filepath.Join(dir, "open.glb")
	if _, err := WriteMeshWarehouseGLB(outClosed, closedOpts); err != nil {
		t.Fatalf("write closed: %v", err)
	}
	if _, err := WriteMeshWarehouseGLB(outOpen, openOpts); err != nil {
		t.Fatalf("write open: %v", err)
	}
	bClosed, err := os.ReadFile(outClosed)
	if err != nil {
		t.Fatalf("read closed: %v", err)
	}
	bOpen, err := os.ReadFile(outOpen)
	if err != nil {
		t.Fatalf("read open: %v", err)
	}
	if bytes.Equal(bClosed, bOpen) {
		t.Fatalf("expected doorOpen=0.85 to produce distinct GLB bytes from doorOpen=0.0")
	}
}

func TestBuildWarehouseDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "warehouse_a.glb")
	outB := filepath.Join(dir, "warehouse_b.glb")
	outC := filepath.Join(dir, "warehouse_c.glb")

	opts := DefaultMeshWarehouseOptions()
	opts.Preset = "logistics"
	opts.WallColor = "#b0b8c0"
	opts.RoofColor = "#4e5862"
	opts.DoorColor = "#dde2e6"
	opts.TrimColor = "#5e656c"
	opts.AccentColor = "#f5b800"
	opts.Seed = 42

	repA, err := WriteMeshWarehouseGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWarehouseGLB A: %v", err)
	}
	repB, err := WriteMeshWarehouseGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWarehouseGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshWarehouseGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshWarehouseGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildWarehouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshWarehouseOptions)
	}{
		{"bad preset", func(o *MeshWarehouseOptions) { o.Preset = "barn" }},
		{"zero length", func(o *MeshWarehouseOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshWarehouseOptions) { o.Width = -4 }},
		{"nan height", func(o *MeshWarehouseOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshWarehouseOptions) { o.Length = math.Inf(1) }},
		{"low dock bays", func(o *MeshWarehouseOptions) { o.DockBays = 0 }},
		{"high dock bays", func(o *MeshWarehouseOptions) { o.DockBays = 13 }},
		{"low roof pitch", func(o *MeshWarehouseOptions) { o.RoofPitch = 4 }},
		{"high roof pitch", func(o *MeshWarehouseOptions) { o.RoofPitch = 61 }},
		{"neg door open", func(o *MeshWarehouseOptions) { o.DoorOpen = -0.1 }},
		{"high door open", func(o *MeshWarehouseOptions) { o.DoorOpen = 1.1 }},
		{"low segments", func(o *MeshWarehouseOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshWarehouseOptions) { o.Segments = 65 }},
		{"bad wall color", func(o *MeshWarehouseOptions) { o.WallColor = "gray" }},
		{"bad roof color", func(o *MeshWarehouseOptions) { o.RoofColor = "#12345" }},
		{"bad door color", func(o *MeshWarehouseOptions) { o.DoorColor = "#gggggg" }},
		{"bad trim color", func(o *MeshWarehouseOptions) { o.TrimColor = "123456" }},
		{"bad accent color", func(o *MeshWarehouseOptions) { o.AccentColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWarehouseOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshWarehouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWarehouseGLB("   ", DefaultMeshWarehouseOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
