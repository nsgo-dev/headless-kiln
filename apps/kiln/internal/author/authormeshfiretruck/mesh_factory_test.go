package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildFactoryAllPresets(t *testing.T) {
	presets := []string{"brick", "foundry", "assembly", "chemical", "steampunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshFactoryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshFactory(opts)
			if err != nil {
				t.Fatalf("BuildMeshFactory(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.StackHeight-0.5 {
				t.Fatalf("%s stack height too low: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.StackHeight-0.5)
			}

			foundEmissive := false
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
				if part.Material.Name == "factory_accent" &&
					(part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0) {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected emissive factory_accent material", preset)
			}
		})
	}
}

func TestBuildFactoryParametricControls(t *testing.T) {
	noStacks := DefaultMeshFactoryOptions()
	noStacks.Preset = "brick"
	noStacks.Stacks = 0
	_, repNoStacks, err := BuildMeshFactory(noStacks)
	if err != nil {
		t.Fatalf("no stacks: %v", err)
	}

	threeStacks := noStacks
	threeStacks.Stacks = 3
	threeStacks.StackHeight = 28.0
	_, repThreeStacks, err := BuildMeshFactory(threeStacks)
	if err != nil {
		t.Fatalf("three stacks: %v", err)
	}
	if repThreeStacks.Triangles <= repNoStacks.Triangles {
		t.Fatalf("expected stacks to add geometry: 3 stacks=%d tris vs 0 stacks=%d tris",
			repThreeStacks.Triangles, repNoStacks.Triangles)
	}
	if repThreeStacks.BoundsMax[1] < 28.0 {
		t.Fatalf("expected stack height >= 28.0, got %v", repThreeStacks.BoundsMax[1])
	}

	fewBays := DefaultMeshFactoryOptions()
	fewBays.Preset = "foundry"
	fewBays.Bays = 2
	fewBays.Segments = 8
	_, repFew, err := BuildMeshFactory(fewBays)
	if err != nil {
		t.Fatalf("few bays: %v", err)
	}

	manyBays := fewBays
	manyBays.Bays = 8
	manyBays.Segments = 24
	_, repMany, err := BuildMeshFactory(manyBays)
	if err != nil {
		t.Fatalf("many bays: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected more bays/segments to yield more triangles: %d vs %d", repMany.Triangles, repFew.Triangles)
	}
}

func TestBuildFactoryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "factory_a.glb")
	outB := filepath.Join(dir, "factory_b.glb")
	outC := filepath.Join(dir, "factory_c.glb")

	opts := DefaultMeshFactoryOptions()
	opts.Preset = "steampunk"
	opts.WallColor = "#7a3828"
	opts.RoofColor = "#346858"
	opts.MetalColor = "#c09040"
	opts.GlassColor = "#7299a0"
	opts.AccentColor = "#ffaa22"
	opts.Seed = 42

	repA, err := WriteMeshFactoryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFactoryGLB A: %v", err)
	}
	repB, err := WriteMeshFactoryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFactoryGLB B: %v", err)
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
	if _, err := WriteMeshFactoryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshFactoryGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildFactoryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshFactoryOptions)
	}{
		{"bad preset", func(o *MeshFactoryOptions) { o.Preset = "castle" }},
		{"zero length", func(o *MeshFactoryOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshFactoryOptions) { o.Width = -4 }},
		{"nan height", func(o *MeshFactoryOptions) { o.Height = math.NaN() }},
		{"inf stack height", func(o *MeshFactoryOptions) { o.StackHeight = math.Inf(1) }},
		{"neg stacks", func(o *MeshFactoryOptions) { o.Stacks = -1 }},
		{"too many stacks", func(o *MeshFactoryOptions) { o.Stacks = 9 }},
		{"too few bays", func(o *MeshFactoryOptions) { o.Bays = 1 }},
		{"too many bays", func(o *MeshFactoryOptions) { o.Bays = 13 }},
		{"low segments", func(o *MeshFactoryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshFactoryOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshFactoryOptions) { o.WallColor = "red" }},
		{"bad roof color", func(o *MeshFactoryOptions) { o.RoofColor = "#12345" }},
		{"bad metal color", func(o *MeshFactoryOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshFactoryOptions) { o.GlassColor = "123" }},
		{"bad accent color", func(o *MeshFactoryOptions) { o.AccentColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFactoryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshFactory(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFactoryGLB("   ", DefaultMeshFactoryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
