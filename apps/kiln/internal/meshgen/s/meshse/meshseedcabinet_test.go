package meshse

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

func TestMeshSeedCabinetAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"apothecary", "botanical", "generalstore"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "seedcabinet",
				"-style", style,
				"-open-drawers", "3",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh seedcabinet %s exit %d: stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc msdcbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected doc header for %s: %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 8 || len(doc.Materials) != 8 {
				t.Fatalf("expected 8 PBR material submeshes for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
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

			built, _, err := msdcbBuildScene(msdcbOptions{Style: style, Open: 3, Seed: 42})
			if err != nil {
				t.Fatalf("msdcbBuildScene(%s): %v", style, err)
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

func TestMeshSeedCabinetGridOpenAndDimensionVariations(t *testing.T) {
	dir := t.TempDir()

	// Compare closed (-open-drawers 0) vs pulled-open (-open-drawers 5) apothecary cabinet.
	_, closedRep, err := msdcbBuildScene(msdcbOptions{Style: "apothecary", Cols: 4, Rows: 4, Open: 0, Seed: 7})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := msdcbBuildScene(msdcbOptions{Style: "apothecary", Cols: 4, Rows: 4, Open: 5, Seed: 7})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.Triangles <= closedRep.Triangles {
		t.Fatalf("expected open drawers tris (%d) > closed tris (%d)", openRep.Triangles, closedRep.Triangles)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.03 {
		t.Fatalf("expected open drawers to extend +Z: closed=%.4f open=%.4f", closedRep.BoundsMax[2], openRep.BoundsMax[2])
	}

	// Compare denser drawer grid (6x8) vs sparse grid (3x3).
	_, smallGrid, err := msdcbBuildScene(msdcbOptions{Style: "apothecary", Cols: 3, Rows: 3, Open: 1, Seed: 3})
	if err != nil {
		t.Fatalf("small grid build: %v", err)
	}
	_, largeGrid, err := msdcbBuildScene(msdcbOptions{Style: "apothecary", Cols: 6, Rows: 8, Open: 1, Seed: 3})
	if err != nil {
		t.Fatalf("large grid build: %v", err)
	}
	if largeGrid.Triangles <= smallGrid.Triangles {
		t.Fatalf("expected 6x8 grid tris (%d) > 3x3 grid tris (%d)", largeGrid.Triangles, smallGrid.Triangles)
	}

	// Verify custom width, depth, height via CLI plain output.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "seedcabinet",
		"-style", "botanical",
		"-width", "2.1",
		"-depth", "0.75",
		"-height", "2.2",
		"-cols", "7",
		"-rows", "5",
		"-open-drawers", "4",
		"-seed", "11",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom CLI exit %d: stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=botanical") || !strings.Contains(outText, "grid=7x5") || !strings.Contains(outText, "open=4") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshSeedCabinetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msdcbOptions{
		Style:  "generalstore",
		Width:  1.45,
		Depth:  0.60,
		Height: 1.65,
		Cols:   5,
		Rows:   3,
		Open:   4,
		Seed:   99,
	}
	if _, err := msdcbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msdcbWriteGLB(outB, opts); err != nil {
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

func TestMeshSeedCabinetValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "seedcabinet", "-style", "apothecary"}},
		{"bad_style", []string{"gen", "mesh", "seedcabinet", "-style", "modern", "-o", validOut}},
		{"bad_width_low", []string{"gen", "mesh", "seedcabinet", "-width", "0.1", "-o", validOut}},
		{"bad_depth_high", []string{"gen", "mesh", "seedcabinet", "-depth", "9.0", "-o", validOut}},
		{"bad_height_neg", []string{"gen", "mesh", "seedcabinet", "-height", "-1.0", "-o", validOut}},
		{"bad_cols", []string{"gen", "mesh", "seedcabinet", "-cols", "99", "-o", validOut}},
		{"bad_rows_neg", []string{"gen", "mesh", "seedcabinet", "-rows", "-2", "-o", validOut}},
		{"bad_open_neg", []string{"gen", "mesh", "seedcabinet", "-open-drawers", "-1", "-o", validOut}},
		{"extra_positional", []string{"gen", "mesh", "seedcabinet", "-o", validOut, "extra"}},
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
