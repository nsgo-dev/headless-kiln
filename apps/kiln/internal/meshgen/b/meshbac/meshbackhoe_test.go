package meshbac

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

func TestMeshBackhoeAllStylesJSON(t *testing.T) {
	styles := []string{"standard", "compact", "heavy"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "backhoe",
				"-o", outPath,
				"-style", style,
				"-width", "2.6",
				"-depth", "6.4",
				"-height", "3.4",
				"-dig", "0.45",
				"-lit=true",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh backhoe %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbkhoResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || math.Abs(doc.Dig-0.45) > 1e-6 || !doc.Lit || !doc.HasEmissive || doc.Seed != 7 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 7 || doc.Submeshes != 7 {
				t.Fatalf("expected 7 material slots, got materials=%d submeshes=%d", doc.Materials, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d bytes=%d", doc.Vertices, doc.Triangles, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("mesh not grounded at y=0: boundsMin=%v", doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-2.6) > 1e-3 || math.Abs(gotH-3.4) > 1e-3 || math.Abs(gotD-6.4) > 1e-3 {
				t.Fatalf("unexpected bounds size (%.4f, %.4f, %.4f), want (2.6, 3.4, 6.4)", gotW, gotH, gotD)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 7 {
				t.Fatalf("decoded materials = %d, want 7", len(g.Materials))
			}
		})
	}
}

func TestMeshBackhoeDigAndLitVariations(t *testing.T) {
	dir := t.TempDir()
	outFolded := filepath.Join(dir, "folded.glb")
	outExtended := filepath.Join(dir, "extended.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "backhoe",
		"-o", outFolded,
		"-style", "standard",
		"-dig", "0.0",
		"-lit=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("folded unlit run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=standard") ||
		!strings.Contains(stdout.String(), "dig=0.00") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "backhoe",
		"-o", outExtended,
		"-style", "standard",
		"-dig", "1.0",
		"-lit=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("extended run exit %d, stderr=%s", code, stderr.String())
	}

	bFolded, err := os.ReadFile(outFolded)
	if err != nil {
		t.Fatalf("read folded glb: %v", err)
	}
	bExtended, err := os.ReadFile(outExtended)
	if err != nil {
		t.Fatalf("read extended glb: %v", err)
	}
	if bytes.Equal(bFolded, bExtended) {
		t.Fatalf("expected different GLB geometry for -dig 0.0 vs -dig 1.0")
	}

	litBuilt, _, err := mbkhoBuild(mbkhoOptions{
		style: "heavy", width: 2.4, depth: 6.2, height: 3.2, dig: 0.6, lit: true, seed: 3,
	})
	if err != nil {
		t.Fatalf("mbkhoBuild lit: %v", err)
	}
	unlitBuilt, _, err := mbkhoBuild(mbkhoOptions{
		style: "heavy", width: 2.4, depth: 6.2, height: 3.2, dig: 0.6, lit: false, seed: 3,
	})
	if err != nil {
		t.Fatalf("mbkhoBuild unlit: %v", err)
	}

	var litEmissiveCount, unlitEmissiveCount int
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.1 || p.Material.Emissive.Y > 0.1 || p.Material.Emissive.Z > 0.1 {
			litEmissiveCount++
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.001 || p.Material.Emissive.Y > 0.001 || p.Material.Emissive.Z > 0.001 {
			unlitEmissiveCount++
		}
	}
	if litEmissiveCount < 2 {
		t.Fatalf("expected at least 2 emissive materials (floodlights + beacon) when -lit=true, got %d", litEmissiveCount)
	}
	if unlitEmissiveCount != 0 {
		t.Fatalf("expected zero emissive materials when -lit=false, got %d", unlitEmissiveCount)
	}
}

func TestMeshBackhoeDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	argsA := []string{"gen", "mesh", "backhoe", "-o", outA, "-style", "standard", "-dig", "0.5", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "backhoe", "-o", outB, "-style", "standard", "-dig", "0.5", "-seed", "42", "-json"}
	argsC := []string{"gen", "mesh", "backhoe", "-o", outC, "-style", "standard", "-dig", "0.5", "-seed", "99", "-json"}

	for _, args := range [][]string{argsA, argsB, argsC} {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitOK {
			t.Fatalf("run %v failed (%d): %s", args, code, errBuf.String())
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB bytes for identical seed and options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	// Validate mesh invariants across all styles and dig extremes.
	for _, style := range []string{"standard", "compact", "heavy"} {
		for _, dig := range []float64{0.0, 0.5, 1.0} {
			built, stats, err := mbkhoBuild(mbkhoOptions{
				style: style, width: 2.5, depth: 6.0, height: 3.1, dig: dig, lit: true, seed: 13,
			})
			if err != nil {
				t.Fatalf("mbkhoBuild %s dig=%.1f: %v", style, dig, err)
			}
			if math.Abs(stats.boundsMin[1]) > 1e-4 {
				t.Fatalf("%s dig=%.1f: not grounded at y=0 (minY=%.6f)", style, dig, stats.boundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3 (%d)", style, p.Material.Name, len(p.Mesh.Indices))
					}
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s: mismatched attribute counts", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if !mbkhoIsFinite(float64(v.X)) || !mbkhoIsFinite(float64(v.Y)) || !mbkhoIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s: non-finite position %v", style, p.Material.Name, v)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%.4f)", style, p.Material.Name, n, nLen)
						}
						uv := p.Mesh.UVs[i]
						if !mbkhoIsFinite(float64(uv.X)) || !mbkhoIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s: non-finite UV %v", style, p.Material.Name, uv)
						}
					}
				}
			}
		}
	}
}

func TestMeshBackhoeValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "backhoe"}},
		{"bad_ext", []string{"gen", "mesh", "backhoe", "-o", filepath.Join(dir, "out.obj")}},
		{"bad_style", []string{"gen", "mesh", "backhoe", "-o", validOut, "-style", "crawler"}},
		{"bad_width", []string{"gen", "mesh", "backhoe", "-o", validOut, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "backhoe", "-o", validOut, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "backhoe", "-o", validOut, "-height", "0"}},
		{"bad_dig_low", []string{"gen", "mesh", "backhoe", "-o", validOut, "-dig", "-0.1"}},
		{"bad_dig_high", []string{"gen", "mesh", "backhoe", "-o", validOut, "-dig", "1.2"}},
		{"extra_arg", []string{"gen", "mesh", "backhoe", "-o", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d", tc.name, ExitUsage, code)
			}
		})
	}
}
