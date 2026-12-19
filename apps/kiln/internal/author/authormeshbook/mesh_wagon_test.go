package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildWagonAllPresets(t *testing.T) {
	presets := []string{
		MeshWagonPresetCovered,
		MeshWagonPresetMerchant,
		MeshWagonPresetVardo,
		MeshWagonPresetPrisoner,
		MeshWagonPresetPeddler,
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshWagonOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshWagon(opts)
			if err != nil {
				t.Fatalf("BuildMeshWagon(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 3 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= 3 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive lantern/window material for %s with cargo=true", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			// Grounded at Y = 0 (wheels touch ground plane).
			if math.Abs(rep.BoundsMin[1]) > 0.02 {
				t.Fatalf("%s not grounded near Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.75 {
				t.Fatalf("%s boundsMax.Y=%v too short for height=%v", preset, rep.BoundsMax[1], rep.Height)
			}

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
			}
		})
	}
}

func TestBuildWagonParametersEffect(t *testing.T) {
	// Cargo toggle reduces geometry.
	withCargo := DefaultMeshWagonOptions()
	withCargo.Preset = MeshWagonPresetMerchant
	withCargo.Cargo = true
	_, repWith, err := BuildMeshWagon(withCargo)
	if err != nil {
		t.Fatalf("with cargo: %v", err)
	}
	noCargo := withCargo
	noCargo.Cargo = false
	_, repNo, err := BuildMeshWagon(noCargo)
	if err != nil {
		t.Fatalf("without cargo: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected cargo=true to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// More spokes and hoops increase triangle count.
	base := DefaultMeshWagonOptions()
	base.Preset = MeshWagonPresetCovered
	base.Hoops = 4
	base.Spokes = 8
	base.Segments = 12
	_, repBase, err := BuildMeshWagon(base)
	if err != nil {
		t.Fatalf("base covered: %v", err)
	}
	detailed := base
	detailed.Hoops = 8
	detailed.Spokes = 16
	detailed.Segments = 24
	_, repDet, err := BuildMeshWagon(detailed)
	if err != nil {
		t.Fatalf("detailed covered: %v", err)
	}
	if repDet.Triangles <= repBase.Triangles {
		t.Fatalf("expected more hoops/spokes/segments to add triangles: det=%d base=%d", repDet.Triangles, repBase.Triangles)
	}
}

func TestBuildWagonDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wagon_a.glb")
	outB := filepath.Join(dir, "wagon_b.glb")
	outC := filepath.Join(dir, "wagon_c.glb")

	opts := DefaultMeshWagonOptions()
	opts.Preset = MeshWagonPresetPeddler
	opts.Length = 3.8
	opts.Width = 1.75
	opts.Height = 2.9
	opts.WheelRadius = 0.60
	opts.WoodColor = "#6a4528"
	opts.CanvasColor = "#d93b30"
	opts.IronColor = "#2c3038"
	opts.AccentColor = "#346878"
	opts.LightColor = "#58f0cc"
	opts.Seed = 42

	repA, err := WriteMeshWagonGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWagonGLB A: %v", err)
	}
	repB, err := WriteMeshWagonGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWagonGLB B: %v", err)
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

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshWagonGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshWagonGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildWagonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshWagonOptions)
	}{
		{"bad preset", func(o *MeshWagonOptions) { o.Preset = "spaceship" }},
		{"neg length", func(o *MeshWagonOptions) { o.Length = -1 }},
		{"huge length", func(o *MeshWagonOptions) { o.Length = 20 }},
		{"small width", func(o *MeshWagonOptions) { o.Width = 0.2 }},
		{"small height", func(o *MeshWagonOptions) { o.Height = 0.4 }},
		{"huge wheel", func(o *MeshWagonOptions) { o.WheelRadius = 1.1; o.Height = 1.5 }},
		{"low hoops", func(o *MeshWagonOptions) { o.Hoops = 2 }},
		{"high hoops", func(o *MeshWagonOptions) { o.Hoops = 13 }},
		{"low spokes", func(o *MeshWagonOptions) { o.Spokes = 5 }},
		{"high spokes", func(o *MeshWagonOptions) { o.Spokes = 21 }},
		{"low segments", func(o *MeshWagonOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshWagonOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshWagonOptions) { o.WoodColor = "brown" }},
		{"bad canvas color", func(o *MeshWagonOptions) { o.CanvasColor = "#12345" }},
		{"bad iron color", func(o *MeshWagonOptions) { o.IronColor = "zzz" }},
		{"bad accent color", func(o *MeshWagonOptions) { o.AccentColor = "#gggggg" }},
		{"bad light color", func(o *MeshWagonOptions) { o.LightColor = "warm" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWagonOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshWagon(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWagonGLB("   ", DefaultMeshWagonOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
