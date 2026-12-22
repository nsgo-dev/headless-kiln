package meshn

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

func TestMeshNVGAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name     string
		wantMats int
	}{
		{"quad", 4},
		{"dual", 4},
		{"mono", 4},
		{"stealth", 4},
		{"helmet", 6},
		{"cased", 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		outPath := filepath.Join(dir, tc.name+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "nvg",
			"-preset", tc.name,
			"-color", "black",
			"-glow=true",
			"-seed", "42",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshnvg %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
		}

		var doc mnvgResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset %s unmarshal json: %v\n%s", tc.name, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
			t.Fatalf("preset %s unexpected doc: %+v", tc.name, doc)
		}
		if doc.Submeshes != tc.wantMats || len(doc.Materials) != tc.wantMats {
			t.Fatalf("preset %s: got %d submeshes (%v), want %d", tc.name, doc.Submeshes, doc.Materials, tc.wantMats)
		}
		if doc.Vertices <= 0 || doc.Triangles <= 0 {
			t.Fatalf("preset %s: expected non-empty mesh, got verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s: expected grounded at y=0, got boundsMin=%v", tc.name, doc.BoundsMin)
		}
		if doc.BoundsMax[1] <= doc.BoundsMin[1] {
			t.Fatalf("preset %s: invalid Y bounds min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
		}

		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("preset %s read glb: %v", tc.name, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("preset %s gltf.Load: %v", tc.name, err)
		}
		if len(g.Materials) != tc.wantMats {
			t.Fatalf("preset %s: GLB has %d materials, want %d", tc.name, len(g.Materials), tc.wantMats)
		}

		// Validate every generated vertex has finite positions, unit normals, and in-range triangle indices.
		built, _, err := mnvgBuildScene(mnvgOptions{
			Preset: tc.name,
			Scale:  1.0,
			Glow:   true,
			Color:  "black",
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("preset %s mnvgBuildScene: %v", tc.name, err)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
				t.Fatalf("preset %s part %s: attribute length mismatch", tc.name, p.Material.Name)
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("preset %s part %s vert %d non-finite pos %v", tc.name, p.Material.Name, i, v)
				}
				n := p.Mesh.Normals[i]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-2 {
					t.Fatalf("preset %s part %s vert %d non-unit normal len=%v", tc.name, p.Material.Name, i, nl)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("preset %s part %s: index %d out of range [0, %d)", tc.name, p.Material.Name, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshNVGFlagsGlowFlippedColorsScale(t *testing.T) {
	dir := t.TempDir()

	// All 5 color palettes + plain text output.
	for _, col := range []string{"black", "tan", "olive", "stealth", "arctic"} {
		outPath := filepath.Join(dir, "quad-"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "nvg",
			"-preset", "quad",
			"-color", col,
			"-scale", "2.0",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "color="+col) {
			t.Fatalf("color %s unexpected stdout: %q", col, stdout.String())
		}
	}

	// Verify -glow=true produces non-zero emissive on nvg_lens and -glow=false clears emissive.
	builtGlow, _, err := mnvgBuildScene(mnvgOptions{Preset: "stealth", Scale: 1.0, Glow: true, Color: "stealth", Seed: 1})
	if err != nil {
		t.Fatalf("build glow: %v", err)
	}
	builtNoGlow, _, err := mnvgBuildScene(mnvgOptions{Preset: "stealth", Scale: 1.0, Glow: false, Color: "stealth", Seed: 1})
	if err != nil {
		t.Fatalf("build noglow: %v", err)
	}
	var emGlow, emNoGlow float64
	for _, p := range builtGlow.Drawables[0].Parts {
		if p.Material.Name == "nvg_lens" {
			emGlow = float64(p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z)
		}
	}
	for _, p := range builtNoGlow.Drawables[0].Parts {
		if p.Material.Name == "nvg_lens" {
			emNoGlow = float64(p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z)
		}
	}
	if emGlow <= 0 {
		t.Fatalf("expected positive lens emissive when glow=true, got %v", emGlow)
	}
	if emNoGlow != 0 {
		t.Fatalf("expected zero lens emissive when glow=false, got %v", emNoGlow)
	}

	// Verify -flipped=true changes the bounding height compared to deployed posture.
	_, repDeployed, err := mnvgBuildScene(mnvgOptions{Preset: "helmet", Scale: 1.0, Glow: true, Flipped: false, Color: "tan", Seed: 3})
	if err != nil {
		t.Fatalf("build deployed: %v", err)
	}
	_, repFlipped, err := mnvgBuildScene(mnvgOptions{Preset: "helmet", Scale: 1.0, Glow: true, Flipped: true, Color: "tan", Seed: 3})
	if err != nil {
		t.Fatalf("build flipped: %v", err)
	}
	if math.Abs(repDeployed.BoundsMax[1]-repFlipped.BoundsMax[1]) < 0.01 &&
		math.Abs(repDeployed.BoundsMax[2]-repFlipped.BoundsMax[2]) < 0.02 {
		t.Fatalf("expected flipped helmet NVG to change bounds, deployed=%v flipped=%v", repDeployed.BoundsMax, repFlipped.BoundsMax)
	}
	if repFlipped.BoundsMax[2] >= repDeployed.BoundsMax[2]-0.02 {
		t.Fatalf("expected flipped helmet NVG to retract forward Z extent, deployed=%v flipped=%v", repDeployed.BoundsMax[2], repFlipped.BoundsMax[2])
	}

	// Verify -scale scales bounds proportionally.
	_, rep1x, err := mnvgBuildScene(mnvgOptions{Preset: "dual", Scale: 1.0, Glow: true, Color: "olive", Seed: 5})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	_, rep3x, err := mnvgBuildScene(mnvgOptions{Preset: "dual", Scale: 3.0, Glow: true, Color: "olive", Seed: 5})
	if err != nil {
		t.Fatalf("build 3x: %v", err)
	}
	if math.Abs(rep3x.BoundsMax[1]-rep1x.BoundsMax[1]*3.0) > 1e-3 {
		t.Fatalf("scale 3x mismatch: 1x=%v 3x=%v", rep1x.BoundsMax[1], rep3x.BoundsMax[1])
	}
}

func TestMeshNVGDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out string) []string {
		return []string{"gen", "mesh", "nvg", "-preset", "cased", "-color", "tan", "-glow=true", "-flipped=false", "-seed", "99", "-out", out}
	}
	var stdout, stderr bytes.Buffer
	if code := Run(args(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(args(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}
}

func TestMeshNVGUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "nvg"},
		{"gen", "mesh", "nvg", "extra.glb", "-out", outPath},
		{"gen", "mesh", "nvg", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "nvg", "-color", "neonpink", "-out", outPath},
		{"gen", "mesh", "nvg", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "nvg", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "nvg", "-scale", "25", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
