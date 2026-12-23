package meshai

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

func TestMeshAirboatStylesAndValidity(t *testing.T) {
	styles := []string{
		marbtStyleSwamp,
		marbtStyleRescue,
		marbtStyleTour,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := marbtBuildScene(marbtOptions{
				Style:   style,
				Width:   2.6,
				Depth:   5.8,
				Height:  2.4,
				Rudders: 10.0,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("marbtBuildScene(%s) error: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 8 {
				t.Fatalf("expected at least 8 multi-material submeshes for %s, got %d", style, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive floodlights/strobe for %s with -lit=true", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("expected full airboat height for %s, got maxY=%v", style, rep.BoundsMax[1])
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("part %s has 0 vertices", part.Material.Name)
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute mismatch: pos=%d norm=%d uv=%d",
							part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", part.Material.Name, len(part.Mesh.Indices))
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("part %s non-finite position[%d]=%+v", part.Material.Name, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal[%d]=%+v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv[%d]=%+v", part.Material.Name, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index[%d]=%d out of range [0,%d)", part.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshAirboatRuddersAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	// Unlit mode removes emissive materials and emits airboat_unlit_lens instead.
	builtUnlit, repUnlit, err := marbtBuildScene(marbtOptions{
		Style:   marbtStyleRescue,
		Width:   2.5,
		Depth:   5.6,
		Height:  2.4,
		Rudders: 0.0,
		Lit:     false,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("rescue unlit: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	sawUnlitLens := false
	for _, dr := range builtUnlit.Drawables {
		for _, part := range dr.Parts {
			if part.Material.Name == "airboat_unlit_lens" {
				sawUnlitLens = true
			}
		}
	}
	if !sawUnlitLens {
		t.Fatalf("expected airboat_unlit_lens material when -lit=false")
	}

	// Rudder deflection angle changes output geometry bytes.
	outZero := filepath.Join(dir, "rudder_0.glb")
	outTurn := filepath.Join(dir, "rudder_25.glb")
	if _, err := marbtWriteGLB(outZero, marbtOptions{
		Style: marbtStyleSwamp, Width: 2.5, Depth: 5.6, Height: 2.4, Rudders: 0, Lit: true, Seed: 5,
	}); err != nil {
		t.Fatalf("write rudder 0: %v", err)
	}
	if _, err := marbtWriteGLB(outTurn, marbtOptions{
		Style: marbtStyleSwamp, Width: 2.5, Depth: 5.6, Height: 2.4, Rudders: 25, Lit: true, Seed: 5,
	}); err != nil {
		t.Fatalf("write rudder 25: %v", err)
	}
	bZero, err := os.ReadFile(outZero)
	if err != nil {
		t.Fatalf("read rudder 0: %v", err)
	}
	bTurn, err := os.ReadFile(outTurn)
	if err != nil {
		t.Fatalf("read rudder 25: %v", err)
	}
	if bytes.Equal(bZero, bTurn) {
		t.Fatalf("expected -rudders=25 to produce different GLB bytes than -rudders=0")
	}
}

func TestMeshAirboatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := marbtOptions{
		Style:   marbtStyleTour,
		Width:   3.0,
		Depth:   6.8,
		Height:  2.7,
		Rudders: -15.0,
		Lit:     true,
		Seed:    42,
	}
	if _, err := marbtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := marbtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical GLBs for same seed/options (lenA=%d lenB=%d)", len(dataA), len(dataB))
	}
}

func TestMeshAirboatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSwamp := filepath.Join(dir, "swamp.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "airboat",
		"-style", "swamp",
		"-width", "2.6",
		"-depth", "5.8",
		"-height", "2.5",
		"-rudders", "12.5",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outSwamp,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airboat swamp exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marbtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSwamp ||
		doc.Style != "swamp" || doc.Width != 2.6 || doc.Depth != 5.8 || doc.Height != 2.5 ||
		doc.Rudders != 12.5 || !doc.Lit || !doc.HasEmissive || doc.Submeshes < 8 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded airboat, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSwamp)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 8 {
		t.Fatalf("expected >= 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for tour style.
	outTour := filepath.Join(dir, "tour.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "airboat",
		"-style", "tour",
		"-rudders", "-18",
		"-lit=false",
		"-o", outTour,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airboat tour exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTour) ||
		!strings.Contains(stdout.String(), "style=tour") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAirboatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "airboat"},
		{"gen", "mesh", "airboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "airboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "airboat", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "airboat", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "airboat", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "airboat", "-depth", "20.0", "-o", outPath},
		{"gen", "mesh", "airboat", "-height", "0.8", "-o", outPath},
		{"gen", "mesh", "airboat", "-height", "8.0", "-o", outPath},
		{"gen", "mesh", "airboat", "-rudders", "-35", "-o", outPath},
		{"gen", "mesh", "airboat", "-rudders", "35", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
