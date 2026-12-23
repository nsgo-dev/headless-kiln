package meshdr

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

func TestMeshDrydockAllStylesJSON(t *testing.T) {
	styles := []struct {
		name     string
		minMats  int
		minVerts int
	}{
		{"graving", 6, 400},
		{"slipway", 6, 400},
		{"orbital", 5, 400},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "drydock",
				"-o", outPath,
				"-style", tc.name,
				"-width", "20",
				"-depth", "40",
				"-height", "12",
				"-blocks", "8",
				"-gate=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh drydock %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdrdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Width != 20 || doc.Depth != 40 || doc.Height != 12 ||
				doc.Blocks != 8 || !doc.Gate || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Materials < tc.minMats || doc.Submeshes != doc.Materials ||
				doc.Vertices < tc.minVerts || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 4.0 {
				t.Fatalf("BoundsMax[1] = %v, want > 4.0", doc.BoundsMax[1])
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

func TestMeshDrydockMeshValidity(t *testing.T) {
	for _, style := range mdrdStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mdrdBuild(mdrdOptions{
				Style:  style,
				Width:  18,
				Depth:  36,
				Height: 10,
				Blocks: 9,
				Gate:   true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mdrdBuild(%s): %v", style, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", style)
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

func TestMeshDrydockFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "drydock", "-o", p, "-style", "orbital", "-width", "24", "-depth", "48", "-height", "14", "-blocks", "10", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=orbital") || !strings.Contains(stdout.String(), "blocks=10") {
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

	// Verify -gate=true has more triangles than -gate=false across all styles.
	for _, style := range mdrdStyles() {
		_, repGate, err := mdrdBuild(mdrdOptions{Style: style, Width: 18, Depth: 36, Height: 10, Blocks: 8, Gate: true, Seed: 1})
		if err != nil {
			t.Fatalf("build gate=true %s: %v", style, err)
		}
		_, repNoGate, err := mdrdBuild(mdrdOptions{Style: style, Width: 18, Depth: 36, Height: 10, Blocks: 8, Gate: false, Seed: 1})
		if err != nil {
			t.Fatalf("build gate=false %s: %v", style, err)
		}
		if repGate.Triangles <= repNoGate.Triangles {
			t.Fatalf("%s: expected gate=true tris (%d) > gate=false tris (%d)", style, repGate.Triangles, repNoGate.Triangles)
		}
	}

	// Verify more blocks yields more triangles.
	_, repMore, err := mdrdBuild(mdrdOptions{Style: "graving", Width: 18, Depth: 36, Height: 10, Blocks: 14, Gate: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 14 blocks: %v", err)
	}
	_, repLess, err := mdrdBuild(mdrdOptions{Style: "graving", Width: 18, Depth: 36, Height: 10, Blocks: 4, Gate: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 4 blocks: %v", err)
	}
	if repMore.Triangles <= repLess.Triangles {
		t.Fatalf("expected 14 blocks tris (%d) > 4 blocks tris (%d)", repMore.Triangles, repLess.Triangles)
	}

	// Verify larger dimensions produce larger bounds.
	_, repBig, err := mdrdBuild(mdrdOptions{Style: "slipway", Width: 30, Depth: 60, Height: 16, Blocks: 9, Gate: true, Seed: 1})
	if err != nil {
		t.Fatalf("build big: %v", err)
	}
	_, repSmall, err := mdrdBuild(mdrdOptions{Style: "slipway", Width: 12, Depth: 24, Height: 8, Blocks: 9, Gate: true, Seed: 1})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	if (repBig.BoundsMax[0] - repBig.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger width bounds for big slipway")
	}
	if (repBig.BoundsMax[2] - repBig.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected larger depth bounds for big slipway")
	}
}

func TestMeshDrydockUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "drydock"},
		{"gen", "mesh", "drydock", "extra.glb", "-o", outPath},
		{"gen", "mesh", "drydock", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "drydock", "-width", "2", "-o", outPath},
		{"gen", "mesh", "drydock", "-width", "80", "-o", outPath},
		{"gen", "mesh", "drydock", "-depth", "5", "-o", outPath},
		{"gen", "mesh", "drydock", "-depth", "200", "-o", outPath},
		{"gen", "mesh", "drydock", "-height", "1", "-o", outPath},
		{"gen", "mesh", "drydock", "-height", "50", "-o", outPath},
		{"gen", "mesh", "drydock", "-blocks", "2", "-o", outPath},
		{"gen", "mesh", "drydock", "-blocks", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
