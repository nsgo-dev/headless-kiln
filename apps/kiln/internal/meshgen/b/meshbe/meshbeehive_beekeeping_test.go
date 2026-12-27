package meshbe

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBeekeepingStylesAndMeshValidity(t *testing.T) {
	styles := []string{"apiary", "skep", "harvest"}
	for _, style := range styles {
		for _, open := range []bool{false, true} {
			name := style + "_closed"
			if open {
				name = style + "_open"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mbkpgBuildBeekeeping(mbkpgOptions{
					Style:  style,
					Width:  mbkpgDefaultWidth,
					Depth:  mbkpgDefaultDepth,
					Height: mbkpgDefaultHeight,
					Supers: 2,
					Open:   open,
					Seed:   42,
				})
				if err != nil {
					t.Fatalf("mbkpgBuildBeekeeping(%s, open=%t): %v", style, open, err)
				}
				if rep.Style != style {
					t.Fatalf("style=%q, want %q", rep.Style, style)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 {
					t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
				}
				if rep.Submeshes < 5 {
					t.Fatalf("expected at least 5 distinct PBR submeshes for %s, got %d (%v)", name, rep.Submeshes, rep.Materials)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("expected grounded BoundsMin.Y=0 for %s, got %v", name, rep.BoundsMin)
				}
				if rep.BoundsMax[1] <= 0.6 {
					t.Fatalf("expected realistic height > 0.6m for %s, got %v", name, rep.BoundsMax)
				}

				for _, d := range built.Drawables {
					for _, part := range d.Parts {
						m := part.Mesh
						if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
							t.Fatalf("invalid mesh buffers in %s part %s", name, part.Material.Name)
						}
						if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
							t.Fatalf("mismatched attribute counts in %s part %s", name, part.Material.Name)
						}
						for i, p := range m.Positions {
							if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
								math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
								math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
								t.Fatalf("non-finite position at %d in %s", i, name)
							}
						}
						for i, n := range m.Normals {
							l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
							if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
								t.Fatalf("non-unit normal at %d in %s: len=%v", i, name, l)
							}
						}
						for i, uv := range m.UVs {
							if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
								math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
								t.Fatalf("non-finite UV at %d in %s", i, name)
							}
						}
						for i, idx := range m.Indices {
							if int(idx) >= len(m.Positions) {
								t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, len(m.Positions), name)
							}
						}
					}
				}
			})
		}
	}
}

func TestMeshBeekeepingVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical seed and options produce byte-identical GLB files.
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mbkpgOptions{
		Style:  "apiary",
		Width:  1.8,
		Depth:  1.0,
		Height: 1.4,
		Supers: 3,
		Open:   true,
		Seed:   77,
	}
	repA, err := mbkpgWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mbkpgWriteGLB A: %v", err)
	}
	repB, err := mbkpgWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mbkpgWriteGLB B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	// -supers variation increases hive height and triangle count in apiary style.
	_, repLow, err := mbkpgBuildBeekeeping(mbkpgOptions{
		Style:  "apiary",
		Width:  mbkpgDefaultWidth,
		Depth:  mbkpgDefaultDepth,
		Height: mbkpgDefaultHeight,
		Supers: 1,
		Open:   false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("apiary supers=1: %v", err)
	}
	_, repHigh, err := mbkpgBuildBeekeeping(mbkpgOptions{
		Style:  "apiary",
		Width:  mbkpgDefaultWidth,
		Depth:  mbkpgDefaultDepth,
		Height: mbkpgDefaultHeight,
		Supers: 4,
		Open:   false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("apiary supers=4: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more triangles with supers=4 (%d) than supers=1 (%d)", repHigh.Triangles, repLow.Triangles)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1] {
		t.Fatalf("expected taller hive with supers=4 (%.3f) than supers=1 (%.3f)", repHigh.BoundsMax[1], repLow.BoundsMax[1])
	}

	// -open variation reveals internal honeycomb frames and increases geometry.
	_, repOpen, err := mbkpgBuildBeekeeping(mbkpgOptions{
		Style:  "apiary",
		Width:  mbkpgDefaultWidth,
		Depth:  mbkpgDefaultDepth,
		Height: mbkpgDefaultHeight,
		Supers: 2,
		Open:   true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("apiary open=true: %v", err)
	}
	_, repClosed, err := mbkpgBuildBeekeeping(mbkpgOptions{
		Style:  "apiary",
		Width:  mbkpgDefaultWidth,
		Depth:  mbkpgDefaultDepth,
		Height: mbkpgDefaultHeight,
		Supers: 2,
		Open:   false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("apiary open=false: %v", err)
	}
	if repOpen.Triangles <= repClosed.Triangles {
		t.Fatalf("expected more triangles when open=true (%d) than open=false (%d)", repOpen.Triangles, repClosed.Triangles)
	}
}

func TestMeshBeekeepingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outApiary := filepath.Join(dir, "apiary.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbkpgCommand}, []string{
		"gen", "mesh", "beehive",
		"-style", "apiary",
		"-width", "1.7",
		"-depth", "0.95",
		"-height", "1.3",
		"-supers", "3",
		"-open", "1",
		"-seed", "19",
		"-json",
		"-o", outApiary,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh beehive apiary exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbkpgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outApiary ||
		doc.Style != "apiary" || doc.Supers != 3 || !doc.Open ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outApiary)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text runs for skep and harvest styles.
	for _, style := range []string{"skep", "harvest"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := clikit.Run([]*clikit.Command{mbkpgCommand}, []string{
			"gen", "mesh", "beehive",
			"-style", style,
			"-open=1",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh beehive %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
		glbData, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(glbData, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}
}

func TestMeshBeekeepingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "beehive"},
		{"gen", "mesh", "beehive", "extra.glb", "-o", outPath},
		{"gen", "mesh", "beehive", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "beehive", "-width", "0", "-o", outPath},
		{"gen", "mesh", "beehive", "-width", "-1.2", "-o", outPath},
		{"gen", "mesh", "beehive", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "beehive", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "beehive", "-supers", "0", "-o", outPath},
		{"gen", "mesh", "beehive", "-supers", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbkpgCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
