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

func TestMeshForgeAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name         string
		wantEmissive bool
		wantMats     []string
	}{
		{"grindstone", false, []string{"forge_wood", "forge_wood_dark", "forge_metal", "forge_stone", "forge_water", "forge_leather"}},
		{"quench", true, []string{"forge_wood", "forge_wood_dark", "forge_metal", "forge_water", "forge_emissive"}},
		{"weaponrack", false, []string{"forge_wood", "forge_wood_dark", "forge_metal", "forge_leather"}},
		{"tanning", false, []string{"forge_wood", "forge_wood_dark", "forge_metal", "forge_leather", "forge_rope"}},
		{"alchemy", true, []string{"forge_wood", "forge_wood_dark", "forge_metal", "forge_stone", "forge_leather", "forge_glass", "forge_emissive"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshForgeOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshForge(opts)
			if err != nil {
				t.Fatalf("BuildMeshForge(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if !rep.Stocked {
				t.Fatalf("expected default stocked=true")
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("expected HasEmissive=%v for %s, got %v", tc.wantEmissive, tc.name, rep.HasEmissive)
			}
			if rep.Vertices < 150 || rep.Triangles < 80 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < 0.7 {
				t.Fatalf("expected reasonable height >= 0.7m for %s, got %g", tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, matching winding, and finite UVs.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					pos := part.Mesh.Positions
					norms := part.Mesh.Normals
					uvs := part.Mesh.UVs
					idx := part.Mesh.Indices
					if len(pos) != len(norms) || len(pos) != len(uvs) {
						t.Fatalf("attribute length mismatch in %s: pos=%d norm=%d uv=%d",
							part.Material.Name, len(pos), len(norms), len(uvs))
					}
					for i, n := range norms {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: (%g,%g,%g) len=%g",
								part.Material.Name, i, n.X, n.Y, n.Z, l)
						}
					}
					for i, uv := range uvs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", part.Material.Name, i, uv)
						}
					}
					for tIdx := 0; tIdx+2 < len(idx); tIdx += 3 {
						a := pos[idx[tIdx]]
						b := pos[idx[tIdx+1]]
						c := pos[idx[tIdx+2]]
						e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
						e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
						cx := e1y*e2z - e1z*e2y
						cy := e1z*e2x - e1x*e2z
						cz := e1x*e2y - e1y*e2x
						area := math.Sqrt(cx*cx + cy*cy + cz*cz)
						if area < 1e-9 {
							continue
						}
						na := norms[idx[tIdx]]
						dot := cx*float64(na.X) + cy*float64(na.Y) + cz*float64(na.Z)
						if dot < 0 {
							t.Fatalf("inverted triangle winding in %s tri %d (dot=%g)", part.Material.Name, tIdx/3, dot)
						}
					}
				}
			}
		})
	}
}

func TestMeshForgeStockedAndScaleOptions(t *testing.T) {
	for _, style := range []string{"grindstone", "quench", "weaponrack", "tanning", "alchemy"} {
		t.Run(style, func(t *testing.T) {
			stockedOpts := DefaultMeshForgeOptions()
			stockedOpts.Style = style
			_, repStocked, err := BuildMeshForge(stockedOpts)
			if err != nil {
				t.Fatalf("BuildMeshForge(%s, stocked): %v", style, err)
			}

			emptyOpts := stockedOpts
			emptyOpts.Stocked = false
			_, repEmpty, err := BuildMeshForge(emptyOpts)
			if err != nil {
				t.Fatalf("BuildMeshForge(%s, unstocked): %v", style, err)
			}
			if repEmpty.Stocked {
				t.Fatalf("expected Stocked=false")
			}
			if repEmpty.Triangles >= repStocked.Triangles {
				t.Fatalf("%s: expected fewer triangles when unstocked (%d vs %d)", style, repEmpty.Triangles, repStocked.Triangles)
			}
			if style == "quench" || style == "alchemy" {
				if repEmpty.HasEmissive {
					t.Fatalf("%s: expected HasEmissive=false when unstocked", style)
				}
			}
			if style == "weaponrack" && slices.Contains(repEmpty.Materials, "forge_leather") {
				t.Fatalf("weaponrack: expected forge_leather omitted when unstocked")
			}
		})
	}

	// Scale proportionality check.
	baseOpts := DefaultMeshForgeOptions()
	baseOpts.Style = "alchemy"
	_, rep1, err := BuildMeshForge(baseOpts)
	if err != nil {
		t.Fatalf("scale=1.0: %v", err)
	}

	scaledOpts := baseOpts
	scaledOpts.Scale = 1.75
	_, repScaled, err := BuildMeshForge(scaledOpts)
	if err != nil {
		t.Fatalf("scale=1.75: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled station not grounded at Y=0: %g", repScaled.BoundsMin[1])
	}
	gotRatio := repScaled.BoundsMax[1] / rep1.BoundsMax[1]
	if math.Abs(gotRatio-1.75) > 1e-3 {
		t.Fatalf("expected height scale ratio 1.75, got %g", gotRatio)
	}
}

func TestMeshForgeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "forge_a.glb")
	outB := filepath.Join(dir, "forge_b.glb")
	outC := filepath.Join(dir, "forge_c.glb")

	opts := DefaultMeshForgeOptions()
	opts.Style = "alchemy"
	opts.WoodColor = "#664228"
	opts.MetalColor = "#4b4f56"
	opts.AccentColor = "#38f0b8"
	opts.Seed = 42

	repA, err := WriteMeshForgeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshForgeGLB A: %v", err)
	}
	repB, err := WriteMeshForgeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshForgeGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", repA, repB)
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
		t.Fatalf("expected byte-identical GLB for identical seed and options")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != len(repA.Materials) {
		t.Fatalf("gltf material count %d != report %d", len(g.Materials), len(repA.Materials))
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	if _, err := WriteMeshForgeGLB(outC, optsDiffSeed); err != nil {
		t.Fatalf("WriteMeshForgeGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshForgeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshForgeOptions)
	}{
		{"invalid style", func(o *MeshForgeOptions) { o.Style = "smelter" }},
		{"scale too small", func(o *MeshForgeOptions) { o.Scale = 0.2 }},
		{"scale too large", func(o *MeshForgeOptions) { o.Scale = 3.0 }},
		{"scale NaN", func(o *MeshForgeOptions) { o.Scale = math.NaN() }},
		{"bad wood color", func(o *MeshForgeOptions) { o.WoodColor = "oak" }},
		{"bad metal color", func(o *MeshForgeOptions) { o.MetalColor = "#12345" }},
		{"bad accent color", func(o *MeshForgeOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshForgeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshForge(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshForgeGLB("", DefaultMeshForgeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
