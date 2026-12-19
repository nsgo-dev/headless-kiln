package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAnvilAllStylesAndRoundTrip(t *testing.T) {
	for _, style := range MeshAnvilStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshAnvilOptions()
			opts.Style = style

			built, rep, err := BuildMeshAnvil(opts)
			if err != nil {
				t.Fatalf("BuildMeshAnvil(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded at Y=0: BoundsMin[1]=%v", rep.BoundsMin[1])
			}
			wantH := DefaultAnvilHeight
			if style == AnvilStyleStump || style == AnvilStyleStake {
				wantH = DefaultAnvilStandHeight
				if !rep.Stand {
					t.Fatalf("style %s expected Stand=true", style)
				}
			}
			if math.Abs(rep.BoundsMax[1]-wantH) > 0.02 {
				t.Fatalf("style %s BoundsMax[1]=%.4f, want ~%.4f", style, rep.BoundsMax[1], wantH)
			}

			// Verify unit normals, finite UVs, and valid indices across all parts.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts: pos=%d idx=%d", len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) {
						t.Fatalf("normals count %d != positions count %d", len(m.Normals), len(m.Positions))
					}
					if len(m.UVs) != len(m.Positions) {
						t.Fatalf("uvs count %d != positions count %d", len(m.UVs), len(m.Positions))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal[%d] not unit length: len=%v (%v)", part.Material.Name, i, l, n)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv[%d] non-finite: %v", part.Material.Name, i, uv)
						}
					}
					for _, ix := range m.Indices {
						if int(ix) >= len(m.Positions) {
							t.Fatalf("index %d out of range [0,%d)", ix, len(m.Positions))
						}
					}
				}
			}

			// Verify expected material slots.
			if !slices.Contains(rep.Materials, "anvil_iron") || !slices.Contains(rep.Materials, "anvil_face") {
				t.Fatalf("style %s missing iron/face materials: %v", style, rep.Materials)
			}
			if style == AnvilStyleDwarven && !slices.Contains(rep.Materials, "anvil_rune") {
				t.Fatalf("dwarven style missing anvil_rune material: %v", rep.Materials)
			}
			if (style == AnvilStyleStump || style == AnvilStyleStake) && !slices.Contains(rep.Materials, "anvil_wood") {
				t.Fatalf("style %s missing anvil_wood material: %v", style, rep.Materials)
			}

			// GLB encode and gltf.Load round-trip.
			glb, rep2, err := BuildMeshAnvilGLBBytes(opts)
			if err != nil {
				t.Fatalf("BuildMeshAnvilGLBBytes(%s): %v", style, err)
			}
			if len(glb) == 0 || rep2.Bytes != len(glb) {
				t.Fatalf("unexpected GLB size: len=%d rep.Bytes=%d", len(glb), rep2.Bytes)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", style, err)
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned 0 meshes", style)
			}
		})
	}
}

func TestMeshAnvilStandAndHammerToggles(t *testing.T) {
	baseOpts := DefaultMeshAnvilOptions()
	baseOpts.Style = AnvilStyleContinental
	_, baseRep, err := BuildMeshAnvil(baseOpts)
	if err != nil {
		t.Fatalf("base BuildMeshAnvil: %v", err)
	}
	if slices.Contains(baseRep.Materials, "anvil_wood") {
		t.Fatalf("bare continental should not include anvil_wood: %v", baseRep.Materials)
	}

	standOpts := baseOpts
	standOpts.Stand = true
	_, standRep, err := BuildMeshAnvil(standOpts)
	if err != nil {
		t.Fatalf("stand BuildMeshAnvil: %v", err)
	}
	if !standRep.Stand {
		t.Fatalf("expected standRep.Stand=true")
	}
	if !slices.Contains(standRep.Materials, "anvil_wood") {
		t.Fatalf("stand continental missing anvil_wood: %v", standRep.Materials)
	}
	if standRep.Triangles <= baseRep.Triangles {
		t.Fatalf("stand triangles (%d) should exceed bare (%d)", standRep.Triangles, baseRep.Triangles)
	}
	if standRep.BoundsMax[1] <= baseRep.BoundsMax[1]+0.3 {
		t.Fatalf("stand height (%.3f) should exceed bare (%.3f)", standRep.BoundsMax[1], baseRep.BoundsMax[1])
	}

	hammerOpts := baseOpts
	hammerOpts.Hammer = true
	_, hammerRep, err := BuildMeshAnvil(hammerOpts)
	if err != nil {
		t.Fatalf("hammer BuildMeshAnvil: %v", err)
	}
	if !hammerRep.Hammer {
		t.Fatalf("expected hammerRep.Hammer=true")
	}
	if !slices.Contains(hammerRep.Materials, "anvil_wood") {
		t.Fatalf("hammer option should include anvil_wood for handle: %v", hammerRep.Materials)
	}
	if hammerRep.Triangles <= baseRep.Triangles {
		t.Fatalf("hammer triangles (%d) should exceed bare (%d)", hammerRep.Triangles, baseRep.Triangles)
	}
	if hammerRep.BoundsMax[1] <= baseRep.BoundsMax[1] {
		t.Fatalf("hammer maxY (%.4f) should sit above bare anvil face (%.4f)", hammerRep.BoundsMax[1], baseRep.BoundsMax[1])
	}
}

func TestMeshAnvilDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultMeshAnvilOptions()
	opts.Style = AnvilStyleStump
	opts.Hammer = true
	opts.Seed = 42

	glb1, _, err := BuildMeshAnvilGLBBytes(opts)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	glb2, _, err := BuildMeshAnvilGLBBytes(opts)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("same options & seed produced non-deterministic GLB output")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	glb3, _, err := BuildMeshAnvilGLBBytes(optsDiff)
	if err != nil {
		t.Fatalf("different seed build: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("different seeds produced identical stump+hammer GLB output")
	}
}

func TestMeshAnvilValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshAnvilOptions)
	}{
		{"bad_style", func(o *MeshAnvilOptions) { o.Style = "martian" }},
		{"neg_length", func(o *MeshAnvilOptions) { o.Length = -0.5 }},
		{"nan_length", func(o *MeshAnvilOptions) { o.Length = math.NaN() }},
		{"tiny_length", func(o *MeshAnvilOptions) { o.Length = 0.01 }},
		{"neg_height", func(o *MeshAnvilOptions) { o.Height = -1 }},
		{"inf_height", func(o *MeshAnvilOptions) { o.Height = math.Inf(1) }},
		{"bad_iron_color", func(o *MeshAnvilOptions) { o.IronColor = "#zzz" }},
		{"bad_face_color", func(o *MeshAnvilOptions) { o.FaceColor = "12345" }},
		{"bad_wood_color", func(o *MeshAnvilOptions) { o.WoodColor = "not-hex" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAnvilOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshAnvil(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateMeshAnvilGLB("", DefaultMeshAnvilOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestMeshAnvilGenerateGLBFile(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "anvil.glb")
	opts := DefaultMeshAnvilOptions()
	opts.Style = AnvilStyleDwarven
	opts.Stand = true
	opts.Hammer = true

	rep, err := GenerateMeshAnvilGLB(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateMeshAnvilGLB: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("rep.Output = %q, want %q", rep.Output, outPath)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written GLB: %v", err)
	}
	if len(raw) != rep.Bytes {
		t.Fatalf("file size %d != rep.Bytes %d", len(raw), rep.Bytes)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load written file: %v", err)
	}
	if len(doc.Materials) != 4 {
		t.Fatalf("dwarven+stand+hammer expected 4 materials (iron, face, wood, rune), got %d", len(doc.Materials))
	}
}
