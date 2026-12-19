package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildPinballAllPresets(t *testing.T) {
	presets := []string{"arcade", "retro", "scifi", "horror", "tabletop"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPinballOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPinball(opts)
			if err != nil {
				t.Fatalf("BuildMeshPinball(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 5e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], rep.Height)
			}

			foundGlass := false
			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.AlphaMode == render3d.AlphaBlend {
					foundGlass = true
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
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
			if !foundGlass {
				t.Fatalf("%s missing translucent glass material", preset)
			}
			if !foundEmissive {
				t.Fatalf("%s missing emissive material", preset)
			}
		})
	}
}

func TestBuildPinballParameters(t *testing.T) {
	// More bumpers yields more geometry.
	fewBumpers := DefaultMeshPinballOptions()
	fewBumpers.Bumpers = 1
	_, repFew, err := BuildMeshPinball(fewBumpers)
	if err != nil {
		t.Fatalf("few bumpers: %v", err)
	}
	manyBumpers := fewBumpers
	manyBumpers.Bumpers = 6
	_, repMany, err := BuildMeshPinball(manyBumpers)
	if err != nil {
		t.Fatalf("many bumpers: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected more bumpers to yield more triangles: 6=%d vs 1=%d", repMany.Triangles, repFew.Triangles)
	}

	// More ramps yields more geometry.
	noRamps := DefaultMeshPinballOptions()
	noRamps.Preset = "scifi"
	noRamps.Ramps = 0
	_, repNoRamps, err := BuildMeshPinball(noRamps)
	if err != nil {
		t.Fatalf("no ramps: %v", err)
	}
	twoRamps := noRamps
	twoRamps.Ramps = 2
	_, repTwoRamps, err := BuildMeshPinball(twoRamps)
	if err != nil {
		t.Fatalf("two ramps: %v", err)
	}
	if repTwoRamps.Triangles <= repNoRamps.Triangles {
		t.Fatalf("expected ramps to add triangles: 2=%d vs 0=%d", repTwoRamps.Triangles, repNoRamps.Triangles)
	}

	// Higher segment count yields more triangles.
	coarse := DefaultMeshPinballOptions()
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshPinball(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	fine := coarse
	fine.Segments = 28
	_, repFine, err := BuildMeshPinball(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: 28=%d vs 8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Custom dimensions and slope are respected.
	custom := DefaultMeshPinballOptions()
	custom.Preset = "horror"
	custom.Length = 1.50
	custom.Width = 0.80
	custom.Height = 2.05
	custom.PlayfieldSlope = 9.0
	_, repCustom, err := BuildMeshPinball(custom)
	if err != nil {
		t.Fatalf("custom dimensions: %v", err)
	}
	if math.Abs(repCustom.BoundsMax[1]-2.05) > 5e-3 {
		t.Fatalf("custom height mismatch: maxY=%v want 2.05", repCustom.BoundsMax[1])
	}
	if repCustom.Length != 1.50 || repCustom.Width != 0.80 || repCustom.PlayfieldSlope != 9.0 {
		t.Fatalf("unexpected custom report fields: %+v", repCustom)
	}
}

func TestBuildPinballDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pinball_a.glb")
	outB := filepath.Join(dir, "pinball_b.glb")
	outC := filepath.Join(dir, "pinball_c.glb")

	opts := DefaultMeshPinballOptions()
	opts.Preset = "arcade"
	opts.CabinetColor = "#203060"
	opts.ChromeColor = "#e0e4e8"
	opts.PlayfieldColor = "#142030"
	opts.NeonAColor = "#ff3399"
	opts.NeonBColor = "#33eeff"
	opts.Seed = 42

	repA, err := WriteMeshPinballGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPinballGLB A: %v", err)
	}
	repB, err := WriteMeshPinballGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPinballGLB B: %v", err)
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
	if _, err := WriteMeshPinballGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPinballGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildPinballValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPinballOptions)
	}{
		{"bad preset", func(o *MeshPinballOptions) { o.Preset = "western" }},
		{"low length", func(o *MeshPinballOptions) { o.Length = 0.1 }},
		{"high length", func(o *MeshPinballOptions) { o.Length = 4.0 }},
		{"nan length", func(o *MeshPinballOptions) { o.Length = math.NaN() }},
		{"low width", func(o *MeshPinballOptions) { o.Width = 0.1 }},
		{"high width", func(o *MeshPinballOptions) { o.Width = 3.0 }},
		{"low height", func(o *MeshPinballOptions) { o.Height = 0.05 }},
		{"high height", func(o *MeshPinballOptions) { o.Height = 4.0 }},
		{"low slope", func(o *MeshPinballOptions) { o.PlayfieldSlope = 1.0 }},
		{"high slope", func(o *MeshPinballOptions) { o.PlayfieldSlope = 25.0 }},
		{"neg bumpers", func(o *MeshPinballOptions) { o.Bumpers = -1 }},
		{"high bumpers", func(o *MeshPinballOptions) { o.Bumpers = 9 }},
		{"neg ramps", func(o *MeshPinballOptions) { o.Ramps = -1 }},
		{"high ramps", func(o *MeshPinballOptions) { o.Ramps = 4 }},
		{"low segments", func(o *MeshPinballOptions) { o.Segments = 6 }},
		{"high segments", func(o *MeshPinballOptions) { o.Segments = 64 }},
		{"bad cabinet color", func(o *MeshPinballOptions) { o.CabinetColor = "blue" }},
		{"bad chrome color", func(o *MeshPinballOptions) { o.ChromeColor = "#123" }},
		{"bad playfield color", func(o *MeshPinballOptions) { o.PlayfieldColor = "#zzzzzz" }},
		{"bad neon-a color", func(o *MeshPinballOptions) { o.NeonAColor = "pink" }},
		{"bad neon-b color", func(o *MeshPinballOptions) { o.NeonBColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPinballOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPinball(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPinballGLB("   ", DefaultMeshPinballOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
