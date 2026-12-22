package meshga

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

func TestMeshGalleonAllStylesJSON(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{"pirate", 9},
		{"royal", 9},
		{"treasure", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "galleon",
				"-o", outPath,
				"-style", tc.name,
				"-sail", "0.85",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mgalnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style = %q, want %q", doc.Style, tc.name)
			}
			if !doc.Lit || math.Abs(doc.Sail-0.85) > 1e-4 {
				t.Fatalf("unexpected sail/lit: sail=%v lit=%v", doc.Sail, doc.Lit)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 20.0 {
				t.Fatalf("BoundsMax[1] = %v, want tall ship mast height > 20m", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Submeshes {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshGalleonGeometryValidity(t *testing.T) {
	styles := []string{"pirate", "royal", "treasure"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			built, rep, err := mgalnBuild(mgalnOptions{
				Style: st,
				Sail:  0.8,
				Lit:   true,
				Seed:  11,
			})
			if err != nil {
				t.Fatalf("mgalnBuild(%s): %v", st, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded: minY=%v", rep.BoundsMin[1])
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in part %s", p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex %d in part %s: %+v", i, p.Material.Name, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("invalid normal %d in part %s: %+v (len=%v)", i, p.Material.Name, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV %d in part %s: %+v", i, p.Material.Name, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range [0,%d) in part %s", idx, len(m.Positions), p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshGalleonSailLitDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical runs must produce byte-for-byte identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "galleon", "-o", out, "-style", "treasure",
			"-width", "16", "-depth", "38", "-height", "30",
			"-sail", "0.9", "-seed", "42",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=treasure") || !strings.Contains(stdout.String(), "sail=0.90") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Custom dimensions produce exact requested extents and preserve unit normals.
	built, rep, err := mgalnBuild(mgalnOptions{
		Style:  "royal",
		Width:  15.0,
		Depth:  36.0,
		Height: 28.0,
		Sail:   0.75,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mgalnBuild custom dims: %v", err)
	}
	if math.Abs(rep.Width-15.0) > 1e-3 || math.Abs(rep.Depth-36.0) > 1e-3 || math.Abs(rep.Height-28.0) > 1e-3 {
		t.Fatalf("custom dims mismatch: got w=%v d=%v h=%v", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dims not grounded: minY=%v", rep.BoundsMin[1])
	}
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || l < 0.9 || l > 1.1 {
					t.Fatalf("scaled normal %d invalid in %s: len=%v", i, p.Material.Name, l)
				}
			}
		}
	}

	// -lit=false removes emissive glow submesh while keeping geometry valid.
	_, repLit, err := mgalnBuild(mgalnOptions{Style: "treasure", Sail: 0.8, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	_, repUnlit, err := mgalnBuild(mgalnOptions{Style: "treasure", Sail: 0.8, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if repUnlit.Submeshes != repLit.Submeshes-1 {
		t.Fatalf("expected 1 fewer submesh when unlit: unlit=%d lit=%d", repUnlit.Submeshes, repLit.Submeshes)
	}

	// -sail=0.0 (furled) vs -sail=1.0 (full billowing) changes sail geometry cleanly.
	_, repFurled, err := mgalnBuild(mgalnOptions{Style: "pirate", Sail: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build furled: %v", err)
	}
	_, repFull, err := mgalnBuild(mgalnOptions{Style: "pirate", Sail: 1.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build full sail: %v", err)
	}
	if repFurled.Triangles >= repFull.Triangles {
		t.Fatalf("expected furled sails (%d tris) to have fewer triangles than full billowing sails (%d tris)", repFurled.Triangles, repFull.Triangles)
	}
}

func TestMeshGalleonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_o", []string{"gen", "mesh", "galleon"}},
		{"extra_arg", []string{"gen", "mesh", "galleon", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "galleon", "-o", outPath, "-style", "frigate"}},
		{"bad_sail_neg", []string{"gen", "mesh", "galleon", "-o", outPath, "-sail", "-0.1"}},
		{"bad_sail_high", []string{"gen", "mesh", "galleon", "-o", outPath, "-sail", "1.5"}},
		{"bad_width_neg", []string{"gen", "mesh", "galleon", "-o", outPath, "-width", "-2"}},
		{"bad_depth_tiny", []string{"gen", "mesh", "galleon", "-o", outPath, "-depth", "0.2"}},
		{"bad_height_huge", []string{"gen", "mesh", "galleon", "-o", outPath, "-height", "500"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
