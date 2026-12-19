package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHovercraftAllPresets(t *testing.T) {
	presets := []string{"military", "rescue", "swamp", "ferry", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshHovercraftOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshHovercraft(opts)
			if err != nil {
				t.Fatalf("BuildMeshHovercraft(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 0.05 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], rep.Height)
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", preset, pi, i, p)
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

func TestBuildHovercraftParametersAndScaling(t *testing.T) {
	// Increasing fanCount adds geometry.
	oneFan := DefaultMeshHovercraftOptions()
	oneFan.Preset = "rescue"
	oneFan.FanCount = 1
	_, rep1, err := BuildMeshHovercraft(oneFan)
	if err != nil {
		t.Fatalf("1 fan: %v", err)
	}

	fourFans := oneFan
	fourFans.FanCount = 4
	_, rep4, err := BuildMeshHovercraft(fourFans)
	if err != nil {
		t.Fatalf("4 fans: %v", err)
	}
	if rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected 4 fans to yield more triangles than 1 fan: 4=%d 1=%d", rep4.Triangles, rep1.Triangles)
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshHovercraftOptions()
	coarse.Preset = "ferry"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshHovercraft(coarse)
	if err != nil {
		t.Fatalf("coarse ferry: %v", err)
	}
	fine := coarse
	fine.Segments = 36
	_, repFine, err := BuildMeshHovercraft(fine)
	if err != nil {
		t.Fatalf("fine ferry: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Custom dimensions propagate to bounds.
	custom := DefaultMeshHovercraftOptions()
	custom.Preset = "military"
	custom.Length = 18.0
	custom.Width = 9.0
	custom.Height = 4.2
	custom.SkirtHeight = 1.1
	_, repCustom, err := BuildMeshHovercraft(custom)
	if err != nil {
		t.Fatalf("custom military: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 || math.Abs(repCustom.BoundsMax[1]-4.2) > 0.05 {
		t.Fatalf("custom height bounds mismatch: min=%v max=%v", repCustom.BoundsMin, repCustom.BoundsMax)
	}
}

func TestBuildHovercraftDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "craft_a.glb")
	outB := filepath.Join(dir, "craft_b.glb")
	outC := filepath.Join(dir, "craft_c.glb")

	opts := DefaultMeshHovercraftOptions()
	opts.Preset = "scifi"
	opts.HullColor = "#a88f70"
	opts.SkirtColor = "#1f2329"
	opts.GlassColor = "#102030"
	opts.AccentColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshHovercraftGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHovercraftGLB A: %v", err)
	}
	repB, err := WriteMeshHovercraftGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHovercraftGLB B: %v", err)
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
	if _, err := WriteMeshHovercraftGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHovercraftGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildHovercraftValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHovercraftOptions)
	}{
		{"bad preset", func(o *MeshHovercraftOptions) { o.Preset = "submarine" }},
		{"neg length", func(o *MeshHovercraftOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshHovercraftOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshHovercraftOptions) { o.Width = -2 }},
		{"inf height", func(o *MeshHovercraftOptions) { o.Height = math.Inf(1) }},
		{"neg skirt", func(o *MeshHovercraftOptions) { o.SkirtHeight = -0.1 }},
		{"too tall skirt", func(o *MeshHovercraftOptions) { o.Height = 3.0; o.SkirtHeight = 2.5 }},
		{"low fans", func(o *MeshHovercraftOptions) { o.FanCount = -1 }},
		{"high fans", func(o *MeshHovercraftOptions) { o.FanCount = 5 }},
		{"low segments", func(o *MeshHovercraftOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshHovercraftOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshHovercraftOptions) { o.HullColor = "gray" }},
		{"bad skirt color", func(o *MeshHovercraftOptions) { o.SkirtColor = "#12345" }},
		{"bad glass color", func(o *MeshHovercraftOptions) { o.GlassColor = "zzzzzz" }},
		{"bad accent color", func(o *MeshHovercraftOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHovercraftOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHovercraft(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHovercraftGLB("   ", DefaultMeshHovercraftOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
