package meshde

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDestroyerAllStylesJSON(t *testing.T) {
	styles := []struct {
		name     string
		minMats  int
		minVerts int
	}{
		{"stealth", 9, 500},
		{"ww2", 9, 500},
		{"corvette", 9, 500},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "destroyer",
				"-o", outPath,
				"-style", tc.name,
				"-width", "16",
				"-depth", "90",
				"-height", "22",
				"-turret", "30",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh destroyer %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdstrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Width != 16 || doc.Depth != 90 || doc.Height != 22 ||
				doc.Turret != 30 || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Materials < tc.minMats || doc.Submeshes != doc.Materials ||
				doc.Vertices < tc.minVerts || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 10.0 {
				t.Fatalf("BoundsMax[1] = %v, want > 10.0", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshDestroyerMeshValidity(t *testing.T) {
	for _, style := range mdstrStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mdstrBuild(mdstrOptions{
				Style:  style,
				Width:  14,
				Depth:  84,
				Height: 20,
				Turret: -25,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mdstrBuild(%s): %v", style, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0", rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3 in %s/%s", style, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s/%s: %v", i, style, p.Material.Name, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s/%s: %v (len=%v)", i, style, p.Material.Name, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s/%s: %v", i, style, p.Material.Name, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range (%d >= %d) in %s/%s", i, idx, nPos, style, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshDestroyerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "destroyer", "-o", p, "-style", "corvette", "-width", "12", "-depth", "70", "-height", "18", "-turret", "45", "-lit=true", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=corvette") || !strings.Contains(stdout.String(), "turret=45.0") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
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
		t.Fatalf("non-deterministic GLB output (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}

	// Verify -lit=true adds emissive nav/floodlights and more materials than -lit=false across all styles.
	for _, style := range mdstrStyles() {
		_, repLit, err := mdstrBuild(mdstrOptions{Style: style, Width: 14, Depth: 84, Height: 20, Turret: 0, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("build lit=true %s: %v", style, err)
		}
		_, repUnlit, err := mdstrBuild(mdstrOptions{Style: style, Width: 14, Depth: 84, Height: 20, Turret: 0, Lit: false, Seed: 1})
		if err != nil {
			t.Fatalf("build lit=false %s: %v", style, err)
		}
		if repLit.Materials <= repUnlit.Materials {
			t.Fatalf("%s: expected lit=true materials (%d) > lit=false materials (%d)", style, repLit.Materials, repUnlit.Materials)
		}
		if repLit.Triangles <= repUnlit.Triangles {
			t.Fatalf("%s: expected lit=true tris (%d) > lit=false tris (%d)", style, repLit.Triangles, repUnlit.Triangles)
		}
	}

	// Verify -turret angle rotates the forward bow gun (GLB bytes differ between 0 and 55 deg).
	outT0 := filepath.Join(dir, "turret0.glb")
	outT55 := filepath.Join(dir, "turret55.glb")
	if _, err := mdstrWriteGLB(outT0, mdstrOptions{Style: "stealth", Width: 14, Depth: 84, Height: 20, Turret: 0, Lit: true, Seed: 1}); err != nil {
		t.Fatalf("write turret 0: %v", err)
	}
	if _, err := mdstrWriteGLB(outT55, mdstrOptions{Style: "stealth", Width: 14, Depth: 84, Height: 20, Turret: 55, Lit: true, Seed: 1}); err != nil {
		t.Fatalf("write turret 55: %v", err)
	}
	b0, _ := os.ReadFile(outT0)
	b55, _ := os.ReadFile(outT55)
	if bytes.Equal(b0, b55) {
		t.Fatalf("expected different GLB output when -turret changes from 0 to 55")
	}

	// Verify custom dimensions produce larger bounds.
	_, repBig, err := mdstrBuild(mdstrOptions{Style: "ww2", Width: 22, Depth: 120, Height: 30, Turret: -15, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build big: %v", err)
	}
	_, repSmall, err := mdstrBuild(mdstrOptions{Style: "ww2", Width: 10, Depth: 60, Height: 14, Turret: -15, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	if (repBig.BoundsMax[0] - repBig.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger width bounds for big destroyer")
	}
	if (repBig.BoundsMax[1] - repBig.BoundsMin[1]) <= (repSmall.BoundsMax[1] - repSmall.BoundsMin[1]) {
		t.Fatalf("expected larger height bounds for big destroyer")
	}
	if (repBig.BoundsMax[2] - repBig.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected larger depth bounds for big destroyer")
	}
}

func TestMeshDestroyerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "destroyer"},
		{"gen", "mesh", "destroyer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "destroyer", "-style", "battleship", "-o", outPath},
		{"gen", "mesh", "destroyer", "-width", "2", "-o", outPath},
		{"gen", "mesh", "destroyer", "-width", "50", "-o", outPath},
		{"gen", "mesh", "destroyer", "-depth", "10", "-o", outPath},
		{"gen", "mesh", "destroyer", "-depth", "300", "-o", outPath},
		{"gen", "mesh", "destroyer", "-height", "2", "-o", outPath},
		{"gen", "mesh", "destroyer", "-height", "80", "-o", outPath},
		{"gen", "mesh", "destroyer", "-turret", "-75", "-o", outPath},
		{"gen", "mesh", "destroyer", "-turret", "75", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
