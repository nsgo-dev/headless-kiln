package meshsu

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

func TestMeshSunbedAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"teak", "resort", "cabana"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sunbed",
				"-style", style,
				"-recline", "35",
				"-towel=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh sunbed %s exit %d: stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc msnbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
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
				t.Fatalf("style %s: gltf materials=%d want %d", style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSunbedReclineTowelAndDimensions(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "sunbed",
		"-style", "teak",
		"-width", "0.90",
		"-depth", "2.20",
		"-height", "0.38",
		"-recline", "45",
		"-towel=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=teak") || !strings.Contains(out, "towel=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}

	// Verify recline angle raises overall height for teak and resort styles.
	for _, style := range []string{"teak", "resort"} {
		_, repFlat, err := msnbtBuildScene(msnbtOptions{
			Style: style, Width: 0.78, Depth: 2.05, Height: 0.34, Recline: 0, Towel: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s flat: %v", style, err)
		}
		_, repHigh, err := msnbtBuildScene(msnbtOptions{
			Style: style, Width: 0.78, Depth: 2.05, Height: 0.34, Recline: 70, Towel: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s high recline: %v", style, err)
		}
		if repHigh.BoundsMax[1] <= repFlat.BoundsMax[1]+0.25 {
			t.Fatalf("%s expected recline=70 maxY (%v) > recline=0 maxY (%v) + 0.25",
				style, repHigh.BoundsMax[1], repFlat.BoundsMax[1])
		}
	}

	// Verify towel flag adds geometry and material slots.
	_, repWithTowel, err := msnbtBuildScene(msnbtOptions{
		Style: "teak", Width: 0.78, Depth: 2.05, Height: 0.34, Recline: 32, Towel: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("with towel: %v", err)
	}
	_, repNoTowel, err := msnbtBuildScene(msnbtOptions{
		Style: "teak", Width: 0.78, Depth: 2.05, Height: 0.34, Recline: 32, Towel: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("no towel: %v", err)
	}
	if repNoTowel.Triangles >= repWithTowel.Triangles {
		t.Fatalf("expected no-towel tris (%d) < with-towel tris (%d)", repNoTowel.Triangles, repWithTowel.Triangles)
	}
	if repNoTowel.Submeshes >= repWithTowel.Submeshes {
		t.Fatalf("expected no-towel submeshes (%d) < with-towel submeshes (%d)", repNoTowel.Submeshes, repWithTowel.Submeshes)
	}
}

func TestMeshSunbedDeterminismAndMeshInvariants(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msnbtOptions{
		Style:   "cabana",
		Width:   0.82,
		Depth:   2.10,
		Height:  0.36,
		Recline: 40,
		Towel:   true,
		Seed:    77,
	}
	if _, err := msnbtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msnbtWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	for _, style := range []string{"teak", "resort", "cabana"} {
		built, _, err := msnbtBuildScene(msnbtOptions{
			Style: style, Width: 0.78, Depth: 2.05, Height: 0.34, Recline: 32, Towel: true, Seed: 5,
		})
		if err != nil {
			t.Fatalf("build %s: %v", style, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %s: attribute length mismatch", style, p.Material.Name)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: indices not multiple of 3", style, p.Material.Name)
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %s: index %d out of range %d", style, p.Material.Name, idx, len(m.Positions))
					}
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s part %s: non-finite vertex[%d] %v", style, p.Material.Name, i, v)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal[%d] %v (len=%v)", style, p.Material.Name, i, n, nLen)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %s: non-finite uv[%d] %v", style, p.Material.Name, i, uv)
					}
				}
			}
		}
	}
}

func TestMeshSunbedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sunbed.glb")

	cases := [][]string{
		{"gen", "mesh", "sunbed"},
		{"gen", "mesh", "sunbed", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sunbed", "-style", "hammock", "-o", outPath},
		{"gen", "mesh", "sunbed", "-width", "0", "-o", outPath},
		{"gen", "mesh", "sunbed", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "sunbed", "-height", "0", "-o", outPath},
		{"gen", "mesh", "sunbed", "-recline", "-5", "-o", outPath},
		{"gen", "mesh", "sunbed", "-recline", "80", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
