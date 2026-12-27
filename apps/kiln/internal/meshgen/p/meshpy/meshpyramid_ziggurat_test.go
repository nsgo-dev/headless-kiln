package meshpy

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshZigguratStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		style          string
		expectMaterial []string
	}{
		{
			style:          "mesopotamian",
			expectMaterial: []string{"ziggurat_masonry", "ziggurat_trim", "ziggurat_sanctuary", "ziggurat_metal", "ziggurat_dark", "ziggurat_glow"},
		},
		{
			style:          "mayan",
			expectMaterial: []string{"ziggurat_masonry", "ziggurat_trim", "ziggurat_sanctuary", "ziggurat_metal", "ziggurat_foliage", "ziggurat_dark", "ziggurat_glow"},
		},
		{
			style:          "obsidian",
			expectMaterial: []string{"ziggurat_masonry", "ziggurat_trim", "ziggurat_sanctuary", "ziggurat_metal", "ziggurat_glow"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mzgrtCommand}, []string{
				"gen", "mesh", "pyramid",
				"-style", tc.style,
				"-tiers", "4",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh pyramid %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mzgrtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Tiers != 4 || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != len(doc.Materials) {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.style, doc)
			}
			for _, wantMat := range tc.expectMaterial {
				if !mzgrtHasMat(doc.Materials, wantMat) {
					t.Fatalf("style %s missing expected material %q in %v", tc.style, wantMat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 10.0 {
				t.Fatalf("style %s height too small: boundsMax=%v", tc.style, doc.BoundsMax)
			}

			// Verify GLB loads cleanly via gltf.Load.
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.style, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mzgrtBuildModel(mzgrtOptions{
				Style: tc.style,
				Tiers: 4,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mzgrtBuildModel %s: %v", tc.style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid counts verts=%d indices=%d", tc.style, part.Material.Name, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute length mismatch", tc.style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mzgrtVec3Finite(v.X, v.Y, v.Z) {
							t.Fatalf("%s part %s non-finite vertex %v", tc.style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !mzgrtVec2Finite(uv.X, uv.Y) {
							t.Fatalf("%s part %s non-finite UV %v", tc.style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						if !mzgrtVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("%s part %s non-finite normal %v", tc.style, part.Material.Name, n)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.style, part.Material.Name, n, l)
						}
					}
					if part.Material.Name == "ziggurat_glow" {
						if part.Material.Emissive.X <= 0 && part.Material.Emissive.Y <= 0 && part.Material.Emissive.Z <= 0 {
							t.Fatalf("%s glow material must be emissive, got %+v", tc.style, part.Material.Emissive)
						}
					}
				}
			}
		})
	}
}

func TestMeshZigguratTiersLitAndDimensions(t *testing.T) {
	// More tiers increases geometry complexity.
	_, rep3, err := mzgrtBuildModel(mzgrtOptions{
		Style: "mesopotamian",
		Tiers: 3,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("3-tier build: %v", err)
	}
	_, rep7, err := mzgrtBuildModel(mzgrtOptions{
		Style: "mesopotamian",
		Tiers: 7,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("7-tier build: %v", err)
	}
	if rep7.Triangles <= rep3.Triangles {
		t.Fatalf("expected 7-tier tris (%d) > 3-tier tris (%d)", rep7.Triangles, rep3.Triangles)
	}

	// Unlit (-lit=false) omits the emissive ziggurat_glow material across all styles.
	for _, st := range []string{"mesopotamian", "mayan", "obsidian"} {
		_, unlitRep, err := mzgrtBuildModel(mzgrtOptions{
			Style: st,
			Tiers: 4,
			Lit:   false,
			Seed:  11,
		})
		if err != nil {
			t.Fatalf("unlit %s build: %v", st, err)
		}
		if mzgrtHasMat(unlitRep.Materials, "ziggurat_glow") {
			t.Fatalf("unlit %s should not emit ziggurat_glow: %v", st, unlitRep.Materials)
		}
		if math.Abs(unlitRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("unlit %s not grounded at y=0: boundsMin=%v", st, unlitRep.BoundsMin)
		}
	}

	// Custom dimensions (-width, -depth, -height) scale bounds proportionally.
	_, smallRep, err := mzgrtBuildModel(mzgrtOptions{
		Style:  "mayan",
		Width:  10.0,
		Depth:  10.0,
		Height: 7.0,
		Tiers:  3,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("small mayan build: %v", err)
	}
	_, largeRep, err := mzgrtBuildModel(mzgrtOptions{
		Style:  "mayan",
		Width:  36.0,
		Depth:  34.0,
		Height: 24.0,
		Tiers:  6,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("large mayan build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX+20.0 {
		t.Fatalf("expected wider footprint: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+14.0 {
		t.Fatalf("expected taller ziggurat: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshZigguratDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mzgrtOptions{
		Style: "obsidian",
		Tiers: 5,
		Lit:   true,
		Seed:  99,
	}
	if _, err := mzgrtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mzgrtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("gen mesh pyramid output is not byte-for-byte deterministic")
	}
}

func TestMeshZigguratUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	badCases := [][]string{
		{"gen", "mesh", "pyramid"},
		{"gen", "mesh", "pyramid", "-o", out, "extra"},
		{"gen", "mesh", "pyramid", "-o", out, "-style", "aztec"},
		{"gen", "mesh", "pyramid", "-o", out, "-width", "2.0"},
		{"gen", "mesh", "pyramid", "-o", out, "-width", "99.0"},
		{"gen", "mesh", "pyramid", "-o", out, "-depth", "3.0"},
		{"gen", "mesh", "pyramid", "-o", out, "-height", "2.0"},
		{"gen", "mesh", "pyramid", "-o", out, "-tiers", "2"},
		{"gen", "mesh", "pyramid", "-o", out, "-tiers", "8"},
	}
	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mzgrtCommand}, args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Plain text output smoke check.
	var stdout, stderr bytes.Buffer
	okOut := filepath.Join(dir, "plain.glb")
	if code := clikit.Run([]*clikit.Command{mzgrtCommand}, []string{"gen", "mesh", "pyramid", "-style", "mayan", "-tiers", "5", "-lit=false", "-o", okOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), okOut) || !strings.Contains(stdout.String(), "style=mayan") || !strings.Contains(stdout.String(), "tiers=5") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func mzgrtHasMat(mats []string, name string) bool {
	for _, m := range mats {
		if m == name {
			return true
		}
	}
	return false
}

func mzgrtVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}

func mzgrtVec2Finite(x, y float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0)
}
