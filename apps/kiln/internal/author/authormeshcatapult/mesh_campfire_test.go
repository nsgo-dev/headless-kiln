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

func TestMeshCampfireAllStylesAndGLBRoundTrip(t *testing.T) {
	expectedMats := map[string][]string{
		MeshCampfireStyleCampfire: {"stone", "wood", "ash", "ember"},
		MeshCampfireStyleCookfire: {"stone", "wood", "ash", "iron", "ember"},
		MeshCampfireStyleBrazier:  {"wood", "ash", "iron", "ember"},
		MeshCampfireStyleBonfire:  {"stone", "wood", "ash", "ember"},
		MeshCampfireStyleFirepit:  {"stone", "wood", "ash", "iron", "ember"},
	}

	dir := t.TempDir()
	heights := make(map[string]float64)

	for _, style := range MeshCampfireStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCampfireOptions()
			opts.Style = style

			built, rep, err := BuildMeshCampfireBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshCampfireBuilt(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Errorf("report style = %q, want %q", rep.Style, style)
			}
			if !rep.HasEmissive || !rep.Lit {
				t.Errorf("expected lit emissive campfire, got lit=%v hasEmissive=%v", rep.Lit, rep.HasEmissive)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry for style %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Errorf("style %s not grounded at Y=0: boundsMin[1]=%v", style, rep.BoundsMin[1])
			}
			heights[style] = rep.BoundsMax[1] - rep.BoundsMin[1]

			for _, wantMat := range expectedMats[style] {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Errorf("style %s missing material %q (got %v)", style, wantMat, rep.Materials)
				}
			}

			// Verify finite unit normals, finite UVs, valid indices, and emissive ember part.
			sawEmissive := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("part %s normal count %d != pos count %d", p.Material.Name, len(p.Mesh.Normals), len(p.Mesh.Positions))
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("part %s uv count %d != pos count %d", p.Material.Name, len(p.Mesh.UVs), len(p.Mesh.Positions))
					}
					for i, n := range p.Mesh.Normals {
						ln := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(ln) || math.IsInf(ln, 0) || math.Abs(ln-1.0) > 1e-3 {
							t.Fatalf("part %s normal[%d] not unit length: %+v (len=%v)", p.Material.Name, i, n, ln)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv[%d] non-finite: %+v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= len(p.Mesh.Positions) {
							t.Fatalf("part %s index[%d]=%d out of range %d", p.Material.Name, i, idx, len(p.Mesh.Positions))
						}
					}
					if p.Material.Name == "ember" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
						sawEmissive = true
					}
				}
			}
			if !sawEmissive {
				t.Errorf("style %s: expected emissive ember material when lit=true", style)
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			glbRep, err := BuildMeshCampfireGLB(outPath, opts)
			if err != nil {
				t.Fatalf("BuildMeshCampfireGLB(%s): %v", style, err)
			}
			if glbRep.Bytes <= 0 {
				t.Fatalf("expected positive GLB byte count, got %d", glbRep.Bytes)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(rep.Materials) {
				t.Errorf("gltf round-trip mismatch for %s: meshes=%d materials=%d wantMats=%d",
					style, len(doc.Meshes), len(doc.Materials), len(rep.Materials))
			}
		})
	}

	if heights[MeshCampfireStyleBonfire] <= heights[MeshCampfireStyleCampfire]*1.5 {
		t.Errorf("expected bonfire (h=%.3f) to be significantly taller than campfire (h=%.3f)",
			heights[MeshCampfireStyleBonfire], heights[MeshCampfireStyleCampfire])
	}
	if heights[MeshCampfireStyleCookfire] <= heights[MeshCampfireStyleCampfire]*1.4 {
		t.Errorf("expected cookfire (h=%.3f) to be significantly taller than campfire (h=%.3f)",
			heights[MeshCampfireStyleCookfire], heights[MeshCampfireStyleCampfire])
	}
}

func TestMeshCampfireLitToggle(t *testing.T) {
	opts := DefaultMeshCampfireOptions()
	opts.Lit = false

	built, rep, err := BuildMeshCampfireBuilt(opts)
	if err != nil {
		t.Fatalf("BuildMeshCampfireBuilt(lit=false): %v", err)
	}
	if rep.HasEmissive || rep.Lit {
		t.Errorf("expected unlit report (lit=false, hasEmissive=false), got lit=%v hasEmissive=%v", rep.Lit, rep.HasEmissive)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Errorf("unlit campfire part %q has non-zero emissive: %+v", p.Material.Name, p.Material.Emissive)
			}
		}
	}
}

func TestMeshCampfireDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	optsA := DefaultMeshCampfireOptions()
	optsA.Seed = 42

	p1 := filepath.Join(dir, "a1.glb")
	p2 := filepath.Join(dir, "a2.glb")
	p3 := filepath.Join(dir, "b.glb")

	if _, err := BuildMeshCampfireGLB(p1, optsA); err != nil {
		t.Fatalf("first build: %v", err)
	}
	if _, err := BuildMeshCampfireGLB(p2, optsA); err != nil {
		t.Fatalf("second build: %v", err)
	}

	optsB := optsA
	optsB.Seed = 99
	if _, err := BuildMeshCampfireGLB(p3, optsB); err != nil {
		t.Fatalf("third build: %v", err)
	}

	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatal(err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed produced non-identical GLB outputs (%d vs %d bytes)", len(b1), len(b2))
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB outputs")
	}
}

func TestMeshCampfireZeroLogsAllowed(t *testing.T) {
	opts := DefaultMeshCampfireOptions()
	opts.Logs = 0
	_, rep, err := BuildMeshCampfireBuilt(opts)
	if err != nil {
		t.Fatalf("logs=0 should succeed: %v", err)
	}
	if slices.Contains(rep.Materials, "wood") {
		t.Errorf("campfire with logs=0 should not emit wood material, got %v", rep.Materials)
	}
}

func TestMeshCampfireValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshCampfireOptions)
	}{
		{"bad style", func(o *MeshCampfireOptions) { o.Style = "torch" }},
		{"radius too small", func(o *MeshCampfireOptions) { o.Radius = 0.05 }},
		{"radius too large", func(o *MeshCampfireOptions) { o.Radius = 10.0 }},
		{"radius nan", func(o *MeshCampfireOptions) { o.Radius = math.NaN() }},
		{"stones too few", func(o *MeshCampfireOptions) { o.Stones = 2 }},
		{"stones too many", func(o *MeshCampfireOptions) { o.Stones = 100 }},
		{"logs negative", func(o *MeshCampfireOptions) { o.Logs = -1 }},
		{"logs too many", func(o *MeshCampfireOptions) { o.Logs = 40 }},
		{"bad stone color", func(o *MeshCampfireOptions) { o.StoneColor = "#zzzzzz" }},
		{"bad wood color", func(o *MeshCampfireOptions) { o.WoodColor = "#12345" }},
		{"bad ember color", func(o *MeshCampfireOptions) { o.EmberColor = "red" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCampfireOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshCampfireBuilt(opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshCampfireGLB("", DefaultMeshCampfireOptions()); err == nil {
		t.Errorf("expected error for empty output path, got nil")
	}
}
