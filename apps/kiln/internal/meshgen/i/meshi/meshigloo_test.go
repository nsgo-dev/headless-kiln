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

func TestMeshIglooAllStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "snow", minSubmeshes: 5},
		{name: "ice", minSubmeshes: 5},
		{name: "outpost", minSubmeshes: 7},
	}

	for idx, tc := range styles {
		opts := miglOptions{
			Style:   tc.name,
			Width:   4.2,
			Depth:   5.6,
			Height:  2.6,
			Courses: 7,
			Lit:     true,
			Seed:    int64(idx + 1),
		}
		built, rep, err := miglBuild(opts)
		if err != nil {
			t.Fatalf("style %s: miglBuild error: %v", tc.name, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes < tc.minSubmeshes {
			t.Fatalf("style %s: expected >= %d material submeshes, got %d (%v)", tc.name, tc.minSubmeshes, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", tc.name, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height*0.85 {
			t.Fatalf("style %s: unexpected crown height boundsMax[1]=%v (want >= %.2f)", tc.name, rep.BoundsMax[1], opts.Height*0.85)
		}

		// Validate every vertex, normal, UV, and triangle index across all submeshes.
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: indices not multiple of 3: %d", tc.name, pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite position %v", tc.name, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %d vert %d: non-unit normal %v (len=%v)", tc.name, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite UV %v", tc.name, pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, index := range m.Indices {
					if index >= nVerts {
						t.Fatalf("style %s part %d index %d out of bounds (%d >= %d)", tc.name, pi, ii, index, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshIglooDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := miglOptions{
		Style:   "ice",
		Width:   4.6,
		Depth:   6.0,
		Height:  2.8,
		Courses: 8,
		Lit:     true,
		Seed:    42,
	}
	if _, err := miglWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := miglWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output, got len %d vs %d", len(bytesA), len(bytesB))
	}

	// Higher course count increases triangle count.
	_, repLow, err := miglBuild(miglOptions{
		Style: "snow", Width: 4.0, Depth: 5.4, Height: 2.5, Courses: 4, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("low courses: %v", err)
	}
	_, repHigh, err := miglBuild(miglOptions{
		Style: "snow", Width: 4.0, Depth: 5.4, Height: 2.5, Courses: 10, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("high courses: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected courses=10 (%d tris) > courses=4 (%d tris)", repHigh.Triangles, repLow.Triangles)
	}

	// Lit flag toggles emissive glow material in GLB.
	builtLit, _, err := miglBuild(miglOptions{
		Style: "outpost", Width: 4.0, Depth: 5.4, Height: 2.5, Courses: 6, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := miglBuild(miglOptions{
		Style: "outpost", Width: 4.0, Depth: 5.4, Height: 2.5, Courses: 6, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("dark build: %v", err)
	}
	var litEmissive, darkEmissive float32
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "igloo_glow" {
			litEmissive = p.Material.Emissive.X
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "igloo_glow" {
			darkEmissive = p.Material.Emissive.X
		}
	}
	if litEmissive <= 0 || darkEmissive != 0 {
		t.Fatalf("expected lit emissive > 0 and dark emissive == 0, got lit=%v dark=%v", litEmissive, darkEmissive)
	}
}

func TestMeshIglooCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSnow := filepath.Join(dir, "snow_igloo.glb")

	// JSON run for classic snow-block igloo.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "igloo",
		"-style", "snow",
		"-width", "4.4",
		"-depth", "6.0",
		"-height", "2.7",
		"-courses", "8",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outSnow,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh igloo snow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc miglResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSnow ||
		doc.Style != "snow" || doc.Courses != 8 || !doc.Lit ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outSnow)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for sci-fi polar outpost igloo.
	outOutpost := filepath.Join(dir, "outpost_igloo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "igloo",
		"-style", "outpost",
		"-o", outOutpost,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh igloo outpost exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOutpost) ||
		!strings.Contains(stdout.String(), "style=outpost") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshIglooCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "igloo"},
		{"gen", "mesh", "igloo", "extra.glb", "-o", outPath},
		{"gen", "mesh", "igloo", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "igloo", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "igloo", "-width", "25.0", "-o", outPath},
		{"gen", "mesh", "igloo", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "igloo", "-depth", "30.0", "-o", outPath},
		{"gen", "mesh", "igloo", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "igloo", "-height", "20.0", "-o", outPath},
		{"gen", "mesh", "igloo", "-courses", "2", "-o", outPath},
		{"gen", "mesh", "igloo", "-courses", "20", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
