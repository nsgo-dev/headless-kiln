package meshy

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

func TestMeshYurtAllStylesAndGeometry(t *testing.T) {
	styles := []string{"steppe", "warlord", "nordic"}

	for idx, style := range styles {
		opts := myrtOptions{
			Style:    style,
			Width:    5.4,
			Depth:    5.4,
			Height:   3.4,
			Segments: 24,
			Ropes:    true,
			Chimney:  true,
			Banners:  true,
			Seed:     int64(idx + 1),
		}
		built, rep, err := myrtBuild(opts)
		if err != nil {
			t.Fatalf("style %s: myrtBuild error: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes != 6 {
			t.Fatalf("style %s: expected 6 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height*0.95 {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v (requested %v)", style, rep.BoundsMax[1], opts.Height)
		}

		// Validate every vertex, unit normal, UV, and triangle index across all parts.
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
						style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: indices not multiple of 3: %d", style, pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite position %v", style, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %d vert %d: non-unit normal %v (len=%v)", style, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite UV %v", style, pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, triIdx := range m.Indices {
					if triIdx >= nVerts {
						t.Fatalf("style %s part %d index %d out of bounds (%d >= %d)", style, pi, ii, triIdx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshYurtDeterminismAndToggles(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := myrtOptions{
		Style:    "warlord",
		Width:    6.2,
		Depth:    5.8,
		Height:   4.2,
		Segments: 28,
		Ropes:    true,
		Chimney:  true,
		Banners:  true,
		Seed:     42,
	}
	if _, err := myrtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := myrtWriteGLB(outB, opts); err != nil {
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

	// Feature toggles alter triangle counts as expected.
	base := myrtOptions{
		Style:    "steppe",
		Width:    5.4,
		Depth:    5.4,
		Height:   3.4,
		Segments: 24,
		Ropes:    true,
		Chimney:  true,
		Banners:  true,
		Seed:     7,
	}
	_, repAll, err := myrtBuild(base)
	if err != nil {
		t.Fatalf("build all: %v", err)
	}
	noRopes := base
	noRopes.Ropes = false
	_, repNoRopes, err := myrtBuild(noRopes)
	if err != nil {
		t.Fatalf("build no ropes: %v", err)
	}
	if repAll.Triangles <= repNoRopes.Triangles {
		t.Fatalf("expected ropes=true (%d tris) > ropes=false (%d tris)", repAll.Triangles, repNoRopes.Triangles)
	}

	noChimney := base
	noChimney.Chimney = false
	_, repNoChimney, err := myrtBuild(noChimney)
	if err != nil {
		t.Fatalf("build no chimney: %v", err)
	}
	if repAll.Triangles <= repNoChimney.Triangles {
		t.Fatalf("expected chimney=true (%d tris) > chimney=false (%d tris)", repAll.Triangles, repNoChimney.Triangles)
	}

	noBanners := base
	noBanners.Banners = false
	_, repNoBanners, err := myrtBuild(noBanners)
	if err != nil {
		t.Fatalf("build no banners: %v", err)
	}
	if repAll.Triangles <= repNoBanners.Triangles {
		t.Fatalf("expected banners=true (%d tris) > banners=false (%d tris)", repAll.Triangles, repNoBanners.Triangles)
	}

	// Non-uniform dimensions scale footprint cleanly.
	wide := base
	wide.Width = 7.6
	wide.Depth = 4.6
	_, repWide, err := myrtBuild(wide)
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	spanX := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	spanZ := repWide.BoundsMax[2] - repWide.BoundsMin[2]
	if spanX <= spanZ {
		t.Fatalf("expected wider X footprint (%v) > Z footprint (%v)", spanX, spanZ)
	}
}

func TestMeshYurtCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSteppe := filepath.Join(dir, "steppe.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "yurt",
		"-style", "steppe",
		"-width", "5.8",
		"-depth", "5.6",
		"-height", "3.6",
		"-segments", "24",
		"-ropes=true",
		"-chimney=true",
		"-banners=true",
		"-seed", "9",
		"-json",
		"-o", outSteppe,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh yurt steppe exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc myrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSteppe ||
		doc.Style != "steppe" || doc.Segments != 24 || !doc.Ropes || !doc.Chimney || !doc.Banners ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outSteppe)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for nordic style.
	outNordic := filepath.Join(dir, "nordic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "yurt",
		"-style", "nordic",
		"-width", "5.2",
		"-depth", "5.2",
		"-height", "3.8",
		"-ropes=false",
		"-o", outNordic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh yurt nordic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outNordic) ||
		!strings.Contains(stdout.String(), "style=nordic") ||
		!strings.Contains(stdout.String(), "ropes=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	nordicData, err := os.ReadFile(outNordic)
	if err != nil {
		t.Fatalf("read nordic glb: %v", err)
	}
	if _, err := gltf.Load(nordicData, nil); err != nil {
		t.Fatalf("gltf.Load nordic failed: %v", err)
	}
}

func TestMeshYurtCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "yurt"},
		{"gen", "mesh", "yurt", "extra.glb", "-o", outPath},
		{"gen", "mesh", "yurt", "-style", "igloo", "-o", outPath},
		{"gen", "mesh", "yurt", "-width", "0", "-o", outPath},
		{"gen", "mesh", "yurt", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "yurt", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "yurt", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "yurt", "-segments", "8", "-o", outPath},
		{"gen", "mesh", "yurt", "-segments", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
