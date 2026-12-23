package meshro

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

func TestMeshRoverAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name     string
		minMats  int
		wantMats []string
	}{
		{
			name:     "science",
			minMats:  7,
			wantMats: []string{"rover_titanium_hull", "rover_foil_gold", "rover_rubber_tread", "rover_solar_panel", "rover_light_emissive"},
		},
		{
			name:     "buggy",
			minMats:  7,
			wantMats: []string{"rover_titanium_hull", "rover_canopy_tinted", "rover_rubber_tread", "rover_foil_gold", "rover_light_emissive"},
		},
		{
			name:     "mining",
			minMats:  8,
			wantMats: []string{"rover_industrial_yellow", "rover_regolith_ore", "rover_rubber_tread", "rover_chrome_steel", "rover_beacon_amber"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "rover",
				"-o", outPath,
				"-style", tc.name,
				"-width", "2.4",
				"-depth", "3.2",
				"-height", "2.2",
				"-segments", "16",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrvrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Segments != 16 || doc.Seed != 42 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < tc.minMats {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d mats=%d (want >=%d)",
					tc.name, doc.Vertices, doc.Triangles, doc.Materials, tc.minMats)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: minY=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("style %s unexpectedly flat: maxY=%v", tc.name, doc.BoundsMax[1])
			}

			// Validate scene mesh integrity directly.
			built, _, err := mrvrBuildScene(mrvrOptions{
				style:    tc.name,
				width:    2.4,
				depth:    3.2,
				height:   2.2,
				segments: 16,
				seed:     42,
			})
			if err != nil {
				t.Fatalf("mrvrBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s has non-finite vertex %+v", p.Material.Name, pos)
						}
					}
					for _, norm := range p.Mesh.Normals {
						l := math.Sqrt(float64(norm.X*norm.X + norm.Y*norm.Y + norm.Z*norm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal %+v (len=%v)", p.Material.Name, norm, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s has non-finite uv %+v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s out-of-range index %d >= %d", p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Verify GLB round-trip via gltf.Load.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("style %s glb materials=%d, report=%d", tc.name, len(g.Materials), doc.Materials)
			}

			matNames := make(map[string]bool, len(g.Materials))
			for _, m := range g.Materials {
				matNames[m.Name] = true
			}
			for _, want := range tc.wantMats {
				if !matNames[want] {
					t.Fatalf("style %s missing expected material %q (got %v)", tc.name, want, matNames)
				}
			}
		})
	}
}

func TestMeshRoverDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "mining_a.glb")
	outB := filepath.Join(dir, "mining_b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{"gen", "mesh", "rover", "-o", outA, "-style", "mining", "-seed", "99"}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: code=%d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=mining") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{"gen", "mesh", "rover", "-o", outB, "-style", "mining", "-seed", "99"}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: code=%d stderr=%s", code, stderrB.String())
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
		t.Fatalf("gen mesh rover output is not deterministic for identical seed and options")
	}
}

func TestMeshRoverCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "rover"},
		{"gen", "mesh", "rover", "extra.glb", "-o", outPath},
		{"gen", "mesh", "rover", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "rover", "-width", "0", "-o", outPath},
		{"gen", "mesh", "rover", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "rover", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "rover", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "rover", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "rover", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
