package meshv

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

func TestMeshVanityAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"victorian", "backstage", "artdeco"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "vanity",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh vanity %s exit %d: stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc mvntyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath || !doc.Stool || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc header for %s: %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 9 || len(doc.Materials) != 9 {
				t.Fatalf("expected 9 PBR material submeshes for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb for %s: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d want %d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mvntyBuildScene(mvntyOptions{Style: style, Stool: true, Lit: true, Seed: 42})
			if err != nil {
				t.Fatalf("mvntyBuildScene(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					nVerts := uint32(len(m.Positions))
					if len(m.Normals) != int(nVerts) || len(m.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", style, part.Material.Name, len(m.Indices))
					}
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, n := range m.Normals {
						if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) ||
							math.IsInf(float64(n.X), 0) || math.IsInf(float64(n.Y), 0) || math.IsInf(float64(n.Z), 0) {
							t.Fatalf("%s part %s non-finite normal %v", style, part.Material.Name, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %v", style, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshVanityStoolLitAndDimensionVariations(t *testing.T) {
	dir := t.TempDir()

	// Compare with-stool vs without-stool on all 3 styles.
	for _, style := range []string{"victorian", "backstage", "artdeco"} {
		_, withStool, err := mvntyBuildScene(mvntyOptions{Style: style, Stool: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s with stool: %v", style, err)
		}
		_, noStool, err := mvntyBuildScene(mvntyOptions{Style: style, Stool: false, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s without stool: %v", style, err)
		}
		if withStool.Triangles <= noStool.Triangles {
			t.Fatalf("%s expected stool tris (%d) > no-stool tris (%d)", style, withStool.Triangles, noStool.Triangles)
		}
		if withStool.BoundsMax[2] <= noStool.BoundsMax[2]+0.05 {
			t.Fatalf("%s expected stool to extend +Z: noStool=%.4f withStool=%.4f", style, noStool.BoundsMax[2], withStool.BoundsMax[2])
		}
		if math.Abs(noStool.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s without stool not grounded: %v", style, noStool.BoundsMin)
		}
	}

	// Verify -lit toggles bulb emissive emission.
	litBuilt, _, err := mvntyBuildScene(mvntyOptions{Style: "backstage", Stool: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mvntyBuildScene(mvntyOptions{Style: "backstage", Stool: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	var litSum, unlitSum float32
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "bulb" {
			litSum = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "bulb" {
			unlitSum = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litSum <= 1.0 || unlitSum != 0 {
		t.Fatalf("expected lit bulb emissive > 1 and unlit == 0, got lit=%v unlit=%v", litSum, unlitSum)
	}

	// Verify custom width, depth, height and flags via CLI plain output.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "vanity",
		"-style", "artdeco",
		"-width", "1.65",
		"-depth", "0.68",
		"-height", "1.95",
		"-stool=false",
		"-lit=false",
		"-seed", "11",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom CLI exit %d: stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=artdeco") ||
		!strings.Contains(outText, "stool=false") || !strings.Contains(outText, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshVanityDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mvntyOptions{
		Style:  "backstage",
		Width:  1.42,
		Depth:  0.58,
		Height: 1.72,
		Stool:  true,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mvntyWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mvntyWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshVanityCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "vanity"},
		{"gen", "mesh", "vanity", "extra.glb", "-o", outPath},
		{"gen", "mesh", "vanity", "-style", "baroque", "-o", outPath},
		{"gen", "mesh", "vanity", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "vanity", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "vanity", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "vanity", "-height", "0.4", "-o", outPath},
		{"gen", "mesh", "vanity", "-height", "5.0", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
