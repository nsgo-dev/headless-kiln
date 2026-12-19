package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGemAllCutsAndGLBRoundTrip(t *testing.T) {
	cuts := []string{"brilliant", "emerald", "rupee", "bipyramid", "cabochon"}
	dir := t.TempDir()

	for _, cut := range cuts {
		t.Run(cut, func(t *testing.T) {
			opts := DefaultMeshGemOptions()
			opts.Cut = cut

			built, rep, err := BuildMeshGem(opts)
			if err != nil {
				t.Fatalf("BuildMeshGem(%s): %v", cut, err)
			}
			if rep.Cut != cut {
				t.Fatalf("cut: got %q, want %q", rep.Cut, cut)
			}
			if rep.Radius != opts.Radius || rep.Facets != opts.Facets {
				t.Fatalf("unexpected report params: %+v", rep)
			}
			if !rep.Glow || rep.Setting {
				t.Fatalf("unexpected default flags: glow=%v setting=%v", rep.Glow, rep.Setting)
			}
			if rep.Submeshes != 1 {
				t.Fatalf("submeshes: got %d, want 1", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}

			// Centered at origin (0, 0, 0).
			for axis := 0; axis < 3; axis++ {
				mid := (rep.BoundsMin[axis] + rep.BoundsMax[axis]) * 0.5
				if math.Abs(mid) > 1e-5 {
					t.Fatalf("%s axis %d not centered at 0: bounds=[%g, %g], mid=%g",
						cut, axis, rep.BoundsMin[axis], rep.BoundsMax[axis], mid)
				}
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 1 || parts[0].Material.Name != "gem" {
				t.Fatalf("unexpected parts: %d", len(parts))
			}

			gemPart := parts[0]
			if gemPart.Material.Emissive.X <= 0 && gemPart.Material.Emissive.Y <= 0 && gemPart.Material.Emissive.Z <= 0 {
				t.Fatalf("%s expected positive emissive when glow=true, got %+v", cut, gemPart.Material.Emissive)
			}

			mesh := gemPart.Mesh
			if len(mesh.Normals) != len(mesh.Positions) || len(mesh.UVs) != len(mesh.Positions) {
				t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d",
					len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
			}
			if len(mesh.Indices)%3 != 0 {
				t.Fatalf("indices length %d not divisible by 3", len(mesh.Indices))
			}

			// Verify unit normals and clean UVs in [0, 1].
			for i, n := range mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-4 {
					t.Fatalf("%s vert %d normal not unit length: %g (%v)", cut, i, nLen, n)
				}
			}
			for i, uv := range mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					uv.X < -1e-5 || uv.X > 1.0+1e-5 || uv.Y < -1e-5 || uv.Y > 1.0+1e-5 {
					t.Fatalf("%s vert %d UV out of [0,1]: %+v", cut, i, uv)
				}
			}

			// Verify every triangle's geometric normal points outward from the origin.
			for ti := 0; ti < len(mesh.Indices); ti += 3 {
				i0, i1, i2 := mesh.Indices[ti], mesh.Indices[ti+1], mesh.Indices[ti+2]
				if int(i0) >= len(mesh.Positions) || int(i1) >= len(mesh.Positions) || int(i2) >= len(mesh.Positions) {
					t.Fatalf("%s tri %d index out of range", cut, ti/3)
				}
				p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
				cx := float64(p0.X+p1.X+p2.X) / 3.0
				cy := float64(p0.Y+p1.Y+p2.Y) / 3.0
				cz := float64(p0.Z+p1.Z+p2.Z) / 3.0
				e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
				e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
				fn := mgemNormVec3(mgemCross3(e1, e2))
				dot := fn[0]*cx + fn[1]*cy + fn[2]*cz
				if dot <= 0 {
					t.Fatalf("%s tri %d normal points inward: dot=%g centroid=(%g,%g,%g) fn=%v",
						cut, ti/3, dot, cx, cy, cz, fn)
				}
			}

			// GLB round-trip check.
			outPath := filepath.Join(dir, cut+".glb")
			wrep, err := WriteMeshGemGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshGemGLB(%s): %v", cut, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output: got %q, want %q", wrep.Output, outPath)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", cut, err)
			}
			if len(g.Materials) != 1 {
				t.Fatalf("%s glTF materials: got %d, want 1", cut, len(g.Materials))
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("%s glTF has no meshes", cut)
			}
		})
	}
}

