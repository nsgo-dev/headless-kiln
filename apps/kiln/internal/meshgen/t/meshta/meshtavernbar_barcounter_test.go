package meshta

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

func TestMeshBarCounterAllStylesAndGeometry(t *testing.T) {
	styles := []string{"pub", "saloon", "neon"}

	for idx, style := range styles {
		opts := mbrcnOptions{
			Style:  style,
			Width:  3.6,
			Depth:  1.2,
			Height: 1.12,
			Stools: 3,
			Lit:    true,
			Seed:   int64(idx + 1),
		}
		built, rep, err := mbrcnBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mbrcnBuild error: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes < 6 {
			t.Fatalf("style %s: expected at least 6 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v (requested %v)", style, rep.BoundsMax[1], opts.Height)
		}

		// Validate every vertex, unit normal, UV, and triangle index across all parts.
		hasEmissive := false
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
		if !hasEmissive {
			t.Fatalf("style %s: expected emissive material when lit=true", style)
		}
	}
}

func TestMeshBarCounterDeterminismAndToggles(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mbrcnOptions{
		Style:  "neon",
		Width:  4.2,
		Depth:  1.4,
		Height: 1.15,
		Stools: 4,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mbrcnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbrcnWriteGLB(outB, opts); err != nil {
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

	// Stools count increases geometry monotonically and stays grounded at y=0.
	base := mbrcnOptions{
		Style:  "pub",
		Width:  3.6,
		Depth:  1.2,
		Height: 1.12,
		Stools: 0,
		Lit:    true,
		Seed:   7,
	}
	_, rep0, err := mbrcnBuild(base)
	if err != nil {
		t.Fatalf("build stools=0: %v", err)
	}
	if math.Abs(rep0.BoundsMin[1]) > 1e-4 {
		t.Fatalf("stools=0: expected grounded boundsMin[1]=0, got %v", rep0.BoundsMin[1])
	}

	s3 := base
	s3.Stools = 3
	_, rep3, err := mbrcnBuild(s3)
	if err != nil {
		t.Fatalf("build stools=3: %v", err)
	}
	s5 := base
	s5.Stools = 5
	_, rep5, err := mbrcnBuild(s5)
	if err != nil {
		t.Fatalf("build stools=5: %v", err)
	}
	if !(rep0.Triangles < rep3.Triangles && rep3.Triangles < rep5.Triangles) {
		t.Fatalf("expected triangles to grow with stools: 0=%d 3=%d 5=%d", rep0.Triangles, rep3.Triangles, rep5.Triangles)
	}

	// -lit=false disables emissive materials and removes lit accent geometry.
	unlit := s3
	unlit.Lit = false
	builtUnlit, repUnlit, err := mbrcnBuild(unlit)
	if err != nil {
		t.Fatalf("build lit=false: %v", err)
	}
	if rep3.Triangles <= repUnlit.Triangles {
		t.Fatalf("expected lit=true (%d tris) > lit=false (%d tris)", rep3.Triangles, repUnlit.Triangles)
	}
	for _, dr := range builtUnlit.Drawables {
		for _, part := range dr.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when lit=false, got %v on %s", e, part.Material.Name)
			}
		}
	}

	// Custom dimensions expand X/Y/Z bounds cleanly.
	wide := base
	wide.Width = 5.4
	wide.Depth = 1.6
	wide.Height = 1.35
	_, repWide, err := mbrcnBuild(wide)
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	spanX0 := rep0.BoundsMax[0] - rep0.BoundsMin[0]
	spanXWide := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	if spanXWide <= spanX0 {
		t.Fatalf("expected wider X span (%v) > default X span (%v)", spanXWide, spanX0)
	}
	if repWide.BoundsMax[1] <= rep0.BoundsMax[1] {
		t.Fatalf("expected taller Y max (%v) > default Y max (%v)", repWide.BoundsMax[1], rep0.BoundsMax[1])
	}
}

func TestMeshBarCounterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPub := filepath.Join(dir, "pub.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbrcnCommand}, []string{
		"gen", "mesh", "tavernbar",
		"-style", "pub",
		"-width", "3.8",
		"-depth", "1.3",
		"-height", "1.14",
		"-stools", "3",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outPub,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tavernbar pub exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrcnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPub ||
		doc.Style != "pub" || doc.Stools != 3 || !doc.Lit ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outPub)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected at least 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for saloon style.
	outSaloon := filepath.Join(dir, "saloon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mbrcnCommand}, []string{
		"gen", "mesh", "tavernbar",
		"-style", "saloon",
		"-width", "3.4",
		"-depth", "1.2",
		"-height", "1.10",
		"-stools", "2",
		"-lit=false",
		"-o", outSaloon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tavernbar saloon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSaloon) ||
		!strings.Contains(stdout.String(), "style=saloon") ||
		!strings.Contains(stdout.String(), "stools=2") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	saloonData, err := os.ReadFile(outSaloon)
	if err != nil {
		t.Fatalf("read saloon glb: %v", err)
	}
	if _, err := gltf.Load(saloonData, nil); err != nil {
		t.Fatalf("gltf.Load saloon failed: %v", err)
	}

	// Usage error cases.
	badCases := [][]string{
		{"gen", "mesh", "tavernbar"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "extra"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-style", "tiki"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-width", "0"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-depth", "-1"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-height", "0"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-stools", "-1"},
		{"gen", "mesh", "tavernbar", "-o", filepath.Join(dir, "bad.glb"), "-stools", "6"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := clikit.Run([]*clikit.Command{mbrcnCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
