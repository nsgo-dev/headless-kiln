package mesho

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

func TestMeshPipeOrganStylesAndGeometry(t *testing.T) {
	styles := []string{"cathedral", "baroque", "manor"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mporgBuildScene(mporgOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mporgBuildScene(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable for %s, got %+v", style, built)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive sconce material when lit=true for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style %s has degenerate height: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			// Verify finite vertices, unit normals, finite UVs, and valid indices on every submesh.
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s mismatched attributes: pos=%d norm=%d uv=%d", style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, pos := range m.Positions {
					if !mporgIsFinite3(pos.X, pos.Y, pos.Z) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", style, part.Material.Name, i, pos)
					}
				}
				for i, n := range m.Normals {
					if !mporgIsFinite3(n.X, n.Y, n.Z) {
						t.Fatalf("style %s part %s non-finite normal at %d: %v", style, part.Material.Name, i, n)
					}
					nLen := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style %s part %s non-unit normal at %d: len=%v (%v)", style, part.Material.Name, i, nLen, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", style, part.Material.Name, i, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("style %s part %s out-of-range index %d >= %d", style, part.Material.Name, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through GLB writer and loader.
			outPath := filepath.Join(dir, style+".glb")
			wRep, err := mporgWriteGLB(outPath, mporgOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mporgWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != wRep.Submeshes {
				t.Fatalf("style %s expected %d materials in GLB, got %d", style, wRep.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshPipeOrganVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mporgOptions{
		Style:      "cathedral",
		Pipes:      31,
		PipesSet:   true,
		Manuals:    3,
		ManualsSet: true,
		Lit:        true,
		Seed:       77,
	}
	if _, err := mporgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mporgWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB for identical seed and options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 78
	if _, err := mporgWriteGLB(outC, optsDiffSeed); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// Verify -pipes variation increases triangle count.
	_, repLowPipes, err := mporgBuildScene(mporgOptions{
		Style:    "baroque",
		Pipes:    15,
		PipesSet: true,
		Lit:      true,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("low pipes build: %v", err)
	}
	_, repHighPipes, err := mporgBuildScene(mporgOptions{
		Style:    "baroque",
		Pipes:    49,
		PipesSet: true,
		Lit:      true,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("high pipes build: %v", err)
	}
	if repHighPipes.Triangles <= repLowPipes.Triangles {
		t.Fatalf("expected more pipes to increase triangles: low=%d high=%d", repLowPipes.Triangles, repHighPipes.Triangles)
	}

	// Verify -manuals variation increases vertex count.
	_, repOneManual, err := mporgBuildScene(mporgOptions{
		Style:      "manor",
		Manuals:    1,
		ManualsSet: true,
		Lit:        true,
		Seed:       5,
	})
	if err != nil {
		t.Fatalf("1 manual build: %v", err)
	}
	_, repFourManuals, err := mporgBuildScene(mporgOptions{
		Style:      "manor",
		Manuals:    4,
		ManualsSet: true,
		Lit:        true,
		Seed:       5,
	})
	if err != nil {
		t.Fatalf("4 manuals build: %v", err)
	}
	if repFourManuals.Vertices <= repOneManual.Vertices {
		t.Fatalf("expected more manuals to increase vertices: one=%d four=%d", repOneManual.Vertices, repFourManuals.Vertices)
	}

	// Verify -lit=false disables emissive sconce glow.
	_, repUnlit, err := mporgBuildScene(mporgOptions{
		Style: "cathedral",
		Lit:   false,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}
}

func TestMeshPipeOrganCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCathedral := filepath.Join(dir, "cathedral.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "organ",
		"-preset", "gothic-revival",
		"-width", "5.4",
		"-depth", "2.4",
		"-height", "7.0",
		"-pipe-count", "41",
		"-manuals", "4",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outCathedral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh organ cathedral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mporgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCathedral ||
		doc.Style != "cathedral" || doc.Pipes != 41 || doc.Manuals != 4 ||
		!doc.Lit || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: %v", doc.BoundsMin)
	}

	// Plain-text run for haunted-manor parlor organ with -lit=false.
	outManor := filepath.Join(dir, "manor.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "organ",
		"-preset", "manor",
		"-lit=false",
		"-o", outManor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh organ manor exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outManor) ||
		!strings.Contains(stdout.String(), "style=manor") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPipeOrganCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "organ", "-preset", "gothic-revival"},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "extra.glb", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "-width", "0", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gilded-baroque", "-pipe-count", "5", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gilded-baroque", "-pipe-count", "99", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "-manuals", "0", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gothic-revival", "-manuals", "5", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "manor", "-bench=false", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "gilded-baroque", "-segments", "12", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mporgIsFinite3(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}
