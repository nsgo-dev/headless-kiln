package meshj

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

// mjkxpTestPresets maps the builder's style names to the jukebox -preset values that run them.
var mjkxpTestPresets = map[string]string{mjkxpStyleClassic: "classic", mjkxpStyleDiner: "diner", mjkxpStyleCyber: "holographic"}

func TestMeshJukeboxPropAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style      string
		wantMat    string
		wantHeight float64
		minSubmesh int
	}{
		{style: "classic", wantMat: "walnut", wantHeight: 1.54, minSubmesh: 11},
		{style: "diner", wantMat: "turquoise", wantHeight: 1.42, minSubmesh: 11},
		{style: "cyber", wantMat: "obsidian", wantHeight: 1.28, minSubmesh: 11},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "jukebox",
				"-preset", mjkxpTestPresets[tc.style],
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh jukebox %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mjkxpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.wantMat {
				t.Fatalf("%s expected default material %q, got %q", tc.style, tc.wantMat, doc.Material)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("%s expected lit=true and hasEmissive=true: %+v", tc.style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s expected grounded at Y=0, got boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if math.Abs(doc.Height-tc.wantHeight) > 1e-3 {
				t.Fatalf("%s expected default height %.2f, got %.4f", tc.style, tc.wantHeight, doc.Height)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s expected %d GLB materials, got %d", tc.style, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mjkxpBuild(mjkxpOptions{
				Style: tc.style,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mjkxpBuild(%s): %v", tc.style, err)
			}
			emissiveCount := 0
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						emissiveCount++
					}
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid buffer lengths: pos=%d idx=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%f)", tc.style, part.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite uv at %d: %+v", tc.style, part.Material.Name, i, uv)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", tc.style, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
			if emissiveCount < 3 {
				t.Fatalf("%s expected at least 3 emissive materials (warm neon + cool neon + title backlight) when lit=true, got %d", tc.style, emissiveCount)
			}
		})
	}
}

func TestMeshJukeboxPropMaterialsLitAndDimensions(t *testing.T) {
	// Unlit mode disables emissive across all styles.
	for _, style := range []string{"classic", "diner", "cyber"} {
		built, rep, err := mjkxpBuild(mjkxpOptions{
			Style: style,
			Lit:   false,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("unlit %s: %v", style, err)
		}
		if rep.Lit || rep.HasEmissive {
			t.Fatalf("unlit %s expected Lit=false and HasEmissive=false: %+v", style, rep)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
					t.Fatalf("unlit %s part %s unexpectedly emissive: %+v", style, part.Material.Name, part.Material.Emissive)
				}
			}
		}
	}

	// Material presets override cabinet material cleanly.
	for _, mat := range []string{"walnut", "cherry", "turquoise", "chrome", "obsidian"} {
		_, rep, err := mjkxpBuild(mjkxpOptions{
			Style:    "classic",
			Material: mat,
			Lit:      true,
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("material preset %s: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("expected material %q, got %q", mat, rep.Material)
		}
	}

	// Custom width, depth, height scaling preserves grounding and unit normals.
	built, rep, err := mjkxpBuild(mjkxpOptions{
		Style:    "diner",
		Material: "cherry",
		Width:    1.15,
		Depth:    0.72,
		Height:   1.60,
		Lit:      true,
		Seed:     9,
	})
	if err != nil {
		t.Fatalf("scaled diner: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled diner not grounded: minY=%v", rep.BoundsMin[1])
	}
	if math.Abs(rep.Width-1.15) > 1e-3 || math.Abs(rep.Depth-0.72) > 1e-3 || math.Abs(rep.Height-1.60) > 1e-3 {
		t.Fatalf("scaled diner dimensions got (%.3f, %.3f, %.3f), want (1.15, 0.72, 1.60)", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
					t.Fatalf("non-uniform scaled normal not unit at %d: %+v (len=%f)", i, n, nLen)
				}
			}
		}
	}

	// Plain text CLI output check.
	dir := t.TempDir()
	out := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "jukebox",
		"-preset", "classic",
		"-material", "chrome",
		"-lit=false",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=classic") ||
		!strings.Contains(stdout.String(), "material=chrome") ||
		!strings.Contains(stdout.String(), "lit=false") ||
		!strings.Contains(stdout.String(), out) {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJukeboxPropDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mjkxpOptions{
		Style:    "cyber",
		Material: "obsidian",
		Lit:      true,
		Seed:     42,
	}
	if _, err := mjkxpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mjkxpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("gen mesh jukebox output is not deterministic for identical seed (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshJukeboxPropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "jukebox", "-preset", "classic"},
		{"gen", "mesh", "jukebox", "-preset", "diner", "extra.glb", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "diner", "-material", "marble", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "diner", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "diner", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "diner", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "holographic", "-buttons", "12", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "diner", "-wood-color", "#553322", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "wurlitzer", "-material", "walnut", "-o", outPath},
		{"gen", "mesh", "jukebox", "-preset", "steampunk", "-lit=false", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
