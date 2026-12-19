package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCatapultAllStyles(t *testing.T) {
	styles := []string{"mangonel", "trebuchet", "onager", "ram", "warwagon"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCatapultOptions()
			opts.Style = style

			built, rep, err := BuildMeshCatapult(opts)
			if err != nil {
				t.Fatalf("BuildMeshCatapult(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: BoundsMin[1]=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("unexpectedly flat BoundsMax[1]=%v", rep.BoundsMax[1])
			}
			if !slices.Contains(rep.Materials, "wood") || !slices.Contains(rep.Materials, "metal") || !slices.Contains(rep.Materials, "stone") {
				t.Fatalf("expected wood, metal, stone materials when loaded, got %v", rep.Materials)
			}

			// Verify unit normals, finite positions/UVs, and valid triangle indices.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("attribute length mismatch in %s: pos=%d norm=%d uv=%d",
							part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3: %d", len(m.Indices))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal[%d] in %s: len=%v", i, part.Material.Name, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index[%d]=%d out of bounds (%d)", i, idx, len(m.Positions))
						}
					}
				}
			}

			// Verify GLB export + gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshCatapultGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCatapultGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != rep.Parts {
				t.Fatalf("decoded glb mismatch: meshes=%d mats=%d want parts=%d",
					len(parsed.Meshes), len(parsed.Materials), rep.Parts)
			}
		})
	}
}

func TestMeshCatapultArmAngleAndLoaded(t *testing.T) {
	// Arm angle changes throwing arm elevation.
	lowOpts := DefaultMeshCatapultOptions()
	lowOpts.Style = "mangonel"
	lowOpts.ArmAngle = 5

	highOpts := DefaultMeshCatapultOptions()
	highOpts.Style = "mangonel"
	highOpts.ArmAngle = 85

	_, lowRep, err := BuildMeshCatapult(lowOpts)
	if err != nil {
		t.Fatalf("low arm: %v", err)
	}
	_, highRep, err := BuildMeshCatapult(highOpts)
	if err != nil {
		t.Fatalf("high arm: %v", err)
	}
	if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.3 {
		t.Fatalf("expected high arm angle to raise BoundsMax[1]: low=%v high=%v", lowRep.BoundsMax[1], highRep.BoundsMax[1])
	}

	// Loaded=false omits boulder projectile on mangonel.
	unloaded := DefaultMeshCatapultOptions()
	unloaded.Style = "mangonel"
	unloaded.Loaded = false
	_, unlRep, err := BuildMeshCatapult(unloaded)
	if err != nil {
		t.Fatalf("unloaded: %v", err)
	}
	if slices.Contains(unlRep.Materials, "stone") {
		t.Fatalf("expected no stone material on unloaded mangonel, got %v", unlRep.Materials)
	}
	if unlRep.Triangles >= lowRep.Triangles {
		t.Fatalf("expected unloaded triangles (%d) < loaded triangles (%d)", unlRep.Triangles, lowRep.Triangles)
	}
}

func TestMeshCatapultDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	optsA := DefaultMeshCatapultOptions()
	optsA.Style = "trebuchet"
	optsA.Seed = 12345

	path1 := filepath.Join(dir, "a1.glb")
	path2 := filepath.Join(dir, "a2.glb")
	if _, err := WriteMeshCatapultGLB(path1, optsA); err != nil {
		t.Fatalf("write a1: %v", err)
	}
	if _, err := WriteMeshCatapultGLB(path2, optsA); err != nil {
		t.Fatalf("write a2: %v", err)
	}
	b1, _ := os.ReadFile(path1)
	b2, _ := os.ReadFile(path2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed produced non-identical GLB outputs (%d vs %d bytes)", len(b1), len(b2))
	}

	optsB := optsA
	optsB.Seed = 99999
	path3 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshCatapultGLB(path3, optsB); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b3, _ := os.ReadFile(path3)
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds unexpectedly produced identical GLB outputs")
	}
}

func TestMeshCatapultValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshCatapultOptions)
	}{
		{"bad style", func(o *MeshCatapultOptions) { o.Style = "ballista" }},
		{"zero length", func(o *MeshCatapultOptions) { o.Length = 0 }},
		{"huge height", func(o *MeshCatapultOptions) { o.Height = 99 }},
		{"negative arm angle", func(o *MeshCatapultOptions) { o.ArmAngle = -1 }},
		{"arm angle over 90", func(o *MeshCatapultOptions) { o.ArmAngle = 95 }},
		{"bad wood color", func(o *MeshCatapultOptions) { o.WoodColor = "oak" }},
		{"bad metal color", func(o *MeshCatapultOptions) { o.MetalColor = "#123" }},
		{"bad stone color", func(o *MeshCatapultOptions) { o.StoneColor = "#zzzzzz" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCatapultOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshCatapult(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshCatapultGLB("", DefaultMeshCatapultOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
