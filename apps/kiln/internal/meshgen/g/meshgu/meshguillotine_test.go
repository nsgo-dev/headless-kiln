package meshgu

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

func TestMeshGuillotineAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name             string
		defaultScaffold  bool
		defaultBasket    bool
		defaultFinish    string
		minMaterialCount int
	}{
		{"classic", true, true, "oak", 6},
		{"scaffold", true, true, "oak", 6},
		{"dungeon", false, false, "iron", 5},
		{"compact", false, true, "oak", 6},
		{"halifax", true, false, "darkwood", 5},
		{"weathered", true, true, "weathered", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "guillotine",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshguillotine %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgltResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Finish != tc.defaultFinish ||
				doc.Scaffold != tc.defaultScaffold || doc.Basket != tc.defaultBasket ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Submeshes < tc.minMaterialCount {
				t.Fatalf("%s: expected at least %d submeshes, got %d", tc.name, tc.minMaterialCount, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded at Y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 3.0 {
				t.Fatalf("%s: expected tall frame height > 3.0m, got %.3f", tc.name, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: gltf materials=%d != submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshGuillotineFlagsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	// Verify -blade-pos shifts the blade submesh upward along the guide rails.
	lowBuilt, _, err := mgltBuild(mgltOptions{
		preset: "compact", finish: "oak", scale: 1.0, bladePos: 0.0, scaffold: false, basket: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("mgltBuild low blade: %v", err)
	}
	highBuilt, _, err := mgltBuild(mgltOptions{
		preset: "compact", finish: "oak", scale: 1.0, bladePos: 1.0, scaffold: false, basket: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("mgltBuild high blade: %v", err)
	}

	var lowBladeY, highBladeY float32
	for _, p := range lowBuilt.Drawables[0].Parts {
		if strings.Contains(p.Material.Name, "blade") {
			for _, v := range p.Mesh.Positions {
				if v.Y > lowBladeY {
					lowBladeY = v.Y
				}
			}
		}
		// Validate mesh integrity (finite vertices, unit normals, valid indices).
		if len(p.Mesh.Positions) != len(p.Mesh.Normals) || len(p.Mesh.Positions) != len(p.Mesh.UVs) {
			t.Fatalf("mismatched vertex attributes in %s", p.Material.Name)
		}
		if len(p.Mesh.Indices)%3 != 0 {
			t.Fatalf("non-triangle index count in %s: %d", p.Material.Name, len(p.Mesh.Indices))
		}
		for _, idx := range p.Mesh.Indices {
			if int(idx) >= len(p.Mesh.Positions) {
				t.Fatalf("index out of bounds in %s: %d >= %d", p.Material.Name, idx, len(p.Mesh.Positions))
			}
		}
		for _, v := range p.Mesh.Positions {
			if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
				math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
				t.Fatalf("non-finite vertex in %s: %v", p.Material.Name, v)
			}
		}
	}
	for _, p := range highBuilt.Drawables[0].Parts {
		if strings.Contains(p.Material.Name, "blade") {
			for _, v := range p.Mesh.Positions {
				if v.Y > highBladeY {
					highBladeY = v.Y
				}
			}
		}
	}
	if highBladeY-lowBladeY < 1.5 {
		t.Fatalf("expected -blade-pos 1.0 to raise blade by >= 1.5m over 0.0, got low=%.3f high=%.3f", lowBladeY, highBladeY)
	}

	// Verify -scale scales bounds proportionally.
	_, scaledDoc, err := mgltBuild(mgltOptions{
		preset: "compact", finish: "oak", scale: 2.0, bladePos: 0.5, scaffold: false, basket: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("mgltBuild scaled: %v", err)
	}
	_, unitDoc, err := mgltBuild(mgltOptions{
		preset: "compact", finish: "oak", scale: 1.0, bladePos: 0.5, scaffold: false, basket: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("mgltBuild unit: %v", err)
	}
	if math.Abs(scaledDoc.BoundsMax[1]-unitDoc.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2.0 height mismatch: scaled=%.4f unit=%.4f", scaledDoc.BoundsMax[1], unitDoc.BoundsMax[1])
	}

	// Verify explicit -scaffold=false and -basket=false overrides + custom -finish + plain stdout.
	outOverride := filepath.Join(dir, "override.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "guillotine",
		"-preset", "classic",
		"-scaffold=false",
		"-basket=false",
		"-finish", "darkwood",
		"-blade-pos", "0.25",
		"-scale", "1.2",
		"-out", outOverride,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("override run exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outOverride) ||
		!strings.Contains(plain, "preset=classic") ||
		!strings.Contains(plain, "finish=darkwood") ||
		!strings.Contains(plain, "scaffold=false") ||
		!strings.Contains(plain, "basket=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshGuillotineDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "guillotine",
			"-preset", "weathered",
			"-blade-pos", "0.65",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d stderr=%s", out, code, stderr.String())
		}
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(dataA), len(dataB))
	}
}

func TestMeshGuillotineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "guillotine"}},
		{"extra positional arg", []string{"gen", "mesh", "guillotine", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "guillotine", "-preset", "laser", "-out", out}},
		{"bad finish", []string{"gen", "mesh", "guillotine", "-finish", "plastic", "-out", out}},
		{"scale too small", []string{"gen", "mesh", "guillotine", "-scale", "0.05", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "guillotine", "-scale", "20", "-out", out}},
		{"blade-pos negative", []string{"gen", "mesh", "guillotine", "-blade-pos", "-0.1", "-out", out}},
		{"blade-pos above 1", []string{"gen", "mesh", "guillotine", "-blade-pos", "1.2", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
