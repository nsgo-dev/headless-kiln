package meshra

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

func TestMeshRainGaugeAllStylesJSON(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{mrggStyleGarden, 5},
		{mrggStyleTipping, 6},
		{mrggStyleFarm, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "raingauge",
				"-o", outPath,
				"-style", tc.name,
				"-width", "0.40",
				"-depth", "0.40",
				"-height", "1.30",
				"-water-level", "0.55",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc mrggResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style=%q, want %q", doc.Style, tc.name)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < tc.minMats || doc.Submeshes != doc.Materials {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if math.Abs(doc.BoundsMax[1]-1.30) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want 1.30", doc.BoundsMax[1])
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

func TestMeshRainGaugeMeshValidity(t *testing.T) {
	for _, style := range []string{mrggStyleGarden, mrggStyleTipping, mrggStyleFarm} {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mrggBuild(mrggOptions{
				Style:      style,
				Width:      mrggDefaultWidth,
				Depth:      mrggDefaultDepth,
				Height:     mrggDefaultHeight,
				WaterLevel: 0.5,
				Seed:       3,
			})
			if err != nil {
				t.Fatalf("mrggBuild(%s): %v", style, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded: minY=%v", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-mrggDefaultHeight) > 1e-4 {
				t.Fatalf("height=%v, want %v", rep.BoundsMax[1], mrggDefaultHeight)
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
						if math.IsNaN(l) || l < 0.5 || l > 1.5 {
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

func TestMeshRainGaugeDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Identical invocations must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "raingauge", "-o", out, "-style", "tipping",
			"-width", "0.45", "-depth", "0.45", "-height", "1.40",
			"-water-level", "0.35", "-seed", "42",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=tipping") {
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

	// Water level 0 omits rainwater submesh.
	_, repDry, err := mrggBuild(mrggOptions{
		Style: mrggStyleGarden, Width: 0.36, Depth: 0.36, Height: 1.25, WaterLevel: 0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build dry: %v", err)
	}
	_, repWet, err := mrggBuild(mrggOptions{
		Style: mrggStyleGarden, Width: 0.36, Depth: 0.36, Height: 1.25, WaterLevel: 0.65, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build wet: %v", err)
	}
	if repDry.Materials != repWet.Materials-1 {
		t.Fatalf("dry materials=%d, wet materials=%d, want dry == wet-1", repDry.Materials, repWet.Materials)
	}
	if repDry.Triangles >= repWet.Triangles {
		t.Fatalf("expected fewer triangles when dry: dry=%d wet=%d", repDry.Triangles, repWet.Triangles)
	}

	// Custom height scales vertical bounds proportionally.
	_, repTall, err := mrggBuild(mrggOptions{
		Style: mrggStyleFarm, Width: 0.40, Depth: 0.40, Height: 2.20, WaterLevel: 0.4, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build tall: %v", err)
	}
	if math.Abs(repTall.BoundsMax[1]-2.20) > 1e-3 {
		t.Fatalf("tall height=%v, want 2.20", repTall.BoundsMax[1])
	}
}

func TestMeshRainGaugeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "raingauge"}},
		{"extra_arg", []string{"gen", "mesh", "raingauge", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "raingauge", "-o", outPath, "-style", "barometer"}},
		{"bad_width_low", []string{"gen", "mesh", "raingauge", "-o", outPath, "-width", "0.01"}},
		{"bad_depth_high", []string{"gen", "mesh", "raingauge", "-o", outPath, "-depth", "20"}},
		{"bad_height_low", []string{"gen", "mesh", "raingauge", "-o", outPath, "-height", "0.05"}},
		{"bad_water_neg", []string{"gen", "mesh", "raingauge", "-o", outPath, "-water-level", "-0.1"}},
		{"bad_water_over", []string{"gen", "mesh", "raingauge", "-o", outPath, "-water-level", "1.5"}},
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
