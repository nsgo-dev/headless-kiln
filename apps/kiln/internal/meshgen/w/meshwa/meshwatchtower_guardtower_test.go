package meshwa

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

func TestMeshGuardTowerAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"military", "frontier", "scifi"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mgdtCommand}, []string{
				"gen", "mesh", "watchtower",
				"-style", style,
				"-width", "3.4",
				"-depth", "3.4",
				"-height", "9.0",
				"-spotlight=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh watchtower %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgdtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s expected grounded at Y=0, got boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 6.0 {
				t.Fatalf("%s expected tall watchtower height, got boundsMax=%v", style, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s expected %d GLB materials, got %d", style, doc.Submeshes, len(g.Materials))
			}

			// Validate built mesh buffers directly.
			built, _, err := mgdtBuild(mgdtOptions{
				Style:       style,
				Width:       3.4,
				Depth:       3.4,
				Height:      9.0,
				Searchlight: true,
				Seed:        7,
			})
			if err != nil {
				t.Fatalf("mgdtBuild(%s): %v", style, err)
			}
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid buffer lengths: pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d", style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if !mgdtIsFinite(float64(p.X)) || !mgdtIsFinite(float64(p.Y)) || !mgdtIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%f)", style, part.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range m.UVs {
						if !mgdtIsFinite(float64(uv.X)) || !mgdtIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s non-finite uv at %d: %+v", style, part.Material.Name, i, uv)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", style, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshGuardTowerDimensionsAndSearchlightToggle(t *testing.T) {
	_, shortRep, err := mgdtBuild(mgdtOptions{Style: "military", Width: 3.0, Depth: 3.0, Height: 6.0, Searchlight: true, Seed: 1})
	if err != nil {
		t.Fatalf("short military: %v", err)
	}
	_, tallRep, err := mgdtBuild(mgdtOptions{Style: "military", Width: 3.0, Depth: 3.0, Height: 14.0, Searchlight: true, Seed: 1})
	if err != nil {
		t.Fatalf("tall military: %v", err)
	}
	if tallRep.BoundsMax[1] <= shortRep.BoundsMax[1]+5.0 {
		t.Fatalf("expected taller tower to increase height significantly: short=%.3f tall=%.3f", shortRep.BoundsMax[1], tallRep.BoundsMax[1])
	}

	_, noLight, err := mgdtBuild(mgdtOptions{Style: "military", Width: 3.0, Depth: 3.0, Height: 8.5, Searchlight: false, Seed: 1})
	if err != nil {
		t.Fatalf("no searchlight: %v", err)
	}
	_, withLight, err := mgdtBuild(mgdtOptions{Style: "military", Width: 3.0, Depth: 3.0, Height: 8.5, Searchlight: true, Seed: 1})
	if err != nil {
		t.Fatalf("with searchlight: %v", err)
	}
	if noLight.Triangles >= withLight.Triangles {
		t.Fatalf("expected searchlight=false to have fewer triangles: noLight=%d withLight=%d", noLight.Triangles, withLight.Triangles)
	}

	// Plain text output check
	dir := t.TempDir()
	out := filepath.Join(dir, "frontier.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mgdtCommand}, []string{
		"gen", "mesh", "watchtower",
		"-style", "frontier",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain frontier run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=frontier") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGuardTowerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mgdtCommand}, []string{
			"gen", "mesh", "watchtower",
			"-style", "scifi",
			"-width", "3.6",
			"-depth", "3.6",
			"-height", "10.0",
			"-spotlight=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(aBytes), len(bBytes))
	}
}

func TestMeshGuardTowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "watchtower"},
		{"gen", "mesh", "watchtower", "extra.glb", "-o", outPath},
		{"gen", "mesh", "watchtower", "-style", "medieval", "-o", outPath},
		{"gen", "mesh", "watchtower", "-width", "0", "-o", outPath},
		{"gen", "mesh", "watchtower", "-width", "15", "-o", outPath},
		{"gen", "mesh", "watchtower", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "watchtower", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "watchtower", "-height", "30.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mgdtCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
