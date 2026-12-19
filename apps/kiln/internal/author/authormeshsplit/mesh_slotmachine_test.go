package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSlotmachineAllPresets(t *testing.T) {
	presets := []string{"vegas", "modern", "antique", "pachinko", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSlotmachineOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSlotmachine(opts)
			if err != nil {
				t.Fatalf("BuildMeshSlotmachine(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 2e-2 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material", preset)
			}
		})
	}
}

func TestBuildSlotmachineOptions(t *testing.T) {
	// Stool adds geometry and extends +Z bounds.
	noStool := DefaultMeshSlotmachineOptions()
	noStool.Preset = "modern"
	noStool.Stool = false
	_, repNoStool, err := BuildMeshSlotmachine(noStool)
	if err != nil {
		t.Fatalf("modern no stool: %v", err)
	}

	withStool := noStool
	withStool.Stool = true
	_, repStool, err := BuildMeshSlotmachine(withStool)
	if err != nil {
		t.Fatalf("modern with stool: %v", err)
	}
	if repStool.Vertices <= repNoStool.Vertices || repStool.Triangles <= repNoStool.Triangles {
		t.Fatalf("expected stool to add geometry: with=(%d,%d) without=(%d,%d)",
			repStool.Vertices, repStool.Triangles, repNoStool.Vertices, repNoStool.Triangles)
	}
	if repStool.BoundsMax[2] <= repNoStool.BoundsMax[2] {
		t.Fatalf("expected stool to extend +Z bounds: with=%v without=%v", repStool.BoundsMax[2], repNoStool.BoundsMax[2])
	}

	// More reels adds geometry.
	threeReels := DefaultMeshSlotmachineOptions()
	threeReels.Reels = 3
	_, rep3, err := BuildMeshSlotmachine(threeReels)
	if err != nil {
		t.Fatalf("3 reels: %v", err)
	}
	fiveReels := threeReels
	fiveReels.Reels = 5
	_, rep5, err := BuildMeshSlotmachine(fiveReels)
	if err != nil {
		t.Fatalf("5 reels: %v", err)
	}
	if rep5.Triangles <= rep3.Triangles {
		t.Fatalf("expected 5 reels to yield more triangles than 3: 5=%d 3=%d", rep5.Triangles, rep3.Triangles)
	}

	// Lever angle changes geometry bounds/positions.
	upright := DefaultMeshSlotmachineOptions()
	upright.LeverAngle = 0
	_, repUp, err := BuildMeshSlotmachine(upright)
	if err != nil {
		t.Fatalf("lever 0: %v", err)
	}
	pulled := upright
	pulled.LeverAngle = 65
	_, repPulled, err := BuildMeshSlotmachine(pulled)
	if err != nil {
		t.Fatalf("lever 65: %v", err)
	}
	if repPulled.BoundsMax[2] <= repUp.BoundsMax[2] {
		t.Fatalf("expected pulled lever to extend +Z bounds: pulled=%v upright=%v", repPulled.BoundsMax[2], repUp.BoundsMax[2])
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshSlotmachineOptions()
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshSlotmachine(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshSlotmachine(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildSlotmachineDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "slot_a.glb")
	outB := filepath.Join(dir, "slot_b.glb")
	outC := filepath.Join(dir, "slot_c.glb")

	opts := DefaultMeshSlotmachineOptions()
	opts.Preset = "cyberpunk"
	opts.Reels = 4
	opts.Stool = true
	opts.CabinetColor = "#101420"
	opts.ChromeColor = "#8896a8"
	opts.ReelColor = "#0a101c"
	opts.NeonAColor = "#00f0ff"
	opts.NeonBColor = "#ff20b0"
	opts.Seed = 42

	repA, err := WriteMeshSlotmachineGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSlotmachineGLB A: %v", err)
	}
	repB, err := WriteMeshSlotmachineGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSlotmachineGLB B: %v", err)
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
	if _, err := WriteMeshSlotmachineGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSlotmachineGLB C: %v", err)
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
	if len(g.Materials) < 6 {
		t.Fatalf("expected >=6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildSlotmachineValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSlotmachineOptions)
	}{
		{"bad preset", func(o *MeshSlotmachineOptions) { o.Preset = "roulette" }},
		{"zero width", func(o *MeshSlotmachineOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshSlotmachineOptions) { o.Depth = -0.2 }},
		{"nan height", func(o *MeshSlotmachineOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshSlotmachineOptions) { o.Height = math.Inf(1) }},
		{"low reels", func(o *MeshSlotmachineOptions) { o.Reels = 0 }},
		{"high reels", func(o *MeshSlotmachineOptions) { o.Reels = 6 }},
		{"low lever angle", func(o *MeshSlotmachineOptions) { o.LeverAngle = -20 }},
		{"high lever angle", func(o *MeshSlotmachineOptions) { o.LeverAngle = 80 }},
		{"low segments", func(o *MeshSlotmachineOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSlotmachineOptions) { o.Segments = 65 }},
		{"bad cabinet color", func(o *MeshSlotmachineOptions) { o.CabinetColor = "red" }},
		{"bad chrome color", func(o *MeshSlotmachineOptions) { o.ChromeColor = "#12345" }},
		{"bad reel color", func(o *MeshSlotmachineOptions) { o.ReelColor = "zzzzzz" }},
		{"bad neonA color", func(o *MeshSlotmachineOptions) { o.NeonAColor = "#fff" }},
		{"bad neonB color", func(o *MeshSlotmachineOptions) { o.NeonBColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSlotmachineOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSlotmachine(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSlotmachineGLB("   ", DefaultMeshSlotmachineOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
