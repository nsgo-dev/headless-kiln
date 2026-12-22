package mesho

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

func TestMeshOvenAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"range", "pizza", "commercial", "vintage", "bakery", "retro"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "oven",
				"-preset", preset,
				"-lit=true",
				"-cookware=true",
				"-open=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshoven %s exit %d: stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc movnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d want %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshOvenFlagsColorsAndScale(t *testing.T) {
	dir := t.TempDir()
	colors := []string{"steel", "black", "brick", "cream", "red"}

	for _, c := range colors {
		outPath := filepath.Join(dir, "range_"+c+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "oven",
			"-preset", "range",
			"-color", c,
			"-scale", "1.5",
			"-lit=false",
			"-cookware=false",
			"-open=false",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("color %s exit %d: stderr=%s", c, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, outPath) || !strings.Contains(out, "color="+c) || !strings.Contains(out, "lit=false") {
			t.Fatalf("unexpected plain stdout for color %s: %q", c, out)
		}
	}

	// Verify scale doubles bounding box height.
	_, rep1, err := movnBuildScene(movnOptions{Preset: "pizza", Scale: 1.0, Lit: true, Cookware: true, Seed: 7})
	if err != nil {
		t.Fatalf("movnBuildScene 1x: %v", err)
	}
	_, rep2, err := movnBuildScene(movnOptions{Preset: "pizza", Scale: 2.0, Lit: true, Cookware: true, Seed: 7})
	if err != nil {
		t.Fatalf("movnBuildScene 2x: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2x height=%v want ~%v", rep2.BoundsMax[1], rep1.BoundsMax[1]*2.0)
	}

	// Verify lit/cookware toggles affect geometry & material slots.
	_, repFull, err := movnBuildScene(movnOptions{Preset: "range", Scale: 1.0, Lit: true, Cookware: true, Seed: 1})
	if err != nil {
		t.Fatalf("movnBuildScene full: %v", err)
	}
	_, repBare, err := movnBuildScene(movnOptions{Preset: "range", Scale: 1.0, Lit: false, Cookware: false, Seed: 1})
	if err != nil {
		t.Fatalf("movnBuildScene bare: %v", err)
	}
	if repBare.Triangles >= repFull.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", repBare.Triangles, repFull.Triangles)
	}
	if repBare.Submeshes >= repFull.Submeshes {
		t.Fatalf("expected bare submeshes (%d) < full submeshes (%d)", repBare.Submeshes, repFull.Submeshes)
	}
}

func TestMeshOvenDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := movnOptions{Preset: "bakery", Scale: 1.0, Lit: true, Cookware: true, Open: true, Color: "steel", Seed: 99}
	if _, err := movnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := movnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	// Validate mesh invariants across all presets.
	for _, preset := range []string{"range", "pizza", "commercial", "vintage", "bakery", "retro"} {
		built, _, err := movnBuildScene(movnOptions{Preset: preset, Scale: 1.0, Lit: true, Cookware: true, Open: true, Seed: 5})
		if err != nil {
			t.Fatalf("build %s: %v", preset, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %s: attribute length mismatch", preset, p.Material.Name)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: indices not multiple of 3", preset, p.Material.Name)
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %s: index %d out of range %d", preset, p.Material.Name, idx, len(m.Positions))
					}
				}
				for _, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s part %s: non-finite vertex %v", preset, p.Material.Name, v)
					}
				}
			}
		}
	}
}

func TestMeshOvenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "oven.glb")

	cases := [][]string{
		{"gen", "mesh", "oven"},
		{"gen", "mesh", "oven", "extra.glb", "-out", outPath},
		{"gen", "mesh", "oven", "-preset", "microwave", "-out", outPath},
		{"gen", "mesh", "oven", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "oven", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "oven", "-color", "purple", "-out", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
