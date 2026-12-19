package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildGymAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
		wantEmissive bool
	}{
		{"powerrack", 5, false},
		{"cable", 5, false},
		{"dumbbells", 4, false},
		{"calisthenics", 5, false},
		{"cardio", 6, true},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGymOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshGym(opts)
			if err != nil {
				t.Fatalf("BuildMeshGym(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=%d submeshes for %s, got %d", tc.minSubmeshes, tc.name, rep.Submeshes)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("%s HasEmissive=%v, want %v", tc.name, rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.name, rep.BoundsMax)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
			}
			if foundEmissive != tc.wantEmissive {
				t.Fatalf("%s material emissive=%v, want %v", tc.name, foundEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestBuildGymOptionsAndBench(t *testing.T) {
	// Bench toggle changes geometry and pad submesh on powerrack.
	withBench := DefaultMeshGymOptions()
	withBench.Preset = "powerrack"
	withBench.Bench = true
	_, repWith, err := BuildMeshGym(withBench)
	if err != nil {
		t.Fatalf("with bench: %v", err)
	}

	noBench := withBench
	noBench.Bench = false
	_, repNo, err := BuildMeshGym(noBench)
	if err != nil {
		t.Fatalf("without bench: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected bench to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}
	if repWith.Submeshes <= repNo.Submeshes {
		t.Fatalf("expected bench to add leather pad submesh: with=%d without=%d", repWith.Submeshes, repNo.Submeshes)
	}

	// Plates option scales bumper plate geometry on powerrack and dumbbell count on dumbbells.
	loaded := withBench
	loaded.Plates = 6
	_, repLoaded, err := BuildMeshGym(loaded)
	if err != nil {
		t.Fatalf("loaded plates: %v", err)
	}
	emptyBar := withBench
	emptyBar.Plates = 0
	_, repEmpty, err := BuildMeshGym(emptyBar)
	if err != nil {
		t.Fatalf("empty plates: %v", err)
	}
	if repLoaded.Triangles <= repEmpty.Triangles {
		t.Fatalf("expected more plates to add triangles: loaded=%d empty=%d", repLoaded.Triangles, repEmpty.Triangles)
	}

	// Segments option scales radial tessellation.
	fine := DefaultMeshGymOptions()
	fine.Preset = "cardio"
	fine.Segments = 32
	_, repFine, err := BuildMeshGym(fine)
	if err != nil {
		t.Fatalf("fine cardio: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshGym(coarse)
	if err != nil {
		t.Fatalf("coarse cardio: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildGymDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gym_a.glb")
	outB := filepath.Join(dir, "gym_b.glb")
	outC := filepath.Join(dir, "gym_c.glb")

	opts := DefaultMeshGymOptions()
	opts.Preset = "powerrack"
	opts.FrameColor = "#20242a"
	opts.ChromeColor = "#dcdfe5"
	opts.RubberColor = "#16181c"
	opts.PadColor = "#8c1d22"
	opts.AccentColor = "#e03131"
	opts.Seed = 42

	repA, err := WriteMeshGymGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGymGLB A: %v", err)
	}
	repB, err := WriteMeshGymGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGymGLB B: %v", err)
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
	if _, err := WriteMeshGymGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGymGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildGymValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGymOptions)
	}{
		{"bad preset", func(o *MeshGymOptions) { o.Preset = "sauna" }},
		{"zero width", func(o *MeshGymOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshGymOptions) { o.Depth = -1 }},
		{"nan height", func(o *MeshGymOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshGymOptions) { o.Height = math.Inf(1) }},
		{"neg plates", func(o *MeshGymOptions) { o.Plates = -1 }},
		{"high plates", func(o *MeshGymOptions) { o.Plates = 9 }},
		{"low segments", func(o *MeshGymOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshGymOptions) { o.Segments = 65 }},
		{"bad frame color", func(o *MeshGymOptions) { o.FrameColor = "black" }},
		{"bad chrome color", func(o *MeshGymOptions) { o.ChromeColor = "#12345" }},
		{"bad rubber color", func(o *MeshGymOptions) { o.RubberColor = "#zzzzzz" }},
		{"bad pad color", func(o *MeshGymOptions) { o.PadColor = "red" }},
		{"bad accent color", func(o *MeshGymOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGymOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGym(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGymGLB("   ", DefaultMeshGymOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
