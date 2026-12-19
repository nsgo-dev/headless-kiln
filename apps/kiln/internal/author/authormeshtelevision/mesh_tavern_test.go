package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildTavernAllPresets(t *testing.T) {
	presets := []string{"medieval", "nordic", "saloon", "pirate", "izakaya"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTavernOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTavern(opts)
			if err != nil {
				t.Fatalf("BuildMeshTavern(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.Height {
				t.Fatalf("%s roof should rise above eave height %.2f, got maxY=%.2f", preset, rep.Height, rep.BoundsMax[1])
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive != (math3d.Vec3{}) {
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
			if !foundEmissive {
				t.Fatalf("%s expected emissive window/lantern material", preset)
			}
		})
	}
}

func TestBuildTavernOptions(t *testing.T) {
	base := DefaultMeshTavernOptions()
	base.Preset = "medieval"
	_, repBase, err := BuildMeshTavern(base)
	if err != nil {
		t.Fatalf("base medieval: %v", err)
	}

	noChimney := base
	noChimney.Chimney = false
	_, repNoChimney, err := BuildMeshTavern(noChimney)
	if err != nil {
		t.Fatalf("no chimney: %v", err)
	}
	if repNoChimney.Triangles >= repBase.Triangles {
		t.Fatalf("expected chimney=false to reduce triangles: with=%d without=%d", repBase.Triangles, repNoChimney.Triangles)
	}

	noSign := base
	noSign.Sign = false
	_, repNoSign, err := BuildMeshTavern(noSign)
	if err != nil {
		t.Fatalf("no sign: %v", err)
	}
	if repNoSign.Triangles >= repBase.Triangles {
		t.Fatalf("expected sign=false to reduce triangles: with=%d without=%d", repBase.Triangles, repNoSign.Triangles)
	}

	threeStory := base
	threeStory.Stories = 3
	threeStory.Height = 9.0
	threeStory.RoofPitch = 55.0
	_, repTall, err := BuildMeshTavern(threeStory)
	if err != nil {
		t.Fatalf("three-story medieval: %v", err)
	}
	if repTall.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected 3-story steep tavern to be taller: tall=%v base=%v", repTall.BoundsMax[1], repBase.BoundsMax[1])
	}
	if repTall.Triangles <= repBase.Triangles {
		t.Fatalf("expected 3-story tavern to have more triangles: tall=%d base=%d", repTall.Triangles, repBase.Triangles)
	}

	hiSeg := base
	hiSeg.Segments = 32
	_, repHiSeg, err := BuildMeshTavern(hiSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	if repHiSeg.Triangles <= repBase.Triangles {
		t.Fatalf("expected segments=32 to produce more triangles than 16: %d vs %d", repHiSeg.Triangles, repBase.Triangles)
	}
}

func TestBuildTavernDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tavern_a.glb")
	outB := filepath.Join(dir, "tavern_b.glb")
	outC := filepath.Join(dir, "tavern_c.glb")

	opts := DefaultMeshTavernOptions()
	opts.Preset = "pirate"
	opts.WallColor = "#8a7558"
	opts.TimberColor = "#3c2a1e"
	opts.RoofColor = "#3b4846"
	opts.GlassColor = "#f2c46c"
	opts.GlowColor = "#ff9933"
	opts.Seed = 42

	repA, err := WriteMeshTavernGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTavernGLB A: %v", err)
	}
	repB, err := WriteMeshTavernGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTavernGLB B: %v", err)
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
	if _, err := WriteMeshTavernGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTavernGLB C: %v", err)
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

func TestBuildTavernValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTavernOptions)
	}{
		{"bad preset", func(o *MeshTavernOptions) { o.Preset = "castle" }},
		{"short length", func(o *MeshTavernOptions) { o.Length = 2.0 }},
		{"huge length", func(o *MeshTavernOptions) { o.Length = 40.0 }},
		{"nan length", func(o *MeshTavernOptions) { o.Length = math.NaN() }},
		{"narrow width", func(o *MeshTavernOptions) { o.Width = 2.0 }},
		{"low height", func(o *MeshTavernOptions) { o.Height = 1.5 }},
		{"too many stories", func(o *MeshTavernOptions) { o.Stories = 4 }},
		{"neg stories", func(o *MeshTavernOptions) { o.Stories = -1 }},
		{"flat roof", func(o *MeshTavernOptions) { o.RoofPitch = 5.0 }},
		{"steep roof", func(o *MeshTavernOptions) { o.RoofPitch = 75.0 }},
		{"low segments", func(o *MeshTavernOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshTavernOptions) { o.Segments = 64 }},
		{"bad wall color", func(o *MeshTavernOptions) { o.WallColor = "beige" }},
		{"bad timber color", func(o *MeshTavernOptions) { o.TimberColor = "#12345" }},
		{"bad roof color", func(o *MeshTavernOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshTavernOptions) { o.GlassColor = "amber" }},
		{"bad glow color", func(o *MeshTavernOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTavernOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTavern(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTavernGLB("   ", DefaultMeshTavernOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
