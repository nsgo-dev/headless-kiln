package meshha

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

func TestMeshHarpsichordAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"french", 10},
		{"flemish", 10},
		{"spinet", 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "harpsichord",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh harpsichord %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhrpsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Manuals != 2 || !doc.Bench ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.Height {
				t.Fatalf("style %s: expected propped lid maxY > closed height %.3f, got %.3f", tc.name, doc.Height, doc.BoundsMax[1])
			}

			// Verify GLB loads cleanly and has matching material count.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Verify mesh attribute finiteness, unit normals, UVs, and index bounds.
			built, _, err := mhrpsBuildScene(mhrpsOptions{
				style:   tc.name,
				open:    0.72,
				manuals: 2,
				bench:   true,
				seed:    7,
			})
			if err != nil {
				t.Fatalf("mhrpsBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite uv at %d", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshHarpsichordVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options and seed produce identical GLB bytes.
	outA := filepath.Join(dir, "french_a.glb")
	outB := filepath.Join(dir, "french_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "harpsichord", "-style", "french", "-open", "0.8", "-manuals", "2", "-bench", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=french") || !strings.Contains(stdout.String(), "manuals=2") {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}

	// Lid open variation: open=1.0 is significantly taller than open=0.0.
	_, closedRep, err := mhrpsBuildScene(mhrpsOptions{style: "french", open: 0.0, manuals: 2, bench: true, seed: 1})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := mhrpsBuildScene(mhrpsOptions{style: "french", open: 1.0, manuals: 2, bench: true, seed: 1})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.35 {
		t.Fatalf("expected open=1.0 to raise lid height: closed=%.3f open=%.3f", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}
	if openRep.Vertices <= closedRep.Vertices {
		t.Fatalf("expected open=1.0 (with prop stick & music desk) to have more vertices than open=0.0: closed=%d open=%d", closedRep.Vertices, openRep.Vertices)
	}

	// Manual variation: 2 manuals has more vertices than 1 manual.
	_, oneManRep, err := mhrpsBuildScene(mhrpsOptions{style: "flemish", open: 0.5, manuals: 1, bench: true, seed: 1})
	if err != nil {
		t.Fatalf("1-manual build: %v", err)
	}
	_, twoManRep, err := mhrpsBuildScene(mhrpsOptions{style: "flemish", open: 0.5, manuals: 2, bench: true, seed: 1})
	if err != nil {
		t.Fatalf("2-manual build: %v", err)
	}
	if twoManRep.Vertices <= oneManRep.Vertices {
		t.Fatalf("expected 2 manuals to have more vertices than 1: one=%d two=%d", oneManRep.Vertices, twoManRep.Vertices)
	}

	// Bench variation: -bench=false reduces geometry and drops velvet_cushion material.
	_, noBenchRep, err := mhrpsBuildScene(mhrpsOptions{style: "french", open: 0.72, manuals: 2, bench: false, seed: 1})
	if err != nil {
		t.Fatalf("no-bench build: %v", err)
	}
	if noBenchRep.Vertices >= openRep.Vertices {
		t.Fatalf("expected -bench=false to reduce vertices: withBench=%d noBench=%d", openRep.Vertices, noBenchRep.Vertices)
	}
	for _, m := range noBenchRep.Materials {
		if m == "velvet_cushion" {
			t.Fatalf("expected velvet_cushion omitted when -bench=false, got %v", noBenchRep.Materials)
		}
	}

	// Custom dimensions stay grounded and reflect requested height.
	_, customRep, err := mhrpsBuildScene(mhrpsOptions{
		style: "spinet", width: 1.80, depth: 0.95, height: 1.05, open: 0.0, manuals: 1, bench: false, seed: 3,
	})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom spinet not grounded: %v", customRep.BoundsMin)
	}
	if customRep.BoundsMax[1] < 1.05 || customRep.BoundsMax[1] > 1.15 {
		t.Fatalf("expected closed custom spinet maxY near 1.07, got %.3f", customRep.BoundsMax[1])
	}
}

func TestMeshHarpsichordCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "harpsichord"},
		{"gen", "mesh", "harpsichord", "extra.glb", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-height", "-0.8", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-open", "1.2", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-manuals", "0", "-o", outPath},
		{"gen", "mesh", "harpsichord", "-manuals", "3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
