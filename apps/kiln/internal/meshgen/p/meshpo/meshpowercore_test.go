package meshpo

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

func TestMeshPowerCoreAllStyles(t *testing.T) {
	cases := []struct {
		style        string
		coreColor    string
		defaultCells int
	}{
		{"column", "cyan", 4},
		{"capacitor", "amber", 6},
		{"portable", "green", 3},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "powercore",
				"-style", tc.style,
				"-core-color", tc.coreColor,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh powercore %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mpwcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.CoreColor != tc.coreColor || doc.Cells != tc.defaultCells {
				t.Fatalf("style %s: got core=%s cells=%d, want %s/%d", tc.style, doc.CoreColor, doc.Cells, tc.coreColor, tc.defaultCells)
			}
			if doc.Submeshes != 6 || !doc.HasEmissive {
				t.Fatalf("style %s: expected 6 submeshes with emissive plasma, got submeshes=%d hasEmissive=%t", tc.style, doc.Submeshes, doc.HasEmissive)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.style, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.style, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 || doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s: invalid dimensions %+v", tc.style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPowerCoreMeshValidity(t *testing.T) {
	styles := []string{"column", "capacitor", "portable"}
	for _, style := range styles {
		for _, cells := range []int{2, 5, 10} {
			built, rep, err := mpwcBuild(mpwcOptions{
				Style:     style,
				Width:     1.8,
				Depth:     1.4,
				Height:    2.6,
				CoreColor: "cyan",
				Cells:     cells,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mpwcBuild(%s, cells=%d): %v", style, cells, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s cells=%d: minY=%v, want 0", style, cells, rep.BoundsMin[1])
			}
			if math.Abs((rep.BoundsMin[0]+rep.BoundsMax[0])*0.5) > 1e-3 ||
				math.Abs((rep.BoundsMin[2]+rep.BoundsMax[2])*0.5) > 1e-3 {
				t.Fatalf("style %s cells=%d: not centered on XZ: min=%v max=%v", style, cells, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
							style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", style, p.Material.Name, i)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s: index %d out of range [0,%d) at %d", style, p.Material.Name, idx, nPos, i)
						}
					}
				}
			}
		}
	}
}

func TestMeshPowerCoreDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mpwcOptions{
		Style:     "capacitor",
		Width:     2.2,
		Depth:     1.1,
		Height:    2.0,
		CoreColor: "amber",
		Cells:     8,
		Seed:      1234,
	}
	repA, err := mpwcWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mpwcWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("write B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
}

func TestMeshPowerCorePlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "portable.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "powercore",
		"-style", "portable",
		"-core-color", "green",
		"-cells", "4",
		"-seed", "9",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh powercore plain exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=portable") ||
		!strings.Contains(out, "core=green") || !strings.Contains(out, "cells=4") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshPowerCoreUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "powercore"},
		{"gen", "mesh", "powercore", "extra.glb", "-o", outPath},
		{"gen", "mesh", "powercore", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "powercore", "-core-color", "purple", "-o", outPath},
		{"gen", "mesh", "powercore", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "powercore", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "powercore", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "powercore", "-cells", "1", "-o", outPath},
		{"gen", "mesh", "powercore", "-cells", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
