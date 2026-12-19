package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPagodaAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		wantTiers    int
		wantWidth    float64
		wantHeight   float64
		minMaterials int
	}{
		{"japanese", 5, 6.0, 16.0, 6},
		{"chinese", 5, 6.0, 16.0, 6},
		{"castle", 3, 6.0, 16.0, 6},
		{"stone", 3, 1.6, 3.6, 4},
		{"belltower", 2, 6.0, 16.0, 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPagodaOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshPagoda(opts)
			if err != nil {
				t.Fatalf("BuildMeshPagoda(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Tiers != tc.wantTiers {
				t.Fatalf("tiers = %d, want %d", rep.Tiers, tc.wantTiers)
			}
			if math.Abs(rep.Width-tc.wantWidth) > 1e-6 || math.Abs(rep.Height-tc.wantHeight) > 1e-6 {
				t.Fatalf("dims = (%v, %v), want (%v, %v)", rep.Width, rep.Height, tc.wantWidth, tc.wantHeight)
			}
			if !rep.Lit {
				t.Fatalf("expected default Lit=true")
			}
			if rep.Vertices < 100 || rep.Triangles < 50 {
				t.Fatalf("unexpectedly small mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < tc.minMaterials {
				t.Fatalf("materials = %v (count %d), want >= %d", rep.Materials, len(rep.Materials), tc.minMaterials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-tc.wantHeight) > tc.wantHeight*0.12 {
				t.Fatalf("height mismatch: boundsMax.Y=%v, want ~%v", rep.BoundsMax[1], tc.wantHeight)
			}

			// Verify every mesh part has valid unit normals, finite UVs, and valid indices.
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					if len(p.Mesh.Positions) != len(p.Mesh.Normals) || len(p.Mesh.Positions) != len(p.Mesh.UVs) {
						t.Fatalf("mismatched vertex attributes in %s", p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s[%d]: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s[%d]: %v", p.Material.Name, i, uv)
						}
					}
					nVerts := uint32(len(p.Mesh.Positions))
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range %d in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}

			// Round-trip GLB write & gltf.Load.
			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshPagodaGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshPagodaGLB(%s) failed: %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("loaded GLB materials = %d, want >= %d", len(g.Materials), tc.minMaterials)
			}
		})
	}
}

func TestMeshPagodaTiersAndLit(t *testing.T) {
	// Higher tiers should generate more geometry.
	opts2 := DefaultMeshPagodaOptions()
	opts2.Style = "japanese"
	opts2.Tiers = 2
	_, rep2, err := BuildMeshPagoda(opts2)
	if err != nil {
		t.Fatalf("2-tier build failed: %v", err)
	}

	opts7 := DefaultMeshPagodaOptions()
	opts7.Style = "japanese"
	opts7.Tiers = 7
	_, rep7, err := BuildMeshPagoda(opts7)
	if err != nil {
		t.Fatalf("7-tier build failed: %v", err)
	}
	if rep7.Triangles <= rep2.Triangles {
		t.Fatalf("expected 7-tier tris (%d) > 2-tier tris (%d)", rep7.Triangles, rep2.Triangles)
	}

	// Lit=true vs Lit=false should toggle emissive glow on pagoda_shoji.
	checkEmissive := func(lit bool) bool {
		opts := DefaultMeshPagodaOptions()
		opts.Style = "japanese"
		opts.Lit = lit
		built, _, err := BuildMeshPagoda(opts)
		if err != nil {
			t.Fatalf("build lit=%v failed: %v", lit, err)
		}
		for _, dr := range built.Drawables {
			for _, p := range dr.Parts {
				if p.Material.Name == "pagoda_shoji" {
					e := p.Material.Emissive
					return e.X > 0 || e.Y > 0 || e.Z > 0
				}
			}
		}
		t.Fatalf("pagoda_shoji material not found for lit=%v", lit)
		return false
	}

	if !checkEmissive(true) {
		t.Fatalf("expected non-zero emissive on pagoda_shoji when lit=true")
	}
	if checkEmissive(false) {
		t.Fatalf("expected zero emissive on pagoda_shoji when lit=false")
	}
}

func TestMeshPagodaDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshPagodaOptions{
		Style:     "chinese",
		Tiers:     5,
		Width:     6.5,
		Height:    18.0,
		Lit:       true,
		WallColor: "#dfd0bc",
		RoofColor: "#1f4a3f",
		TrimColor: "#9e1c16",
	}

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	r1, err := WriteMeshPagodaGLB(p1, opts)
	if err != nil {
		t.Fatalf("first write: %v", err)
	}
	r2, err := WriteMeshPagodaGLB(p2, opts)
	if err != nil {
		t.Fatalf("second write: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles || r1.BoundsMax != r2.BoundsMax {
		t.Fatalf("non-deterministic reports: %+v vs %+v", r1, r2)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}
}

func TestMeshPagodaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshPagodaOptions
	}{
		{"invalid style", MeshPagodaOptions{Style: "pyramid", Lit: true}},
		{"tiers too low", MeshPagodaOptions{Style: "japanese", Tiers: 1, Lit: true}},
		{"tiers too high", MeshPagodaOptions{Style: "japanese", Tiers: 8, Lit: true}},
		{"width too small", MeshPagodaOptions{Style: "japanese", Width: 0.1, Lit: true}},
		{"width too large", MeshPagodaOptions{Style: "japanese", Width: 99, Lit: true}},
		{"width NaN", MeshPagodaOptions{Style: "japanese", Width: math.NaN(), Lit: true}},
		{"height too small", MeshPagodaOptions{Style: "japanese", Height: 0.2, Lit: true}},
		{"height Inf", MeshPagodaOptions{Style: "japanese", Height: math.Inf(1), Lit: true}},
		{"bad wall color", MeshPagodaOptions{Style: "japanese", WallColor: "zzz", Lit: true}},
		{"bad roof color", MeshPagodaOptions{Style: "japanese", RoofColor: "#12345", Lit: true}},
		{"bad trim color", MeshPagodaOptions{Style: "japanese", TrimColor: "nothex", Lit: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshPagoda(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPagodaGLB("", DefaultMeshPagodaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
