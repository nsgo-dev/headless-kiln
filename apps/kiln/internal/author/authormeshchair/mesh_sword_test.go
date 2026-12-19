package authormeshchair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSwordAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name       string
		wantLength float64
		wantGlow   bool
	}{
		{"broadsword", 1.05, false},
		{"katana", 1.10, false},
		{"greatsword", 1.55, false},
		{"dagger", 0.45, false},
		{"scifi", 1.15, true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSwordOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshSword(opts)
			if err != nil {
				t.Fatalf("BuildMeshSword(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Errorf("Style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes != 3 {
				t.Errorf("Submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Errorf("expected positive geometry counts, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] >= 0 {
				t.Errorf("expected pommel at Y < 0, got BoundsMin[1]=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0 {
				t.Errorf("expected blade tip at Y > 0, got BoundsMax[1]=%v", rep.BoundsMax[1])
			}
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(spanY-tc.wantLength) > 1e-3 {
				t.Errorf("Y span = %v, want %v", spanY, tc.wantLength)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("expected 1 drawable with 3 parts, got %d drawables", len(built.Drawables))
			}

			wantMats := []string{"blade", "guard", "grip"}
			for i, part := range built.Drawables[0].Parts {
				if part.Material.Name != wantMats[i] {
					t.Errorf("part %d material name = %q, want %q", i, part.Material.Name, wantMats[i])
				}
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Errorf("part %d (%s) has empty mesh", i, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) {
					t.Errorf("part %d normals len %d != positions len %d", i, len(m.Normals), len(m.Positions))
				}
				if len(m.UVs) != len(m.Positions) {
					t.Errorf("part %d uvs len %d != positions len %d", i, len(m.UVs), len(m.Positions))
				}
				for vi, n := range m.Normals {
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal %v (len=%v)", i, vi, n, nl)
					}
				}
			}

			// Verify grip is centered at Y = 0.
			gripMesh := built.Drawables[0].Parts[2].Mesh
			gMinY := float64(gripMesh.Positions[0].Y)
			gMaxY := gMinY
			for _, p := range gripMesh.Positions[1:] {
				y := float64(p.Y)
				if y < gMinY {
					gMinY = y
				}
				if y > gMaxY {
					gMaxY = y
				}
			}
			if math.Abs(0.5*(gMinY+gMaxY)) > 1e-4 {
				t.Errorf("grip center Y = %v, want 0 (min=%v, max=%v)", 0.5*(gMinY+gMaxY), gMinY, gMaxY)
			}

			// Verify blade emissive vs metallic.
			bladeMat := built.Drawables[0].Parts[0].Material
			hasEmissive := bladeMat.Emissive.X > 0 || bladeMat.Emissive.Y > 0 || bladeMat.Emissive.Z > 0
			if tc.wantGlow && !hasEmissive {
				t.Errorf("scifi blade expected non-zero emissive, got %v", bladeMat.Emissive)
			}
			if !tc.wantGlow && hasEmissive {
				t.Errorf("%s blade expected zero emissive, got %v", tc.name, bladeMat.Emissive)
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wRep, err := WriteMeshSwordGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshSwordGLB(%s): %v", tc.name, err)
			}
			if wRep.Output != outPath {
				t.Errorf("Output = %q, want %q", wRep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 3 {
				t.Errorf("glTF materials = %d, want 3", len(g.Materials))
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("glTF has no meshes")
			}
		})
	}
}

func TestMeshSwordExplicitLengthAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshSwordOptions()
	opts.Style = "broadsword"
	opts.Length = 1.2
	opts.BladeWidth = 0.08
	opts.BladeColor = "#e0e8f0"
	opts.GuardColor = "#aa8833"
	opts.GripColor = "#221108"

	out1 := filepath.Join(dir, "s1.glb")
	out2 := filepath.Join(dir, "s2.glb")

	rep1, err := WriteMeshSwordGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshSwordGLB 1: %v", err)
	}
	rep2, err := WriteMeshSwordGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshSwordGLB 2: %v", err)
	}

	spanY := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	if math.Abs(spanY-1.2) > 1e-3 {
		t.Errorf("explicit length 1.2: got Y span %v", spanY)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Errorf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read s1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read s2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Errorf("GLB output is not deterministic across identical runs")
	}
}

func TestMeshSwordInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts MeshSwordOptions
	}{
		{"bad style", MeshSwordOptions{Style: "halberd"}},
		{"negative length", MeshSwordOptions{Length: -0.5}},
		{"nan length", MeshSwordOptions{Length: math.NaN()}},
		{"inf length", MeshSwordOptions{Length: math.Inf(1)}},
		{"negative blade width", MeshSwordOptions{BladeWidth: -0.02}},
		{"nan blade width", MeshSwordOptions{BladeWidth: math.NaN()}},
		{"bad blade color", MeshSwordOptions{BladeColor: "steel"}},
		{"bad guard color", MeshSwordOptions{GuardColor: "#12345"}},
		{"bad grip color", MeshSwordOptions{GripColor: "#zzzzzz"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshSword(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSwordGLB("", DefaultMeshSwordOptions()); err == nil {
		t.Errorf("expected error for empty output path, got nil")
	}
}
