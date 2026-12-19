package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildRollercoasterAllPresets(t *testing.T) {
	presets := MeshRollercoasterPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d (%v)", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshRollercoasterOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshRollercoaster(opts)
			if err != nil {
				t.Fatalf("BuildMeshRollercoaster(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 4.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildRollercoasterOptionsAndCars(t *testing.T) {
	noCars := DefaultMeshRollercoasterOptions()
	noCars.Preset = "loop"
	noCars.Cars = 0
	_, repNoCars, err := BuildMeshRollercoaster(noCars)
	if err != nil {
		t.Fatalf("noCars: %v", err)
	}
	// With cars=0 on non-cyberpunk preset, only rails, supports, footers (3 submeshes).
	if repNoCars.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes with cars=0 on loop, got %d", repNoCars.Submeshes)
	}

	withCars := noCars
	withCars.Cars = 6
	_, repWithCars, err := BuildMeshRollercoaster(withCars)
	if err != nil {
		t.Fatalf("withCars: %v", err)
	}
	if repWithCars.Submeshes != 5 || repWithCars.Triangles <= repNoCars.Triangles {
		t.Fatalf("expected cars to add submeshes and triangles: with=(%d,%d) without=(%d,%d)",
			repWithCars.Submeshes, repWithCars.Triangles, repNoCars.Submeshes, repNoCars.Triangles)
	}

	// Cyberpunk with cars=0 still has emissive neon track rails.
	cyberNoCars := DefaultMeshRollercoasterOptions()
	cyberNoCars.Preset = "cyberpunk"
	cyberNoCars.Cars = 0
	_, repCyberNoCars, err := BuildMeshRollercoaster(cyberNoCars)
	if err != nil {
		t.Fatalf("cyberNoCars: %v", err)
	}
	if !repCyberNoCars.HasEmissive || repCyberNoCars.Submeshes != 4 {
		t.Fatalf("expected cyberpunk cars=0 to keep emissive rails (4 submeshes), got submeshes=%d emissive=%t",
			repCyberNoCars.Submeshes, repCyberNoCars.HasEmissive)
	}

	// Higher segments and supports increase triangle count.
	coarse := DefaultMeshRollercoasterOptions()
	coarse.Preset = "wooden"
	coarse.Segments = 32
	coarse.Supports = 4
	_, repCoarse, err := BuildMeshRollercoaster(coarse)
	if err != nil {
		t.Fatalf("coarse wooden: %v", err)
	}

	dense := coarse
	dense.Segments = 128
	dense.Supports = 12
	_, repDense, err := BuildMeshRollercoaster(dense)
	if err != nil {
		t.Fatalf("dense wooden: %v", err)
	}
	if repDense.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected dense wooden coaster to have more triangles: dense=%d coarse=%d",
			repDense.Triangles, repCoarse.Triangles)
	}
}

func TestBuildRollercoasterDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "coaster_a.glb")
	outB := filepath.Join(dir, "coaster_b.glb")
	outC := filepath.Join(dir, "coaster_c.glb")

	opts := DefaultMeshRollercoasterOptions()
	opts.Preset = "cyberpunk"
	opts.RailColor = "#1a1f2c"
	opts.SupportColor = "#141822"
	opts.CarColor = "#202838"
	opts.FooterColor = "#303640"
	opts.LightColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshRollercoasterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRollercoasterGLB A: %v", err)
	}
	repB, err := WriteMeshRollercoasterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRollercoasterGLB B: %v", err)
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
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != len(bytesA) {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Different seed produces distinct deterministic geometry.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshRollercoasterGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshRollercoasterGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB output")
	}
}

func TestBuildRollercoasterValidation(t *testing.T) {
	badCases := []struct {
		name string
		edit func(*MeshRollercoasterOptions)
	}{
		{"badPreset", func(o *MeshRollercoasterOptions) { o.Preset = "monorail" }},
		{"zeroLength", func(o *MeshRollercoasterOptions) { o.Length = 0 }},
		{"negHeight", func(o *MeshRollercoasterOptions) { o.Height = -2 }},
		{"nanLoopRadius", func(o *MeshRollercoasterOptions) { o.LoopRadius = math.NaN() }},
		{"zeroTrackWidth", func(o *MeshRollercoasterOptions) { o.TrackWidth = 0 }},
		{"negCars", func(o *MeshRollercoasterOptions) { o.Cars = -1 }},
		{"tooManyCars", func(o *MeshRollercoasterOptions) { o.Cars = 13 }},
		{"tooFewSupports", func(o *MeshRollercoasterOptions) { o.Supports = 1 }},
		{"tooManySupports", func(o *MeshRollercoasterOptions) { o.Supports = 33 }},
		{"tooFewSegments", func(o *MeshRollercoasterOptions) { o.Segments = 16 }},
		{"tooManySegments", func(o *MeshRollercoasterOptions) { o.Segments = 300 }},
		{"badRailColor", func(o *MeshRollercoasterOptions) { o.RailColor = "red" }},
		{"badSupportColor", func(o *MeshRollercoasterOptions) { o.SupportColor = "#12345" }},
		{"badCarColor", func(o *MeshRollercoasterOptions) { o.CarColor = "#zzzzzz" }},
		{"badFooterColor", func(o *MeshRollercoasterOptions) { o.FooterColor = "#12" }},
		{"badLightColor", func(o *MeshRollercoasterOptions) { o.LightColor = "nope" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRollercoasterOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshRollercoaster(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRollercoasterGLB("", DefaultMeshRollercoasterOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
