package meshk

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKotatsuPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name           string
		defaultColor   string
		expectMaterial string
	}{
		{"classic", "indigo", "kotatsu_futon"},
		{"ryokan", "crimson", "kotatsu_futon"},
		{"modern", "cream", "kotatsu_wood"},
		{"round", "plaid", "kotatsu_futon"},
		{"summer", "matcha", "kotatsu_ember"},
		{"hearth", "indigo", "kotatsu_ember"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "kotatsu",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshkotatsu -preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mktsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.defaultColor {
				t.Fatalf("preset/color = %s/%s, want %s/%s", doc.Preset, doc.Color, tc.name, tc.defaultColor)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 3 {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if !slices.Contains(doc.Materials, tc.expectMaterial) {
				t.Fatalf("preset %s missing expected material %q in %v", tc.name, tc.expectMaterial, doc.Materials)
			}

			// Verify GLB loads cleanly and has matching material count.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials = %d, report submeshes = %d", len(g.Materials), doc.Submeshes)
			}

			// Verify geometry invariants directly on built scene.
			built, _, err := mktsBuild(mktsOptions{
				Preset:   tc.name,
				Scale:    1.0,
				Cushions: 4,
				Tea:      true,
				Tatami:   true,
				Seed:     1,
			})
			if err != nil {
				t.Fatalf("mktsBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: verts=%d indices=%d", p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch on %s", p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %s[%d]: len=%v", p.Material.Name, i, nl)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshKotatsuFlagsAndColors(t *testing.T) {
	dir := t.TempDir()

	// All color themes work.
	for _, col := range []string{"indigo", "crimson", "plaid", "cream", "matcha"} {
		outPath := filepath.Join(dir, "color_"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "kotatsu",
			"-preset", "classic",
			"-color", col,
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: exit=%d stderr=%s", col, code, stderr.String())
		}
		var doc mktsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal color %s: %v", col, err)
		}
		if doc.Color != col {
			t.Fatalf("color = %q, want %q", doc.Color, col)
		}
	}

	// Toggle tatami, tea, cushions, and scale.
	_, repBase, err := mktsBuild(mktsOptions{
		Preset:   "classic",
		Scale:    1.0,
		Cushions: 0,
		Tea:      false,
		Tatami:   false,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mktsBuild base: %v", err)
	}
	if slices.Contains(repBase.Materials, "kotatsu_tatami") {
		t.Fatalf("tatami=false should omit kotatsu_tatami, got %v", repBase.Materials)
	}
	if slices.Contains(repBase.Materials, "kotatsu_mikan") {
		t.Fatalf("tea=false should omit kotatsu_mikan, got %v", repBase.Materials)
	}
	if slices.Contains(repBase.Materials, "kotatsu_cushion") {
		t.Fatalf("cushions=0 should omit kotatsu_cushion, got %v", repBase.Materials)
	}
	if math.Abs(repBase.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tatami=false should still be grounded at y=0, got %v", repBase.BoundsMin)
	}

	_, repFull, err := mktsBuild(mktsOptions{
		Preset:   "classic",
		Scale:    1.0,
		Cushions: 4,
		Tea:      true,
		Tatami:   true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mktsBuild full: %v", err)
	}
	if repFull.Vertices <= repBase.Vertices {
		t.Fatalf("full setpiece vertices (%d) should exceed bare table (%d)", repFull.Vertices, repBase.Vertices)
	}

	_, repScaled, err := mktsBuild(mktsOptions{
		Preset:   "classic",
		Scale:    2.0,
		Cushions: 2,
		Tea:      true,
		Tatami:   true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mktsBuild scaled: %v", err)
	}
	width1 := repFull.BoundsMax[0] - repFull.BoundsMin[0]
	width2 := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(width2-2*width1) > 1e-3 {
		t.Fatalf("scale=2 width=%v, expected 2x scale=1 width=%v", width2, width1)
	}
}

func TestMeshKotatsuDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "kotatsu", "-preset", "ryokan", "-cushions", "3", "-color", "crimson", "-seed", "42", "-out", outA}
	argsB := []string{"gen", "mesh", "kotatsu", "-preset", "ryokan", "-cushions", "3", "-color", "crimson", "-seed", "42", "-out", outB}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
	}

	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=ryokan") || !strings.Contains(stdoutA.String(), "color=crimson") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
}

func TestMeshKotatsuCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kotatsu"},
		{"gen", "mesh", "kotatsu", "extra.glb", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-cushions", "-1", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-cushions", "5", "-out", outPath},
		{"gen", "mesh", "kotatsu", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
