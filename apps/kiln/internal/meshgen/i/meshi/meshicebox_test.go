package meshi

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

func TestMeshIceboxAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMaterial string
	}{
		{"antique", "GoldenOak"},
		{"store", "ClearGlass"},
		{"merchandiser", "PaintedSteelBlue"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "icebox",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh icebox %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mibxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Seed != 42 || doc.Open != 0 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 5 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !mibxHasString(doc.Materials, tc.wantMaterial) || !mibxHasString(doc.Materials, "GalvanizedZinc") || !mibxHasString(doc.Materials, "FrostedIce") {
				t.Fatalf("%s missing expected materials in %v", tc.name, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.9 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mibxBuild(mibxOptions{
				Style: tc.name,
				Open:  0.5,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mibxBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshIceboxOpenAndCustomDims(t *testing.T) {
	dir := t.TempDir()

	// Antique & store doors swing forward (+Z) when -open=1.
	for _, style := range []string{"antique", "store"} {
		_, closedRep, err := mibxBuild(mibxOptions{Style: style, Open: 0, Seed: 7})
		if err != nil {
			t.Fatalf("%s closed build: %v", style, err)
		}
		_, openRep, err := mibxBuild(mibxOptions{Style: style, Open: 1, Seed: 7})
		if err != nil {
			t.Fatalf("%s open build: %v", style, err)
		}
		if openRep.Triangles != closedRep.Triangles {
			t.Fatalf("%s expected identical triangle count open (%d) vs closed (%d)", style, openRep.Triangles, closedRep.Triangles)
		}
		if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.15 {
			t.Fatalf("%s expected open door to extend +Z bounds (closed=%.3f, open=%.3f)", style, closedRep.BoundsMax[2], openRep.BoundsMax[2])
		}
		if math.Abs(openRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s open cabinet not grounded at y=0: %v", style, openRep.BoundsMin)
		}
	}

	// Merchandiser top-loading lid pivots upward (+Y) when -open=1.
	_, mClosed, err := mibxBuild(mibxOptions{Style: "merchandiser", Open: 0, Seed: 7})
	if err != nil {
		t.Fatalf("merchandiser closed build: %v", err)
	}
	_, mOpen, err := mibxBuild(mibxOptions{Style: "merchandiser", Open: 1, Seed: 7})
	if err != nil {
		t.Fatalf("merchandiser open build: %v", err)
	}
	if mOpen.BoundsMax[1] <= mClosed.BoundsMax[1]+0.25 {
		t.Fatalf("merchandiser expected open lid to raise +Y bounds (closed=%.3f, open=%.3f)", mClosed.BoundsMax[1], mOpen.BoundsMax[1])
	}
	if math.Abs(mOpen.BoundsMin[1]) > 1e-5 {
		t.Fatalf("merchandiser open cabinet not grounded at y=0: %v", mOpen.BoundsMin)
	}

	// Custom dimensions via CLI plain output.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "icebox",
		"-style", "antique",
		"-width", "1.10",
		"-depth", "0.65",
		"-height", "1.55",
		"-open", "0.45",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=antique") ||
		!strings.Contains(outText, "1.10x0.65x1.55m") || !strings.Contains(outText, "open=0.45") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshIceboxDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "icebox",
			"-style", "store",
			"-open", "0.35",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshIceboxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "icebox"},
		{"gen", "mesh", "icebox", "extra.glb", "-o", outPath},
		{"gen", "mesh", "icebox", "-style", "freezer", "-o", outPath},
		{"gen", "mesh", "icebox", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "icebox", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "icebox", "-depth", "20", "-o", outPath},
		{"gen", "mesh", "icebox", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "icebox", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "icebox", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mibxHasString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
