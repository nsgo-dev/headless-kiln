package meshpr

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

func TestMeshPrintingPressAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"gutenberg", "albion", "rotary"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "printingpress",
				"-style", style,
				"-width", "1.50",
				"-depth", "1.90",
				"-height", "2.20",
				"-press", "0.35",
				"-sheets", "10",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh printingpress %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mprtpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json (%s): %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc (%s): %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("expected non-empty multi-material mesh (%s): verts=%d tris=%d submeshes=%d", style, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 (%s), got %v", style, doc.BoundsMin)
			}
			if math.Abs((doc.BoundsMax[0]-doc.BoundsMin[0])-1.50) > 1e-3 ||
				math.Abs((doc.BoundsMax[1]-doc.BoundsMin[1])-2.20) > 1e-3 ||
				math.Abs((doc.BoundsMax[2]-doc.BoundsMin[2])-1.90) > 1e-3 {
				t.Fatalf("bounds mismatch (%s): min=%v max=%v", style, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb (%s): %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed (%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch (%s): glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPrintingPressMeshValidity(t *testing.T) {
	for _, style := range []string{"gutenberg", "albion", "rotary"} {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mprtpBuildScene(mprtpOptions{
				Style:  style,
				Width:  1.8,
				Depth:  1.4,
				Height: 2.5,
				Press:  0.6,
				Sheets: 8,
				Seed:   17,
			})
			if err != nil {
				t.Fatalf("mprtpBuildScene(%s) failed: %v", style, err)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected drawables/parts count for %s", style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in material %s (%s): pos=%d idx=%d", part.Material.Name, style, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in material %s (%s)", part.Material.Name, style)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position at %d in %s (%s): %+v", i, part.Material.Name, style, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("non-unit normal at %d in %s (%s): %+v (len=%v)", i, part.Material.Name, style, n, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("non-finite UV at %d in %s (%s): %+v", i, part.Material.Name, style, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("out-of-range index %d >= %d in %s (%s)", idx, len(m.Positions), part.Material.Name, style)
					}
				}
			}
		})
	}
}

func TestMeshPrintingPressVariations(t *testing.T) {
	dir := t.TempDir()

	// Verify -sheets increases vertex count.
	_, rep0, err := mprtpBuildScene(mprtpOptions{
		Style: "gutenberg", Width: 1.4, Depth: 1.8, Height: 2.1, Press: 0.2, Sheets: 0, Seed: 5,
	})
	if err != nil {
		t.Fatalf("sheets=0 failed: %v", err)
	}
	_, rep20, err := mprtpBuildScene(mprtpOptions{
		Style: "gutenberg", Width: 1.4, Depth: 1.8, Height: 2.1, Press: 0.2, Sheets: 20, Seed: 5,
	})
	if err != nil {
		t.Fatalf("sheets=20 failed: %v", err)
	}
	if rep20.Vertices <= rep0.Vertices || rep20.Triangles <= rep0.Triangles {
		t.Fatalf("expected sheets=20 (%d verts) > sheets=0 (%d verts)", rep20.Vertices, rep0.Vertices)
	}

	// Verify -press changes geometry bytes across all styles.
	for _, style := range []string{"gutenberg", "albion", "rotary"} {
		p0 := filepath.Join(dir, style+"_p0.glb")
		p1 := filepath.Join(dir, style+"_p1.glb")
		if _, err := mprtpWriteGLB(p0, mprtpOptions{
			Style: style, Width: 1.4, Depth: 1.8, Height: 2.1, Press: 0.0, Sheets: 6, Seed: 3,
		}); err != nil {
			t.Fatalf("%s press=0: %v", style, err)
		}
		if _, err := mprtpWriteGLB(p1, mprtpOptions{
			Style: style, Width: 1.4, Depth: 1.8, Height: 2.1, Press: 1.0, Sheets: 6, Seed: 3,
		}); err != nil {
			t.Fatalf("%s press=1: %v", style, err)
		}
		b0, err := os.ReadFile(p0)
		if err != nil {
			t.Fatalf("read p0: %v", err)
		}
		b1, err := os.ReadFile(p1)
		if err != nil {
			t.Fatalf("read p1: %v", err)
		}
		if bytes.Equal(b0, b1) {
			t.Fatalf("expected -press 0.0 vs 1.0 to alter GLB geometry for style %s", style)
		}
	}
}

func TestMeshPrintingPressDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mprtpOptions{
		Style:  "albion",
		Width:  1.4,
		Depth:  1.8,
		Height: 2.1,
		Press:  0.4,
		Sheets: 12,
		Seed:   99,
	}
	if _, err := mprtpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mprtpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected byte-for-byte deterministic GLB for identical seed")
	}

	// Plain text output smoke check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "printingpress",
		"-style", "rotary",
		"-sheets", "6",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=rotary") || !strings.Contains(stdout.String(), "sheets=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPrintingPressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "printingpress"},
		{"gen", "mesh", "printingpress", "extra.glb", "-o", outPath},
		{"gen", "mesh", "printingpress", "-style", "linotype", "-o", outPath},
		{"gen", "mesh", "printingpress", "-width", "0", "-o", outPath},
		{"gen", "mesh", "printingpress", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "printingpress", "-height", "0", "-o", outPath},
		{"gen", "mesh", "printingpress", "-press", "-0.1", "-o", outPath},
		{"gen", "mesh", "printingpress", "-press", "1.1", "-o", outPath},
		{"gen", "mesh", "printingpress", "-sheets", "-1", "-o", outPath},
		{"gen", "mesh", "printingpress", "-sheets", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
