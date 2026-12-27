package meshcan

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshRoyalBedAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name     string
		minMats  int
		wantDais bool
	}{
		{name: "fourposter", minMats: 4, wantDais: false},
		{name: "baroque", minMats: 4, wantDais: false},
		{name: "gothic", minMats: 4, wantDais: false},
		{name: "oriental", minMats: 4, wantDais: false},
		{name: "noble", minMats: 5, wantDais: false},
		{name: "dais", minMats: 6, wantDais: true},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mrybCommand}, []string{
				"gen", "mesh", "canopybed",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh canopybed %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrybResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Dais != tc.wantDais {
				t.Fatalf("preset %s: dais=%t, want %t", tc.name, doc.Dais, tc.wantDais)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded y=0, got boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("preset %s: unexpectedly short bed boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("preset %s: expected >= %d materials in GLB, got %d", tc.name, tc.minMats, len(g.Materials))
			}

			// Direct mesh validity check on built scene.
			built, _, err := mrybBuildScene(mrybOptions{
				Preset:   tc.name,
				Scale:    1.0,
				Curtains: tc.name != "noble",
				Pillows:  4,
				Dais:     tc.wantDais,
				Color:    mrybDefaultColorForPreset(tc.name),
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mrybBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid lengths: pos=%d idx=%d", tc.name, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute mismatch", tc.name, p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s non-finite pos[%d]=%v", tc.name, p.Material.Name, i, pos)
						}
						n := m.Normals[i]
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s non-unit normal[%d]=%v (len=%v)", tc.name, p.Material.Name, i, n, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s out-of-bounds index %d >= %d", tc.name, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshRoyalBedFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mrybCommand}, []string{
			"gen", "mesh", "canopybed",
			"-style", "baroque",
			"-scale", "1.25",
			"-drapes=true",
			"-pillows", "6",
			"-dais=true",
			"-color", "ivory",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=baroque") || !strings.Contains(stdout.String(), "color=ivory") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Curtains toggle: curtains=true must have more triangles than curtains=false.
	_, repWithCurtains, err := mrybBuildScene(mrybOptions{
		Preset: "fourposter", Scale: 1, Curtains: true, Pillows: 4, Dais: false, Color: "crimson", Seed: 1,
	})
	if err != nil {
		t.Fatalf("with curtains: %v", err)
	}
	_, repNoCurtains, err := mrybBuildScene(mrybOptions{
		Preset: "fourposter", Scale: 1, Curtains: false, Pillows: 4, Dais: false, Color: "crimson", Seed: 1,
	})
	if err != nil {
		t.Fatalf("no curtains: %v", err)
	}
	if repWithCurtains.Triangles <= repNoCurtains.Triangles {
		t.Fatalf("expected curtains=true tris (%d) > curtains=false tris (%d)", repWithCurtains.Triangles, repNoCurtains.Triangles)
	}

	// Pillows count 2..6 increases triangle count monotonically.
	prevTris := 0
	for p := 2; p <= 6; p++ {
		_, rep, err := mrybBuildScene(mrybOptions{
			Preset: "noble", Scale: 1, Curtains: false, Pillows: p, Dais: false, Color: "emerald", Seed: 3,
		})
		if err != nil {
			t.Fatalf("pillows=%d: %v", p, err)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected pillows=%d tris (%d) > prev (%d)", p, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}

	// Scale doubles height proportionally.
	_, rep1x, err := mrybBuildScene(mrybOptions{
		Preset: "fourposter", Scale: 1.0, Curtains: true, Pillows: 4, Dais: false, Color: "crimson", Seed: 1,
	})
	if err != nil {
		t.Fatalf("1x: %v", err)
	}
	_, rep2x, err := mrybBuildScene(mrybOptions{
		Preset: "fourposter", Scale: 2.0, Curtains: true, Pillows: 4, Dais: false, Color: "crimson", Seed: 1,
	})
	if err != nil {
		t.Fatalf("2x: %v", err)
	}
	if math.Abs(rep2x.BoundsMax[1]-rep1x.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", rep1x.BoundsMax[1]*2.0, rep2x.BoundsMax[1])
	}

	// Dais flag adds dais_carpet material and elevates bed height.
	_, repDais, err := mrybBuildScene(mrybOptions{
		Preset: "fourposter", Scale: 1.0, Curtains: true, Pillows: 4, Dais: true, Color: "royal", Seed: 1,
	})
	if err != nil {
		t.Fatalf("dais: %v", err)
	}
	if !slices.Contains(repDais.Materials, "dais_carpet") {
		t.Fatalf("expected dais_carpet material, got %v", repDais.Materials)
	}
	if repDais.BoundsMax[1] <= rep1x.BoundsMax[1]+0.2 {
		t.Fatalf("expected dais to raise bed height: with=%v without=%v", repDais.BoundsMax[1], rep1x.BoundsMax[1])
	}

	// All 5 named colors succeed.
	for _, col := range []string{"crimson", "royal", "emerald", "ivory", "gothic"} {
		_, rep, err := mrybBuildScene(mrybOptions{
			Preset: "oriental", Scale: 1.0, Curtains: true, Pillows: 4, Dais: false, Color: col, Seed: 5,
		})
		if err != nil || rep.Color != col {
			t.Fatalf("color %s failed: err=%v rep=%+v", col, err, rep)
		}
	}
}

func TestMeshRoyalBedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "canopybed"},
		{"gen", "mesh", "canopybed", "extra.glb", "-o", outPath},
		{"gen", "mesh", "canopybed", "-style", "invalid", "-o", outPath},
		{"gen", "mesh", "canopybed", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "canopybed", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "canopybed", "-scale", "11", "-o", outPath},
		{"gen", "mesh", "canopybed", "-pillows", "1", "-o", outPath},
		{"gen", "mesh", "canopybed", "-pillows", "7", "-o", outPath},
		{"gen", "mesh", "canopybed", "-color", "neon", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mrybCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