func TestMeshGemGlowAndSettingToggles(t *testing.T) {
	cuts := []string{"brilliant", "emerald", "rupee", "bipyramid", "cabochon"}
	dir := t.TempDir()

	for _, cut := range cuts {
		t.Run(cut, func(t *testing.T) {
			opts := DefaultMeshGemOptions()
			opts.Cut = cut
			opts.Glow = false
			opts.Setting = true
			opts.GemColor = "#ff2266"
			opts.MetalColor = "#ffd700"

			built, rep, err := BuildMeshGem(opts)
			if err != nil {
				t.Fatalf("BuildMeshGem(%s): %v", cut, err)
			}
			if rep.Glow {
				t.Fatalf("expected glow=false")
			}
			if !rep.Setting {
				t.Fatalf("expected setting=true")
			}
			if rep.Submeshes != 2 {
				t.Fatalf("expected 2 submeshes with setting=true, got %d", rep.Submeshes)
			}
			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("expected 2 parts, got %d", len(parts))
			}
			if parts[0].Material.Name != "gem" || parts[1].Material.Name != "setting" {
				t.Fatalf("unexpected material names: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
			}
			if parts[0].Material.Emissive.X != 0 || parts[0].Material.Emissive.Y != 0 || parts[0].Material.Emissive.Z != 0 {
				t.Fatalf("expected zero emissive when glow=false, got %+v", parts[0].Material.Emissive)
			}
			if parts[1].Material.Metallic < 0.8 {
				t.Fatalf("expected high metallic on setting, got %g", parts[1].Material.Metallic)
			}

			// Verify setting normals are unit length.
			for vi, n := range parts[1].Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-4 {
					t.Fatalf("%s setting vert %d normal not unit length: %g", cut, vi, nLen)
				}
			}

			outPath := filepath.Join(dir, cut+"_setting.glb")
			if _, err := WriteMeshGemGLB(outPath, opts); err != nil {
				t.Fatalf("WriteMeshGemGLB(%s): %v", cut, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", cut, err)
			}
			if len(g.Materials) != 2 {
				t.Fatalf("%s glTF materials: got %d, want 2", cut, len(g.Materials))
			}
		})
	}
}

func TestMeshGemFacetsScaling(t *testing.T) {
	for _, cut := range []string{"brilliant", "bipyramid", "cabochon"} {
		t.Run(cut, func(t *testing.T) {
			low := DefaultMeshGemOptions()
			low.Cut = cut
			low.Facets = 6
			_, repLow, err := BuildMeshGem(low)
			if err != nil {
				t.Fatalf("low facets: %v", err)
			}

			high := DefaultMeshGemOptions()
			high.Cut = cut
			high.Facets = 24
			_, repHigh, err := BuildMeshGem(high)
			if err != nil {
				t.Fatalf("high facets: %v", err)
			}
			if repHigh.Triangles <= repLow.Triangles {
				t.Fatalf("%s expected more triangles with facets=24 (%d) than facets=6 (%d)",
					cut, repHigh.Triangles, repLow.Triangles)
			}
		})
	}
}

func TestMeshGemDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshGemOptions()
	opts.Cut = "brilliant"
	opts.Facets = 16
	opts.Radius = 0.25
	opts.Setting = true

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshGemGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshGemGLB(p2, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshGemValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGemOptions)
	}{
		{"bad cut", func(o *MeshGemOptions) { o.Cut = "marquise" }},
		{"zero radius", func(o *MeshGemOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshGemOptions) { o.Radius = -0.1 }},
		{"nan radius", func(o *MeshGemOptions) { o.Radius = math.NaN() }},
		{"inf radius", func(o *MeshGemOptions) { o.Radius = math.Inf(1) }},
		{"facets too low", func(o *MeshGemOptions) { o.Facets = 5 }},
		{"facets too high", func(o *MeshGemOptions) { o.Facets = 33 }},
		{"bad gem color", func(o *MeshGemOptions) { o.GemColor = "xyz" }},
		{"bad metal color", func(o *MeshGemOptions) { o.MetalColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGemOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGem(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGemGLB("   ", DefaultMeshGemOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
