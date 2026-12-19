package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSkateboardAllPresets(t *testing.T) {
	presets := []string{"street", "longboard", "retro", "electric", "hoverboard"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSkateboardOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSkateboard(opts)
			if err != nil {
				t.Fatalf("BuildMeshSkateboard(%s): %v", preset, err)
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
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Length*0.95 || spanX > rep.Length*1.30 {
				t.Fatalf("%s length span mismatch: spanX=%.4f, rep.Length=%.4f", preset, spanX, rep.Length)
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
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					hasEmissive = true
				}
			}

			if preset == "hoverboard" && !hasEmissive {
				t.Fatalf("hoverboard expected emissive repulsor/trim materials, got none")
			}
			if preset != "hoverboard" && hasEmissive {
				t.Fatalf("%s expected no emissive materials, but found emissive", preset)
			}
		})
	}
}

func TestBuildSkateboardParametersAndSegments(t *testing.T) {
	base := DefaultMeshSkateboardOptions()
	base.Preset = "street"
	base.Segments = 10
	_, repCoarse, err := BuildMeshSkateboard(base)
	if err != nil {
		t.Fatalf("coarse street: %v", err)
	}

	fine := base
	fine.Segments = 32
	fine.Length = 0.92
	fine.Width = 0.24
	fine.KickAngle = 26
	fine.WheelRadius = 0.035
	fine.TruckHeight = 0.070
	_, repFine, err := BuildMeshSkateboard(fine)
	if err != nil {
		t.Fatalf("fine street: %v", err)
	}

	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
	if repFine.BoundsMax[0]-repFine.BoundsMin[0] <= repCoarse.BoundsMax[0]-repCoarse.BoundsMin[0] {
		t.Fatalf("expected longer deck to increase X bounds: fine=%v coarse=%v", repFine.BoundsMax, repCoarse.BoundsMax)
	}
	if repFine.BoundsMax[1] <= repCoarse.BoundsMax[1] {
		t.Fatalf("expected taller trucks/wheels/kick to increase Y height: fine=%.4f coarse=%.4f",
			repFine.BoundsMax[1], repCoarse.BoundsMax[1])
	}
}

func TestBuildSkateboardDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "board_a.glb")
	outB := filepath.Join(dir, "board_b.glb")
	outC := filepath.Join(dir, "board_c.glb")

	opts := DefaultMeshSkateboardOptions()
	opts.Preset = "electric"
	opts.DeckColor = "#1f2328"
	opts.GripColor = "#101214"
	opts.TruckColor = "#606872"
	opts.WheelColor = "#181a1c"
	opts.AccentColor = "#ff8800"
	opts.Seed = 42

	repA, err := WriteMeshSkateboardGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSkateboardGLB A: %v", err)
	}
	repB, err := WriteMeshSkateboardGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSkateboardGLB B: %v", err)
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
	optsDiff.Seed = 1337
	if _, err := WriteMeshSkateboardGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSkateboardGLB C: %v", err)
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

func TestBuildSkateboardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSkateboardOptions)
	}{
		{"bad preset", func(o *MeshSkateboardOptions) { o.Preset = "surfboard" }},
		{"neg length", func(o *MeshSkateboardOptions) { o.Length = -0.5 }},
		{"tiny length", func(o *MeshSkateboardOptions) { o.Length = 0.10 }},
		{"nan length", func(o *MeshSkateboardOptions) { o.Length = math.NaN() }},
		{"inf width", func(o *MeshSkateboardOptions) { o.Width = math.Inf(1) }},
		{"tiny width", func(o *MeshSkateboardOptions) { o.Width = 0.02 }},
		{"thick deck", func(o *MeshSkateboardOptions) { o.Thickness = 0.25 }},
		{"high kick", func(o *MeshSkateboardOptions) { o.KickAngle = 60 }},
		{"neg kick", func(o *MeshSkateboardOptions) { o.KickAngle = -5 }},
		{"huge wheel", func(o *MeshSkateboardOptions) { o.WheelRadius = 0.50 }},
		{"huge truck", func(o *MeshSkateboardOptions) { o.TruckHeight = 0.50 }},
		{"low segments", func(o *MeshSkateboardOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshSkateboardOptions) { o.Segments = 128 }},
		{"bad deck color", func(o *MeshSkateboardOptions) { o.DeckColor = "maple" }},
		{"bad grip color", func(o *MeshSkateboardOptions) { o.GripColor = "#12345" }},
		{"bad truck color", func(o *MeshSkateboardOptions) { o.TruckColor = "#zzzzzz" }},
		{"bad wheel color", func(o *MeshSkateboardOptions) { o.WheelColor = "white" }},
		{"bad accent color", func(o *MeshSkateboardOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSkateboardOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSkateboard(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSkateboardGLB("   ", DefaultMeshSkateboardOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
