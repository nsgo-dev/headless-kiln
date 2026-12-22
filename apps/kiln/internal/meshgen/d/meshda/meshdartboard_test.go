package meshda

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

func TestMeshDartboardPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"cabinet", "tournament", "electronic", "pubwall", "target", "stand"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			opts := mdrtOptions{
				Preset:   preset,
				Scale:    1.0,
				Darts:    3,
				Doors:    125.0,
				Surround: true,
				Wood:     "oak",
				Seed:     7,
			}

			built, rep, err := mdrtBuildScene(opts)
			if err != nil {
				t.Fatalf("mdrtBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d",
					preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.3 {
				t.Fatalf("preset %s: expected positive height > 0.3m, got %v", preset, rep.BoundsMax[1])
			}

			// Validate every part's positions, normals, UVs, and indices.
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, part.Material.Name, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %+v", preset, part.Material.Name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal %+v (len=%v)", preset, part.Material.Name, n, l)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range %d", preset, part.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Write and reload via gltf.Load.
			if _, err := mdrtWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mdrtWriteGLB(%s): %v", preset, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, want %d", preset, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshDartboardFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	baseOpts := mdrtOptions{
		Preset:   "cabinet",
		Scale:    1.0,
		Darts:    4,
		Doors:    115.0,
		Surround: true,
		Wood:     "walnut",
		Seed:     42,
	}
	if _, err := mdrtWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdrtWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, _ := os.ReadFile(outA)
	bytesB, _ := os.ReadFile(outB)
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLBs")
	}

	// Different seed alters dart placement.
	outSeed := filepath.Join(dir, "det_seed.glb")
	seedOpts := baseOpts
	seedOpts.Seed = 99
	if _, err := mdrtWriteGLB(outSeed, seedOpts); err != nil {
		t.Fatalf("write seed: %v", err)
	}
	bytesSeed, _ := os.ReadFile(outSeed)
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// -darts changes triangle count monotonically.
	_, rep0, _ := mdrtBuildScene(mdrtOptions{Preset: "tournament", Scale: 1, Darts: 0, Doors: 125, Surround: true, Wood: "oak", Seed: 1})
	_, rep6, _ := mdrtBuildScene(mdrtOptions{Preset: "tournament", Scale: 1, Darts: 6, Doors: 125, Surround: true, Wood: "oak", Seed: 1})
	if rep6.Triangles <= rep0.Triangles {
		t.Fatalf("expected 6 darts (%d tris) > 0 darts (%d tris)", rep6.Triangles, rep0.Triangles)
	}

	// -doors angle changes cabinet width footprint.
	_, repClosed, _ := mdrtBuildScene(mdrtOptions{Preset: "cabinet", Scale: 1, Darts: 0, Doors: 0, Surround: false, Wood: "oak", Seed: 1})
	_, repOpen, _ := mdrtBuildScene(mdrtOptions{Preset: "cabinet", Scale: 1, Darts: 0, Doors: 155, Surround: false, Wood: "oak", Seed: 1})
	widthClosed := repClosed.BoundsMax[0] - repClosed.BoundsMin[0]
	widthOpen := repOpen.BoundsMax[0] - repOpen.BoundsMin[0]
	if widthOpen <= widthClosed+0.2 {
		t.Fatalf("expected open doors width (%.3f) > closed doors width (%.3f)", widthOpen, widthClosed)
	}

	// -surround toggles catch ring/halo geometry.
	_, repNoSurr, _ := mdrtBuildScene(mdrtOptions{Preset: "tournament", Scale: 1, Darts: 3, Doors: 125, Surround: false, Wood: "oak", Seed: 1})
	_, repSurr, _ := mdrtBuildScene(mdrtOptions{Preset: "tournament", Scale: 1, Darts: 3, Doors: 125, Surround: true, Wood: "oak", Seed: 1})
	if repSurr.Triangles <= repNoSurr.Triangles {
		t.Fatalf("expected surround=true (%d tris) > surround=false (%d tris)", repSurr.Triangles, repNoSurr.Triangles)
	}

	// -scale doubles bounding box height.
	_, repS1, _ := mdrtBuildScene(mdrtOptions{Preset: "stand", Scale: 1.0, Darts: 3, Doors: 125, Surround: true, Wood: "oak", Seed: 1})
	_, repS2, _ := mdrtBuildScene(mdrtOptions{Preset: "stand", Scale: 2.0, Darts: 3, Doors: 125, Surround: true, Wood: "oak", Seed: 1})
	if math.Abs(repS2.BoundsMax[1]-2.0*repS1.BoundsMax[1]) > 1e-4 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", 2.0*repS1.BoundsMax[1], repS2.BoundsMax[1])
	}

	// -wood finishes produce distinct wood material names.
	for _, w := range []string{"oak", "walnut", "mahogany", "painted"} {
		_, rw, err := mdrtBuildScene(mdrtOptions{Preset: "cabinet", Scale: 1, Darts: 1, Doors: 90, Surround: false, Wood: w, Seed: 1})
		if err != nil {
			t.Fatalf("wood %s: %v", w, err)
		}
		wantMat := "wood_" + w
		found := false
		for _, m := range rw.Materials {
			if m == wantMat {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("wood %s: expected material %q in %v", w, wantMat, rw.Materials)
		}
	}
}

func TestMeshDartboardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCab := filepath.Join(dir, "pub_cabinet.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dartboard",
		"-preset", "pubwall",
		"-wood", "mahogany",
		"-darts", "5",
		"-doors", "140",
		"-surround=true",
		"-scale", "1.2",
		"-seed", "11",
		"-json",
		"-out", outCab,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdartboard pubwall exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCab ||
		doc.Preset != "pubwall" || doc.Wood != "mahogany" || doc.Darts != 5 ||
		doc.Doors != 140 || !doc.Surround || doc.Seed != 11 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Plain text run for electronic barcade preset.
	outElec := filepath.Join(dir, "barcade.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dartboard",
		"-preset", "electronic",
		"-darts", "3",
		"-out", outElec,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdartboard electronic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outElec) || !strings.Contains(stdout.String(), "preset=electronic") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDartboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "dartboard"},
		{"gen", "mesh", "dartboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "dartboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "dartboard", "-wood", "bamboo", "-out", outPath},
		{"gen", "mesh", "dartboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "dartboard", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "dartboard", "-darts", "-1", "-out", outPath},
		{"gen", "mesh", "dartboard", "-darts", "10", "-out", outPath},
		{"gen", "mesh", "dartboard", "-doors", "-5", "-out", outPath},
		{"gen", "mesh", "dartboard", "-doors", "175", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
