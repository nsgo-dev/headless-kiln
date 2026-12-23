package meshbo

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

func TestMeshBookbinderyAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"press", "sewing", "workshop"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bookbindery",
				"-style", style,
				"-books", "6",
				"-press", "0.75",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bookbindery %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbkbdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Books != 6 || math.Abs(doc.Press-0.75) > 1e-6 || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.9 {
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

			built, _, err := mbkbdBuildScene(mbkbdOptions{
				Style:  style,
				Width:  mbkbdDefaultWidth,
				Depth:  mbkbdDefaultDepth,
				Height: mbkbdDefaultHeight,
				Books:  6,
				Press:  0.75,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbkbdBuildScene %s: %v", style, err)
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
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", style, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshBookbinderyBooksAndPressVariations(t *testing.T) {
	// More books should produce more triangles in press and sewing styles.
	for _, style := range []string{"press", "sewing", "workshop"} {
		_, fewRep, err := mbkbdBuildScene(mbkbdOptions{
			Style:  style,
			Width:  mbkbdDefaultWidth,
			Depth:  mbkbdDefaultDepth,
			Height: mbkbdDefaultHeight,
			Books:  2,
			Press:  0.5,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s few books build: %v", style, err)
		}
		_, manyRep, err := mbkbdBuildScene(mbkbdOptions{
			Style:  style,
			Width:  mbkbdDefaultWidth,
			Depth:  mbkbdDefaultDepth,
			Height: mbkbdDefaultHeight,
			Books:  12,
			Press:  0.5,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("%s many books build: %v", style, err)
		}
		if manyRep.Triangles <= fewRep.Triangles {
			t.Fatalf("%s expected more triangles for 12 books (%d) than 2 books (%d)", style, manyRep.Triangles, fewRep.Triangles)
		}
	}

	// Press compression=1.0 lowers platen & handwheel compared to open press=0.0.
	_, openRep, err := mbkbdBuildScene(mbkbdOptions{
		Style:  "press",
		Width:  mbkbdDefaultWidth,
		Depth:  mbkbdDefaultDepth,
		Height: mbkbdDefaultHeight,
		Books:  4,
		Press:  0.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("open press build: %v", err)
	}
	_, closedRep, err := mbkbdBuildScene(mbkbdOptions{
		Style:  "press",
		Width:  mbkbdDefaultWidth,
		Depth:  mbkbdDefaultDepth,
		Height: mbkbdDefaultHeight,
		Books:  4,
		Press:  1.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("closed press build: %v", err)
	}
	if closedRep.BoundsMax[1] >= openRep.BoundsMax[1] {
		t.Fatalf("expected compressed press max Y (%.4f) < open press max Y (%.4f)", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}

	// Custom dimensions should change bounds proportionally while staying grounded.
	_, tallRep, err := mbkbdBuildScene(mbkbdOptions{
		Style:  "workshop",
		Width:  2.0,
		Depth:  1.1,
		Height: 1.2,
		Books:  5,
		Press:  0.6,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("tall workshop build: %v", err)
	}
	if math.Abs(tallRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("tall workshop not grounded: %v", tallRep.BoundsMin)
	}
	if tallRep.BoundsMax[0]-tallRep.BoundsMin[0] < 1.95 {
		t.Fatalf("expected width >= 1.95, got bounds X [%v, %v]", tallRep.BoundsMin[0], tallRep.BoundsMax[0])
	}
}

func TestMeshBookbinderyDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "bookbindery",
			"-style", "workshop",
			"-width", "1.4",
			"-depth", "0.8",
			"-height", "0.9",
			"-books", "7",
			"-press", "0.4",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=workshop") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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

func TestMeshBookbinderyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "bookbindery"},
		{"gen", "mesh", "bookbindery", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-height", "0", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-books", "0", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-books", "100", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-press", "-0.1", "-o", outPath},
		{"gen", "mesh", "bookbindery", "-press", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stdout=%q stderr=%q)", args, code, stdout.String(), stderr.String())
		}
	}
}
