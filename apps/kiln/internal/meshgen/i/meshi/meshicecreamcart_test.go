package meshi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshIceCreamCartAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"pushcart", "gelato", "tricycle"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "icecreamcart",
				"-style", style,
				"-flavors", "4",
				"-umbrella=true",
				"-open=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh icecreamcart %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc miccResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 10 {
				t.Fatalf("expected rich multi-material cart for %s, got %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", style, doc.BoundsMin, doc.BoundsMax)
			}

			for _, reqMat := range []string{"cart_enamel", "chrome_steel", "rubber_tire", "canvas_stripe_a", "canvas_stripe_b", "waffle_cone", "gelato_strawberry"} {
				if !slices.Contains(doc.Materials, reqMat) {
					t.Fatalf("style %s missing expected material %q: %v", style, reqMat, doc.Materials)
				}
			}
			if style == "gelato" && !slices.Contains(doc.Materials, "sneeze_glass") {
				t.Fatalf("gelato style missing sneeze_glass material: %v", doc.Materials)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, report submeshes=%d", style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshIceCreamCartPalettesAndFlags(t *testing.T) {
	dir := t.TempDir()
	palettes := []string{"pastel", "mint", "vintage", "cream"}

	for _, palette := range palettes {
		t.Run(palette, func(t *testing.T) {
			outPath := filepath.Join(dir, palette+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "icecreamcart",
				"-style", "pushcart",
				"-palette", palette,
				"-width", "1.30",
				"-depth", "0.75",
				"-height", "0.95",
				"-flavors", "6",
				"-umbrella=false",
				"-open=false",
				"-seed", "42",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("palette %s failed (%d): %s", palette, code, stderr.String())
			}
			out := stdout.String()
			if !strings.Contains(out, "palette="+palette) || !strings.Contains(out, "umbrella=false") || !strings.Contains(out, "flavors=6") {
				t.Fatalf("unexpected plain output: %q", out)
			}
		})
	}

	// Verify umbrella toggle raises cart overall height and adds canvas stripe materials.
	_, repNoUmb, err := miccBuildScene(miccOptions{
		Style: "pushcart", Width: 1.16, Depth: 0.68, Height: 0.92,
		Umbrella: false, Open: false, Flavors: 4, Palette: "pastel", Seed: 1,
	})
	if err != nil {
		t.Fatalf("miccBuildScene no umbrella: %v", err)
	}
	_, repWithUmb, err := miccBuildScene(miccOptions{
		Style: "pushcart", Width: 1.16, Depth: 0.68, Height: 0.92,
		Umbrella: true, Open: false, Flavors: 4, Palette: "pastel", Seed: 1,
	})
	if err != nil {
		t.Fatalf("miccBuildScene with umbrella: %v", err)
	}
	if repWithUmb.BoundsMax[1] <= repNoUmb.BoundsMax[1]+0.5 {
		t.Fatalf("expected umbrella to raise max Y significantly: noUmb=%v withUmb=%v", repNoUmb.BoundsMax[1], repWithUmb.BoundsMax[1])
	}
	if slices.Contains(repNoUmb.Materials, "canvas_stripe_a") {
		t.Fatalf("expected no canvas_stripe_a when umbrella=false, got %v", repNoUmb.Materials)
	}
}

func TestMeshIceCreamCartDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := miccOptions{
		Style:    "tricycle",
		Width:    1.04,
		Depth:    0.72,
		Height:   0.90,
		Umbrella: true,
		Open:     true,
		Flavors:  5,
		Palette:  "mint",
		Seed:     123,
	}
	if _, err := miccWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := miccWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Validate finite positions, unit normals, finite UVs, and valid indices across all styles.
	for _, style := range []string{"pushcart", "gelato", "tricycle"} {
		for _, open := range []bool{false, true} {
			w, d, h := miccDefaultDims(style)
			built, _, err := miccBuildScene(miccOptions{
				Style:    style,
				Width:    w,
				Depth:    d,
				Height:   h,
				Umbrella: true,
				Open:     open,
				Flavors:  4,
				Palette:  miccDefaultPaletteForStyle(style),
				Seed:     11,
			})
			if err != nil {
				t.Fatalf("miccBuildScene(%s, open=%t): %v", style, open, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s attribute length mismatch", style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s index %d out of range [0,%d)", style, p.Material.Name, idx, nPos)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite UV at %d", style, p.Material.Name, i)
						}
					}
				}
			}
		}
	}
}

func TestMeshIceCreamCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "icecreamcart"},
		{"gen", "mesh", "icecreamcart", "extra.glb", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-palette", "neon", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-width", "3.0", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-depth", "2.5", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-height", "0.3", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-flavors", "2", "-o", outPath},
		{"gen", "mesh", "icecreamcart", "-flavors", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
