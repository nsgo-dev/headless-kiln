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

func TestMeshGuildSignAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []string{"tavern", "smithy", "apothecary"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "guildsign",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh guildsign %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgsnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mgsnBuild(mgsnOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mgsnBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite uv %v", style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshGuildSignDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, extra ...string) string {
		var stdout, stderr bytes.Buffer
		args := append([]string{"gen", "mesh", "guildsign", "-o", out}, extra...)
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh guildsign %v exit %d: stderr=%s", args, code, stderr.String())
		}
		return stdout.String()
	}

	summary := run(outA, "-style", "apothecary", "-seed", "7", "-width", "1.1", "-depth", "1.5", "-height", "1.8")
	if !strings.Contains(summary, "style=apothecary") || !strings.Contains(summary, "1.10x1.50x1.80m") {
		t.Fatalf("unexpected plain summary: %q", summary)
	}
	run(outB, "-style", "apothecary", "-seed", "7", "-width", "1.1", "-depth", "1.5", "-height", "1.8")
	run(outC, "-style", "apothecary", "-seed", "99", "-width", "1.1", "-depth", "1.5", "-height", "1.8")

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical options produced non-deterministic GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	// Verify -lit=false disables emissive glow.
	litBuilt, _, err := mgsnBuild(mgsnOptions{Style: "tavern", Lit: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	unlitBuilt, _, err := mgsnBuild(mgsnOptions{Style: "tavern", Lit: false, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	mgsnAssertGlow := func(bLen int, lit bool, emX float32) {
		if bLen == 0 {
			t.Fatalf("empty drawables")
		}
		if lit && emX <= 0 {
			t.Fatalf("expected positive emissive when lit=true, got %v", emX)
		}
		if !lit && emX != 0 {
			t.Fatalf("expected zero emissive when lit=false, got %v", emX)
		}
	}
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "glow_emissive" {
			mgsnAssertGlow(len(litBuilt.Drawables), true, p.Material.Emissive.X)
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "glow_emissive" {
			mgsnAssertGlow(len(unlitBuilt.Drawables), false, p.Material.Emissive.X)
		}
	}
}

func TestMeshGuildSignUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "guildsign"},
		{"gen", "mesh", "guildsign", "-o", out, "extra"},
		{"gen", "mesh", "guildsign", "-o", out, "-style", "unknown"},
		{"gen", "mesh", "guildsign", "-o", out, "-width", "-0.5"},
		{"gen", "mesh", "guildsign", "-o", out, "-depth", "99"},
		{"gen", "mesh", "guildsign", "-o", out, "-height", "0.05"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
