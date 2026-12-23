package meshme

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

func TestMeshMedCabinetAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"firstaid", "scifi", "vintage"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "medcabinet",
				"-style", style,
				"-open", "0.45",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh medcabinet %s exit %d: stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc mmdcbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath || !doc.Lit {
				t.Fatalf("unexpected doc header for %s: %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 9 || len(doc.Materials) != 9 {
				t.Fatalf("expected 9 PBR material submeshes for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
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

			built, _, err := mmdcbBuildScene(mmdcbOptions{Style: style, Open: 0.45, Lit: true, Seed: 42})
			if err != nil {
				t.Fatalf("mmdcbBuildScene(%s): %v", style, err)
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

func TestMeshMedCabinetOpenLitAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare closed (-open 0) vs swung-open (-open 0.75) door bounds along +Z.
	_, closedRep, err := mmdcbBuildScene(mmdcbOptions{Style: "firstaid", Open: 0.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := mmdcbBuildScene(mmdcbOptions{Style: "firstaid", Open: 0.75, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.15 {
		t.Fatalf("expected hinged door open=0.75 to extend +Z beyond closed: closed=%.4f open=%.4f",
			closedRep.BoundsMax[2], openRep.BoundsMax[2])
	}

	// Verify -lit=true sets non-zero emissive glow while -lit=false zeroes emissive.
	litBuilt, _, err := mmdcbBuildScene(mmdcbOptions{Style: "scifi", Open: 0.5, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mmdcbBuildScene(mmdcbOptions{Style: "scifi", Open: 0.5, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	mmdcbCheckEmissive := func(partsLen int, lit bool, emX, emY, emZ float32) {
		sum := float64(emX + emY + emZ)
		if lit && sum <= 0.1 {
			t.Fatalf("expected emissive_glow > 0 when lit=true, got (%v,%v,%v)", emX, emY, emZ)
		}
		if !lit && sum > 1e-6 {
			t.Fatalf("expected emissive_glow == 0 when lit=false, got (%v,%v,%v)", emX, emY, emZ)
		}
		_ = partsLen
	}
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "emissive_glow" {
			mmdcbCheckEmissive(len(litBuilt.Drawables[0].Parts), true, p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z)
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "emissive_glow" {
			mmdcbCheckEmissive(len(unlitBuilt.Drawables[0].Parts), false, p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z)
		}
	}

	// Verify custom width, depth, height, open, and -lit=false via CLI plain output.
	outPath := filepath.Join(dir, "custom_vintage.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "medcabinet",
		"-style", "vintage",
		"-width", "0.95",
		"-depth", "0.42",
		"-height", "1.75",
		"-open", "0.60",
		"-lit=false",
		"-seed", "19",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom CLI exit %d: stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=vintage") ||
		!strings.Contains(outText, "0.95x0.42x1.75m") || !strings.Contains(outText, "open=0.60") ||
		!strings.Contains(outText, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshMedCabinetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmdcbOptions{
		Style:  "scifi",
		Width:  0.82,
		Depth:  0.34,
		Height: 1.15,
		Open:   0.55,
		Lit:    true,
		Seed:   12345,
	}
	if _, err := mmdcbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmdcbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}
}

func TestMeshMedCabinetValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "medcabinet", "-style", "firstaid"}},
		{"bad_style", []string{"gen", "mesh", "medcabinet", "-style", "medieval", "-o", validOut}},
		{"bad_width_low", []string{"gen", "mesh", "medcabinet", "-width", "0.05", "-o", validOut}},
		{"bad_width_high", []string{"gen", "mesh", "medcabinet", "-width", "5.0", "-o", validOut}},
		{"bad_depth_high", []string{"gen", "mesh", "medcabinet", "-depth", "4.0", "-o", validOut}},
		{"bad_height_neg", []string{"gen", "mesh", "medcabinet", "-height", "-1.0", "-o", validOut}},
		{"bad_open_neg", []string{"gen", "mesh", "medcabinet", "-open", "-0.1", "-o", validOut}},
		{"bad_open_high", []string{"gen", "mesh", "medcabinet", "-open", "1.5", "-o", validOut}},
		{"extra_positional", []string{"gen", "mesh", "medcabinet", "-o", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
		})
	}
}
