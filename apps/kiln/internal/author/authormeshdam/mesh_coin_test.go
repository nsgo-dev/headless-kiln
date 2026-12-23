package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCoinAllStyles(t *testing.T) {
	cases := []struct {
		style         string
		wantRadius    float64
		wantSubmeshes int
		wantMaterials []string
	}{
		{"pickup", mcinDefaultPickupRadius, 2, []string{"metal", "accent"}},
		{"stack", mcinDefaultStackRadius, 2, []string{"metal", "accent"}},
		{"pile", mcinDefaultStackRadius, 2, []string{"metal", "accent"}},
		{"ancient", mcinDefaultPickupRadius, 2, []string{"metal", "accent"}},
		{"credchip", mcinDefaultPickupRadius, 3, []string{"metal", "contacts", "accent"}},
	}
	dir := t.TempDir()

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshCoinOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshCoin(opts)
			if err != nil {
				t.Fatalf("BuildMeshCoin(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Radius-tc.wantRadius) > 1e-9 {
				t.Fatalf("radius = %g, want %g", rep.Radius, tc.wantRadius)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("unexpected counts for %s: %+v", tc.style, rep)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("%s: expected grounded BoundsMin[1]==0, got %g", tc.style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s: expected BoundsMax[1] > 0, got %g", tc.style, rep.BoundsMax[1])
			}

			matNames := make(map[string]bool)
			for pi, part := range built.Drawables[0].Parts {
				matNames[part.Material.Name] = true
				nVerts := len(part.Mesh.Positions)
				if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
					t.Fatalf("%s part %d: attribute length mismatch", tc.style, pi)
				}
				for vi, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d vert %d: normal not unit length (%g)", tc.style, pi, vi, l)
					}
				}
				for ii, idx := range part.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %d index %d out of range (%d >= %d)", tc.style, pi, ii, idx, nVerts)
					}
				}
				if part.Material.Name == "metal" && part.Material.Metallic < 0.8 {
					t.Fatalf("%s: metal material metallic = %g, want >= 0.8", tc.style, part.Material.Metallic)
				}
			}
			for _, want := range tc.wantMaterials {
				if !matNames[want] {
					t.Fatalf("%s: missing expected material %q (got %v)", tc.style, want, matNames)
				}
			}

			// GLB round-trip verification.
			outPath := filepath.Join(dir, tc.style+".glb")
			wRep, err := WriteMeshCoinGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCoinGLB(%s): %v", tc.style, err)
			}
			if wRep.Output != outPath || wRep.Triangles != rep.Triangles || wRep.Submeshes != rep.Submeshes {
				t.Fatalf("%s: write report mismatch: %+v vs %+v", tc.style, wRep, rep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != tc.wantSubmeshes {
				t.Fatalf("%s: glTF materials = %d, want %d", tc.style, len(g.Materials), tc.wantSubmeshes)
			}
		})
	}
}

func TestMeshCoinCountScaling(t *testing.T) {
	for _, style := range []string{"stack", "pile"} {
		oLow := DefaultMeshCoinOptions()
		oLow.Style = style
		oLow.Count = 3
		_, repLow, err := BuildMeshCoin(oLow)
		if err != nil {
			t.Fatalf("%s count=3: %v", style, err)
		}

		oMid := DefaultMeshCoinOptions()
		oMid.Style = style
		oMid.Count = 18
		_, repMid, err := BuildMeshCoin(oMid)
		if err != nil {
			t.Fatalf("%s count=18: %v", style, err)
		}

		oHigh := DefaultMeshCoinOptions()
		oHigh.Style = style
		oHigh.Count = 36
		_, repHigh, err := BuildMeshCoin(oHigh)
		if err != nil {
			t.Fatalf("%s count=36: %v", style, err)
		}

		if !(repLow.Triangles < repMid.Triangles && repMid.Triangles < repHigh.Triangles) {
			t.Fatalf("%s: expected triangles to grow with count (3:%d, 18:%d, 36:%d)",
				style, repLow.Triangles, repMid.Triangles, repHigh.Triangles)
		}
		if repHigh.BoundsMin[1] != 0 {
			t.Fatalf("%s count=36: expected grounded BoundsMin[1]==0, got %g", style, repHigh.BoundsMin[1])
		}
	}
}

func TestMeshCoinGlowToggle(t *testing.T) {
	for _, style := range []string{"pickup", "credchip"} {
		offOpts := DefaultMeshCoinOptions()
		offOpts.Style = style
		offOpts.Glow = false
		builtOff, repOff, err := BuildMeshCoin(offOpts)
		if err != nil {
			t.Fatalf("%s glow=false: %v", style, err)
		}
		if repOff.Glow {
			t.Fatalf("%s: expected Glow=false", style)
		}
		for _, p := range builtOff.Drawables[0].Parts {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("%s glow=false: unexpected non-zero emissive %+v on %s", style, p.Material.Emissive, p.Material.Name)
			}
		}

		onOpts := DefaultMeshCoinOptions()
		onOpts.Style = style
		onOpts.Glow = true
		builtOn, repOn, err := BuildMeshCoin(onOpts)
		if err != nil {
			t.Fatalf("%s glow=true: %v", style, err)
		}
		if !repOn.Glow {
			t.Fatalf("%s: expected Glow=true", style)
		}
		sawEmissive := false
		for _, p := range builtOn.Drawables[0].Parts {
			if p.Material.Name == "accent" {
				e := p.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					sawEmissive = true
				}
			}
		}
		if !sawEmissive {
			t.Fatalf("%s glow=true: expected non-zero emissive on accent material", style)
		}
	}
}

func TestMeshCoinDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshCoinOptions()
	opts.Style = "pile"
	opts.Count = 15
	opts.Seed = 42

	p1 := filepath.Join(dir, "p1.glb")
	p2 := filepath.Join(dir, "p2.glb")
	if _, err := WriteMeshCoinGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshCoinGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("gen mesh coin GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "p3.glb")
	if _, err := WriteMeshCoinGLB(p3, optsDiff); err != nil {
		t.Fatalf("write 3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read 3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce different pile geometry")
	}
}

func TestMeshCoinInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCoinOptions)
	}{
		{"bad style", func(o *MeshCoinOptions) { o.Style = "bar" }},
		{"neg radius", func(o *MeshCoinOptions) { o.Radius = -0.1 }},
		{"nan radius", func(o *MeshCoinOptions) { o.Radius = math.NaN() }},
		{"inf radius", func(o *MeshCoinOptions) { o.Radius = math.Inf(1) }},
		{"count low", func(o *MeshCoinOptions) { o.Count = 0 }},
		{"count high", func(o *MeshCoinOptions) { o.Count = 41 }},
		{"bad metal color", func(o *MeshCoinOptions) { o.MetalColor = "gold" }},
		{"bad accent color", func(o *MeshCoinOptions) { o.AccentColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCoinOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCoin(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCoinGLB("", DefaultMeshCoinOptions()); err == nil {
		t.Fatalf("expected error for empty output path, got nil")
	}
}
