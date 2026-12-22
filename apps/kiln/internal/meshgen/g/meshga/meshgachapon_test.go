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

func TestMeshGachaponPresetsAndGeometry(t *testing.T) {
	presets := []string{"bank", "single", "gumball", "triple", "mini", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mgchBuildScene(mgchOptions{
				Preset:   preset,
				Scale:    1.0,
				Cols:     3,
				Capsules: 12,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mgchBuildScene(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %+v", built)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s has degenerate height: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every part's mesh integrity.
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s invalid counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %s mismatched attributes: pos=%d norm=%d uv=%d", preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, pos := range m.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
						math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("preset %s part %s non-finite position at %d: %v", preset, part.Material.Name, i, pos)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("preset %s part %s out-of-range index %d >= %d", preset, part.Material.Name, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshGachaponDeterminismAndScale(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mgchOptions{
		Preset:   "bank",
		Scale:    1.0,
		Cols:     2,
		Capsules: 10,
		Color:    "yellow",
		Seed:     99,
	}
	repA, err := mgchWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgchWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical GLB for identical seed and options")
	}

	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mgchWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// Verify -scale doubles the overall height cleanly and keeps Y=0 grounding.
	optsScaled := opts
	optsScaled.Scale = 2.0
	_, repScaled, err := mgchBuildScene(optsScaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repA.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: base=%v scaled=%v", repA.BoundsMax[1], repScaled.BoundsMax[1])
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled model not grounded at Y=0: %v", repScaled.BoundsMin)
	}
}

func TestMeshGachaponCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBank := filepath.Join(dir, "bank.glb")

	// JSON run for Japanese street gachapon bank.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gachapon",
		"-preset", "bank",
		"-cols", "4",
		"-capsules", "16",
		"-color", "white",
		"-scale", "1.2",
		"-seed", "7",
		"-json",
		"-out", outBank,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgachapon bank exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBank ||
		doc.Preset != "bank" || doc.Cols != 4 || doc.Capsules != 16 ||
		doc.Color != "white" || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBank)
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

	// Plain text run for classic red gumball machine.
	outGumball := filepath.Join(dir, "gumball.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gachapon",
		"-preset", "gumball",
		"-capsules", "20",
		"-out", outGumball,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgachapon gumball exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGumball) || !strings.Contains(stdout.String(), "preset=gumball") || !strings.Contains(stdout.String(), "color=red") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Cyber preset with custom color and cols.
	outCyber := filepath.Join(dir, "cyber.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gachapon",
		"-preset", "cyber",
		"-cols", "2",
		"-capsules", "8",
		"-color", "cyber",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgachapon cyber exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=cyber") || !strings.Contains(stdout.String(), "cols=2") {
		t.Fatalf("unexpected cyber stdout: %q", stdout.String())
	}
}

func TestMeshGachaponCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gachapon"},
		{"gen", "mesh", "gachapon", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gachapon", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "gachapon", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "gachapon", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "gachapon", "-cols", "0", "-out", outPath},
		{"gen", "mesh", "gachapon", "-cols", "5", "-out", outPath},
		{"gen", "mesh", "gachapon", "-capsules", "5", "-out", outPath},
		{"gen", "mesh", "gachapon", "-capsules", "25", "-out", outPath},
		{"gen", "mesh", "gachapon", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
