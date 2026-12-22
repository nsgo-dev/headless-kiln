package meshar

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

func TestMeshArcheryAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"medieval", "olympic", "range", "kyudo", "quiver", "strawbale"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := marcOptions{
				Preset: preset,
				Scale:  1.0,
				Arrows: 5,
				Bows:   2,
				Quiver: true,
				Seed:   42,
			}
			built, rep, err := marcBuildArchery(opts)
			if err != nil {
				t.Fatalf("marcBuildArchery(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset=%q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset %s produced insufficient geometry: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid counts pos=%d idx=%d", preset, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %d attribute length mismatch", preset, pi)
					}
					for vi, p := range m.Positions {
						if !marcIsFinite(float64(p.X)) || !marcIsFinite(float64(p.Y)) || !marcIsFinite(float64(p.Z)) {
							t.Fatalf("preset %s part %d vertex %d non-finite: %+v", preset, pi, vi, p)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !marcIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("preset %s part %d normal %d not unit: %+v (len=%v)", preset, pi, vi, n, nl)
						}
					}
					nVerts := uint32(len(m.Positions))
					for ii, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %d index[%d]=%d out of range [0,%d)", preset, pi, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshArcheryDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outDiffSeed := filepath.Join(dir, "c.glb")

	baseOpts := marcOptions{
		Preset: "medieval",
		Scale:  1.25,
		Arrows: 8,
		Bows:   3,
		Quiver: true,
		Theme:  "woodland",
		Seed:   99,
	}
	if _, err := marcWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := marcWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	diffOpts := baseOpts
	diffOpts.Seed = 100
	if _, err := marcWriteGLB(outDiffSeed, diffOpts); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outDiffSeed)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("mesharchery output is not deterministic for identical options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to change arrow placement")
	}

	// Verify -arrows=0, -bows=0, -quiver=false still builds valid target.
	_, repMin, err := marcBuildArchery(marcOptions{
		Preset: "olympic",
		Scale:  1.0,
		Arrows: 0,
		Bows:   0,
		Quiver: false,
		Theme:  "olympic",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("minimal olympic build: %v", err)
	}
	_, repFull, err := marcBuildArchery(marcOptions{
		Preset: "olympic",
		Scale:  2.0,
		Arrows: 12,
		Bows:   4,
		Quiver: true,
		Theme:  "olympic",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("full olympic build: %v", err)
	}
	if repFull.Triangles <= repMin.Triangles {
		t.Fatalf("expected full build triangles (%d) > minimal (%d)", repFull.Triangles, repMin.Triangles)
	}
	if repFull.BoundsMax[1] <= repMin.BoundsMax[1]*1.5 {
		t.Fatalf("expected scale=2.0 height (%v) > 1.5x scale=1.0 (%v)", repFull.BoundsMax[1], repMin.BoundsMax[1])
	}
}

func TestMeshArcheryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "range.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "archery",
		"-preset", "range",
		"-theme", "medieval",
		"-scale", "1.1",
		"-arrows", "6",
		"-bows", "2",
		"-quiver",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mesharchery range exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marcArcheryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "range" || doc.Theme != "medieval" ||
		doc.Arrows != 6 || doc.Bows != 2 || !doc.Quiver ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for kyudo preset.
	outKyudo := filepath.Join(dir, "kyudo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "archery",
		"-preset", "kyudo",
		"-theme", "kyudo",
		"-arrows", "3",
		"-bows", "1",
		"-quiver=false",
		"-out", outKyudo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mesharchery kyudo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKyudo) || !strings.Contains(stdout.String(), "preset=kyudo") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshArcheryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "archery"},
		{"gen", "mesh", "archery", "extra.glb", "-out", outPath},
		{"gen", "mesh", "archery", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "archery", "-theme", "neon", "-out", outPath},
		{"gen", "mesh", "archery", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "archery", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "archery", "-arrows", "-1", "-out", outPath},
		{"gen", "mesh", "archery", "-arrows", "13", "-out", outPath},
		{"gen", "mesh", "archery", "-bows", "-1", "-out", outPath},
		{"gen", "mesh", "archery", "-bows", "5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
