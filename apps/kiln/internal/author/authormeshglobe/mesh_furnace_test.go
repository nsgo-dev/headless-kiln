package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFurnaceAllStylesAndGLBRoundTrip(t *testing.T) {
	wantMats := []string{"body", "metal", "interior", "fire"}
	dir := t.TempDir()

	for _, style := range MeshFurnaceStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFurnaceOptions()
			opts.Style = style

			built, rep, err := BuildMeshFurnaceBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshFurnaceBuilt(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Errorf("report style = %q, want %q", rep.Style, style)
			}
			if !rep.HasEmissive || !rep.Lit {
				t.Errorf("expected lit emissive furnace, got lit=%v hasEmissive=%v", rep.Lit, rep.HasEmissive)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry for style %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Errorf("style %s not grounded at Y=0: boundsMin[1]=%v", style, rep.BoundsMin[1])
			}
			actualH := rep.BoundsMax[1] - rep.BoundsMin[1]
			if actualH < opts.Height*0.75 || actualH > opts.Height*1.20 {
				t.Errorf("style %s height %.3f out of expected range around %.3f", style, actualH, opts.Height)
			}

			for _, wm := range wantMats {
				if !slices.Contains(rep.Materials, wm) {
					t.Errorf("style %s missing material %q (got %v)", style, wm, rep.Materials)
				}
			}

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
					if p.Material.Name == "fire" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
						sawEmissive = true
					}
					if p.Material.Name == "body" {
						isMetalBody := style == MeshFurnaceStyleBlast || style == MeshFurnaceStyleCrucible
						if isMetalBody && p.Material.Metallic < 0.5 {
							t.Errorf("style %s expected metallic body, got %v", style, p.Material.Metallic)
						}
						if !isMetalBody && p.Material.Metallic != 0 {
							t.Errorf("style %s expected dielectric body, got %v", style, p.Material.Metallic)
						}
					}
				}
			}
			if !sawEmissive {
				t.Errorf("style %s: expected emissive fire material when lit=true", style)
			}

			outPath := filepath.Join(dir, style+".glb")
			glbRep, err := BuildMeshFurnaceGLB(outPath, opts)
			if err != nil {
				t.Fatalf("BuildMeshFurnaceGLB(%s): %v", style, err)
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
}

func TestMeshFurnaceLitToggle(t *testing.T) {
	for _, style := range MeshFurnaceStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFurnaceOptions()
			opts.Style = style
			opts.Lit = false

			built, rep, err := BuildMeshFurnaceBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshFurnaceBuilt(%s, lit=false): %v", style, err)
			}
			if rep.HasEmissive || rep.Lit {
				t.Errorf("expected unlit report (lit=false, hasEmissive=false), got lit=%v hasEmissive=%v", rep.Lit, rep.HasEmissive)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
						t.Errorf("unlit furnace part %q has non-zero emissive: %+v", p.Material.Name, p.Material.Emissive)
					}
				}
			}
		})
	}
}

func TestMeshFurnaceDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	optsA := DefaultMeshFurnaceOptions()
	optsA.Style = MeshFurnaceStyleStone
	optsA.Seed = 42

	p1 := filepath.Join(dir, "a1.glb")
	p2 := filepath.Join(dir, "a2.glb")
	p3 := filepath.Join(dir, "b.glb")

	if _, err := BuildMeshFurnaceGLB(p1, optsA); err != nil {
		t.Fatalf("first build: %v", err)
	}
	if _, err := BuildMeshFurnaceGLB(p2, optsA); err != nil {
		t.Fatalf("second build: %v", err)
	}

	optsB := optsA
	optsB.Seed = 99
	if _, err := BuildMeshFurnaceGLB(p3, optsB); err != nil {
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

func TestMeshFurnaceValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshFurnaceOptions)
	}{
		{"bad style", func(o *MeshFurnaceOptions) { o.Style = "plasma" }},
		{"height too small", func(o *MeshFurnaceOptions) { o.Height = 0.1 }},
		{"height too large", func(o *MeshFurnaceOptions) { o.Height = 20.0 }},
		{"height nan", func(o *MeshFurnaceOptions) { o.Height = math.NaN() }},
		{"radius too small", func(o *MeshFurnaceOptions) { o.Radius = 0.05 }},
		{"radius too large", func(o *MeshFurnaceOptions) { o.Radius = 10.0 }},
		{"radius inf", func(o *MeshFurnaceOptions) { o.Radius = math.Inf(1) }},
		{"bad body color", func(o *MeshFurnaceOptions) { o.BodyColor = "#zzzzzz" }},
		{"bad metal color", func(o *MeshFurnaceOptions) { o.MetalColor = "#12345" }},
		{"bad fire color", func(o *MeshFurnaceOptions) { o.FireColor = "orange" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFurnaceOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshFurnaceBuilt(opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshFurnaceGLB("", DefaultMeshFurnaceOptions()); err == nil {
		t.Errorf("expected error for empty output path, got nil")
	}
}
