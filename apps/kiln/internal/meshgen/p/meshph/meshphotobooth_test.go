package meshph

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

func TestMeshPhotoBoothPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"classic", "purikura", "passport", "vintage", "selfie", "cyber"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mphtBuildScene(mphtOptions{
				Preset:  preset,
				Scale:   1.0,
				Curtain: 0.3,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mphtBuildScene(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 8 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid geometry: pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute count mismatch", preset, p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %v", preset, p.Material.Name, i, pos)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", preset, p.Material.Name, i, nLen)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", preset, p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "photobooth",
				"-preset", preset,
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("cli %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != 8 {
				t.Fatalf("%s expected 8 GLB materials, got %d", preset, len(g.Materials))
			}
		})
	}
}

func TestMeshPhotoBoothFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical args produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "photobooth", "-preset", "purikura", "-scale", "1.25", "-curtain", "0.65", "-lit=true", "-color", "pink", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run(append(append([]string{}, argsBase...), "-out", out), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical options (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Scale proportionality check.
	_, rep1, err := mphtBuildScene(mphtOptions{Preset: "classic", Scale: 1.0, Curtain: 0.25, Lit: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, rep2, err := mphtBuildScene(mphtOptions{Preset: "classic", Scale: 2.0, Curtain: 0.25, Lit: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height scaling, got %.4f vs %.4f", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Curtain closed vs open changes curtain geometry.
	bClosed, _, err := mphtBuildScene(mphtOptions{Preset: "classic", Scale: 1.0, Curtain: 0.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	bOpen, _, err := mphtBuildScene(mphtOptions{Preset: "classic", Scale: 1.0, Curtain: 1.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	curtClosed := bClosed.Drawables[0].Parts[2].Mesh.Positions
	curtOpen := bOpen.Drawables[0].Parts[2].Mesh.Positions
	if len(curtClosed) != len(curtOpen) {
		t.Fatalf("curtain vertex count mismatch: %d vs %d", len(curtClosed), len(curtOpen))
	}
	moved := false
	for i := range curtClosed {
		if math.Abs(float64(curtClosed[i].Z-curtOpen[i].Z)) > 0.1 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected curtain=1.0 to pull curtain vertices compared to curtain=0.0")
	}

	// Lit toggle changes emissive factor on photobooth_lit material.
	bLit, _, err := mphtBuildScene(mphtOptions{Preset: "vintage", Scale: 1.0, Curtain: 0.2, Lit: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	bUnlit, _, err := mphtBuildScene(mphtOptions{Preset: "vintage", Scale: 1.0, Curtain: 0.2, Lit: false, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	litMat := bLit.Drawables[0].Parts[6].Material
	unlitMat := bUnlit.Drawables[0].Parts[6].Material
	if litMat.Emissive.X <= 0 || unlitMat.Emissive.X != 0 || unlitMat.Emissive.Y != 0 || unlitMat.Emissive.Z != 0 {
		t.Fatalf("expected -lit toggle to control emissive: lit=%v unlit=%v", litMat.Emissive, unlitMat.Emissive)
	}

	// All color overrides work cleanly.
	for _, c := range []string{"red", "cream", "pink", "blue", "wood", "cyber"} {
		_, rep, err := mphtBuildScene(mphtOptions{Preset: "classic", Scale: 1.0, Curtain: 0.25, Lit: true, Color: c, Seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
		if rep.Color != c {
			t.Fatalf("expected color %s, got %s", c, rep.Color)
		}
	}
}

func TestMeshPhotoBoothCLIOperationsAndErrors(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "classic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "photobooth",
		"-preset", "classic",
		"-scale", "1.1",
		"-curtain", "0.4",
		"-lit=false",
		"-color", "cream",
		"-seed", "12",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshphotobooth json exit %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mphtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "classic" || doc.Color != "cream" || doc.Lit || doc.Seed != 12 ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	// Plain text output run.
	outPlain := filepath.Join(dir, "cyber.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "photobooth",
		"-preset", "cyber",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshphotobooth plain exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=cyber") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Usage error cases.
	outErr := filepath.Join(dir, "err.glb")
	cases := [][]string{
		{"gen", "mesh", "photobooth"},
		{"gen", "mesh", "photobooth", "extra.glb", "-out", outErr},
		{"gen", "mesh", "photobooth", "-preset", "unknown", "-out", outErr},
		{"gen", "mesh", "photobooth", "-scale", "0", "-out", outErr},
		{"gen", "mesh", "photobooth", "-scale", "100", "-out", outErr},
		{"gen", "mesh", "photobooth", "-curtain", "-0.1", "-out", outErr},
		{"gen", "mesh", "photobooth", "-curtain", "1.5", "-out", outErr},
		{"gen", "mesh", "photobooth", "-color", "neonpurple", "-out", outErr},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
