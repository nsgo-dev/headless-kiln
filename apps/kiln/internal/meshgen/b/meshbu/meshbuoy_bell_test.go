package meshbu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshBuoyBellAllStylesJSON(t *testing.T) {
	cases := []struct {
		style        string
		preset       string
		defaultColor string
		minMaterials int
	}{
		{"bell", "bell", "red", 8},
		{"gong", "gong", "green", 8},
		{"weather", "discus-weather", "yellow", 7},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "buoy",
				"-o", outPath,
				"-preset", tc.preset,
				"-width", "2.8",
				"-depth", "2.8",
				"-height", "5.5",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh buoy %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mbblResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || doc.Color != tc.defaultColor || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if len(doc.Materials) < tc.minMaterials || doc.Submeshes != len(doc.Materials) || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if math.Abs(doc.BoundsMax[1]-5.5) > 0.25 {
				t.Fatalf("BoundsMax[1] = %v, want ~5.5", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}
}

func TestMeshBuoyBellMeshValidity(t *testing.T) {
	for _, style := range mbblStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mbblBuildScene(mbblOptions{
				Style:  style,
				Width:  mbblDefaultWidth,
				Depth:  mbblDefaultDepth,
				Height: mbblDefaultHeight,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbblBuildScene(%s): %v", style, err)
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

func mbblBeaconEmitSum(built *scenemodel.Built) (float32, bool) {
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "buoy_beacon_lens" {
				return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z, true
			}
		}
	}
	return 0, false
}

func TestMeshBuoyBellDeterminismAndLitToggle(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "buoy", "-o", p, "-preset", "bell", "-color", "green", "-width", "3.0", "-depth", "2.4", "-height", "6.0", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=bell") || !strings.Contains(stdout.String(), "color=green") {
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

	// Verify -lit=true sets non-zero emissive on buoy_beacon_lens while -lit=false clears it.
	builtLit, _, err := mbblBuildScene(mbblOptions{Style: "weather", Width: 2.6, Depth: 2.6, Height: 5.2, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mbblBuildScene(mbblOptions{Style: "weather", Width: 2.6, Depth: 2.6, Height: 5.2, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}

	litSum, okLit := mbblBeaconEmitSum(builtLit)
	darkSum, okDark := mbblBeaconEmitSum(builtDark)
	if !okLit || !okDark {
		t.Fatalf("buoy_beacon_lens material missing (lit=%v, dark=%v)", okLit, okDark)
	}
	if litSum <= 0.5 || darkSum != 0 {
		t.Fatalf("unexpected beacon emissive sums: lit=%v dark=%v", litSum, darkSum)
	}

	// Verify every explicit -color override is accepted.
	for _, col := range mbblColors() {
		_, rep, err := mbblBuildScene(mbblOptions{Style: "bell", Color: col, Width: 2.6, Depth: 2.6, Height: 5.2, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("color = %q, want %q", rep.Color, col)
		}
	}
}

func TestMeshBuoyBellCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "buoy", "-preset", "bell"},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", outPath, "extra"},
		{"gen", "mesh", "buoy", "-o", outPath, "-preset", "unknown"},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", outPath, "-color", "purple"},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", outPath, "-width", "0.1"},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", outPath, "-depth", "99"},
		{"gen", "mesh", "buoy", "-preset", "bell", "-o", outPath, "-height", "0"},
		{"gen", "mesh", "buoy", "-preset", "gong", "-o", outPath, "-bell=false"},
		{"gen", "mesh", "buoy", "-preset", "discus-weather", "-o", outPath, "-diameter", "2"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
