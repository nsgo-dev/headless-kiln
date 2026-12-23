package meshgo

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

func TestMeshGoTableAllStylesAndGeometry(t *testing.T) {
	cases := []struct {
		style  string
		width  float64
		depth  float64
		height float64
		seed   int64
	}{
		{style: "goban", width: 1.10, depth: 0.95, height: 0.36, seed: 1},
		{style: "scholar", width: 1.24, depth: 0.88, height: 0.74, seed: 2},
		{style: "tournament", width: 1.32, depth: 0.84, height: 0.74, seed: 3},
	}

	for _, tc := range cases {
		opts := mgotbOptions{
			Style:  tc.style,
			Width:  tc.width,
			Depth:  tc.depth,
			Height: tc.height,
			Stones: true,
			Seed:   tc.seed,
		}
		built, rep, err := mgotbBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mgotbBuild error: %v", tc.style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes != 7 {
			t.Fatalf("style %s: expected 7 material submeshes with stones=true, got %d (%v)", tc.style, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", tc.style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < tc.height*0.95 {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v (requested %v)", tc.style, rep.BoundsMax[1], tc.height)
		}

		// Validate every vertex, unit normal, UV, and triangle index across all parts.
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
						tc.style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: indices not multiple of 3: %d", tc.style, pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite position %v", tc.style, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %d vert %d: non-unit normal %v (len=%v)", tc.style, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite UV %v", tc.style, pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, triIdx := range m.Indices {
					if triIdx >= nVerts {
						t.Fatalf("style %s part %d index %d out of bounds (%d >= %d)", tc.style, pi, ii, triIdx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshGoTableDeterminismAndToggles(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mgotbOptions{
		Style:  "scholar",
		Width:  1.24,
		Depth:  0.88,
		Height: 0.74,
		Stones: true,
		Seed:   42,
	}
	if _, err := mgotbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgotbWriteGLB(outB, opts); err != nil {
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

	// -stones toggle removes stones & bowls, reducing triangles and omitting stone materials.
	for _, style := range []string{"goban", "scholar", "tournament"} {
		withStones := mgotbOptions{
			Style:  style,
			Width:  1.15,
			Depth:  0.90,
			Height: 0.56,
			Stones: true,
			Seed:   7,
		}
		_, repWith, err := mgotbBuild(withStones)
		if err != nil {
			t.Fatalf("style %s with stones: %v", style, err)
		}

		noStones := withStones
		noStones.Stones = false
		_, repNo, err := mgotbBuild(noStones)
		if err != nil {
			t.Fatalf("style %s without stones: %v", style, err)
		}
		if repWith.Triangles <= repNo.Triangles {
			t.Fatalf("style %s: expected stones=true (%d tris) > stones=false (%d tris)", style, repWith.Triangles, repNo.Triangles)
		}
		if repNo.Submeshes != 5 {
			t.Fatalf("style %s: expected 5 submeshes when stones=false, got %d (%v)", style, repNo.Submeshes, repNo.Materials)
		}
		if math.Abs(repNo.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s stones=false: expected grounded y=0, got %v", style, repNo.BoundsMin[1])
		}
	}

	// Custom dimensions scale footprint cleanly.
	wide := mgotbOptions{
		Style:  "tournament",
		Width:  1.60,
		Depth:  0.80,
		Height: 0.78,
		Stones: true,
		Seed:   5,
	}
	_, repWide, err := mgotbBuild(wide)
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	spanX := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	spanZ := repWide.BoundsMax[2] - repWide.BoundsMin[2]
	if spanX <= spanZ {
		t.Fatalf("expected wider X footprint (%v) > Z footprint (%v)", spanX, spanZ)
	}
}

func TestMeshGoTableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGoban := filepath.Join(dir, "goban.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "goatable",
		"-style", "goban",
		"-width", "1.12",
		"-depth", "0.96",
		"-height", "0.38",
		"-stones=true",
		"-seed", "9",
		"-json",
		"-o", outGoban,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh goatable goban exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgotbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGoban ||
		doc.Style != "goban" || !doc.Stones || doc.Seed != 9 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outGoban)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for tournament style with stones disabled.
	outTourney := filepath.Join(dir, "tournament.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "goatable",
		"-style", "tournament",
		"-width", "1.30",
		"-depth", "0.84",
		"-height", "0.74",
		"-stones=false",
		"-o", outTourney,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh goatable tournament exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTourney) ||
		!strings.Contains(stdout.String(), "style=tournament") ||
		!strings.Contains(stdout.String(), "stones=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataTourney, err := os.ReadFile(outTourney)
	if err != nil {
		t.Fatalf("read tournament glb: %v", err)
	}
	gTourney, err := gltf.Load(dataTourney, nil)
	if err != nil {
		t.Fatalf("gltf.Load tournament failed: %v", err)
	}
	if len(gTourney.Materials) != 5 {
		t.Fatalf("expected 5 materials in tournament GLB with stones=false, got %d", len(gTourney.Materials))
	}
}

func TestMeshGoTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	badCases := [][]string{
		{"gen", "mesh", "goatable"},                                 // missing -o
		{"gen", "mesh", "goatable", "-o", out, "extra"},             // positional arg
		{"gen", "mesh", "goatable", "-o", out, "-style", "unknown"}, // bad style
		{"gen", "mesh", "goatable", "-o", out, "-width", "0"},       // non-positive width
		{"gen", "mesh", "goatable", "-o", out, "-depth", "-0.5"},    // negative depth
		{"gen", "mesh", "goatable", "-o", out, "-height", "0"},      // non-positive height
	}

	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
