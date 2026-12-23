package meshdi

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

func TestMeshDiceAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name      string
		diceCount int
		minMats   int
	}{
		{name: "rpg", diceCount: 7, minMats: 5},
		{name: "casino", diceCount: 2, minMats: 6},
		{name: "tavern", diceCount: 3, minMats: 5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dice",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dice %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdicResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.DiceCount != tc.diceCount || !doc.Tray {
				t.Fatalf("unexpected style metadata for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.01 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mdicBuildModel(mdicOptions{
				style:    tc.name,
				scale:    1.0,
				tray:     true,
				segments: mdicDefaultSegments,
				seed:     42,
			})
			if err != nil {
				t.Fatalf("mdicBuildModel(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s non-triangle index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s index out of range: %d >= %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s vertex %d non-finite position", tc.name, p.Material.Name, i)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s vertex %d non-unit normal len=%v", tc.name, p.Material.Name, i, nLen)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
							t.Fatalf("%s part %s vertex %d NaN UV", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshDiceFlagsDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags & seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	baseArgs := []string{"gen", "mesh", "dice", "-style", "rpg", "-scale", "1.2", "-segments", "18", "-seed", "77"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, baseArgs...), "-o", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: stderr=%s", code, stderr.String())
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
		t.Fatalf("gen mesh dice output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Target width/depth/height and tray=false.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dice",
		"-style", "casino",
		"-width", "0.30",
		"-depth", "0.20",
		"-height", "0.10",
		"-tray=true",
		"-segments", "16",
		"-seed", "9",
		"-json",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom dimensions exit %d: stderr=%s", code, stderr.String())
	}
	var doc mdicResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom: %v", err)
	}
	if math.Abs(doc.Width-0.30) > 1e-3 || math.Abs(doc.Depth-0.20) > 1e-3 || math.Abs(doc.Height-0.10) > 1e-3 {
		t.Fatalf("unexpected fitted dims: w=%v d=%v h=%v", doc.Width, doc.Depth, doc.Height)
	}

	// Plain text output and tray=false.
	outNoTray := filepath.Join(dir, "notray.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dice",
		"-style", "tavern",
		"-tray=false",
		"-o", outNoTray,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tavern tray=false exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outNoTray) || !strings.Contains(stdout.String(), "style=tavern") || !strings.Contains(stdout.String(), "tray=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDiceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dice"},
		{"gen", "mesh", "dice", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dice", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "dice", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dice", "-width", "-0.1", "-o", outPath},
		{"gen", "mesh", "dice", "-depth", "-0.1", "-o", outPath},
		{"gen", "mesh", "dice", "-height", "-0.1", "-o", outPath},
		{"gen", "mesh", "dice", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "dice", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "dice", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "dice", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
