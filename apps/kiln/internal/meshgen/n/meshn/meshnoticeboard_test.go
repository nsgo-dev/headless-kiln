package meshn

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshNoticeBoardAllStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name        string
		expectGlass bool
		minSubmesh  int
	}{
		{name: "village", expectGlass: true, minSubmesh: 8},
		{name: "trailhead", expectGlass: true, minSubmesh: 8},
		{name: "shrine", expectGlass: false, minSubmesh: 7},
	}

	for idx, tc := range styles {
		opts := mntbOptions{
			Style: tc.name,
			Glass: true,
			Lit:   true,
			Seed:  int64(idx + 1),
		}
		built, rep, err := mntbBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mntbBuild error: %v", tc.name, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes < tc.minSubmesh {
			t.Fatalf("style %s: expected at least %d submeshes, got %d (%v)", tc.name, tc.minSubmesh, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", tc.name, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < 1.5 {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v", tc.name, rep.BoundsMax[1])
		}

		sawGlass := false
		sawLitLamp := false
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				if part.Material.AlphaMode == render3d.AlphaBlend {
					sawGlass = true
					if !part.Material.DoubleSided {
						t.Fatalf("style %s: glass material %q must be DoubleSided", tc.name, part.Material.Name)
					}
				}
				if strings.Contains(part.Material.Name, "lamp") && part.Material.Emissive.X > 0.5 {
					sawLitLamp = true
				}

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
				for ii, vIdx := range m.Indices {
					if vIdx >= nVerts {
						t.Fatalf("style %s part %d index %d out of bounds (%d >= %d)", tc.name, pi, ii, vIdx, nVerts)
					}
				}
			}
		}

		if sawGlass != tc.expectGlass {
			t.Fatalf("style %s: sawGlass=%v, want %v", tc.name, sawGlass, tc.expectGlass)
		}
		if !sawLitLamp {
			t.Fatalf("style %s: expected emissive lamp material when Lit=true", tc.name)
		}
	}
}

func TestMeshNoticeBoardFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "shrine_a.glb")
	outB := filepath.Join(dir, "shrine_b.glb")
	opts := mntbOptions{
		Style:   "shrine",
		Width:   2.4,
		Depth:   0.95,
		Height:  2.4,
		Notices: 24,
		Lit:     true,
		Seed:    42,
	}
	if _, err := mntbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mntbWriteGLB(outB, opts); err != nil {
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

	// Different seed produces different geometry bytes.
	outC := filepath.Join(dir, "shrine_c.glb")
	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	if _, err := mntbWriteGLB(outC, optsDiffSeed); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// Glass toggle removes glass submesh on village style.
	_, repWithGlass, err := mntbBuild(mntbOptions{Style: "village", Glass: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("with glass: %v", err)
	}
	_, repNoGlass, err := mntbBuild(mntbOptions{Style: "village", Glass: false, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("no glass: %v", err)
	}
	if repNoGlass.Submeshes != repWithGlass.Submeshes-1 {
		t.Fatalf("expected glass=false to drop 1 submesh, got %d vs %d", repNoGlass.Submeshes, repWithGlass.Submeshes)
	}

	// Lit=false disables emissive on lamp material.
	builtUnlit, _, err := mntbBuild(mntbOptions{Style: "trailhead", Glass: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit trailhead: %v", err)
	}
	for _, dr := range builtUnlit.Drawables {
		for _, part := range dr.Parts {
			if strings.Contains(part.Material.Name, "lamp") && part.Material.Emissive.X != 0 {
				t.Fatalf("expected zero emissive when Lit=false, got %v", part.Material.Emissive)
			}
		}
	}

	// Notice count changes triangle count.
	_, repFew, err := mntbBuild(mntbOptions{Style: "shrine", Notices: 6, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("few ema: %v", err)
	}
	_, repMany, err := mntbBuild(mntbOptions{Style: "shrine", Notices: 36, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("many ema: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected more ema plaques (%d tris) > fewer (%d tris)", repMany.Triangles, repFew.Triangles)
	}
}

func TestMeshNoticeBoardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVillage := filepath.Join(dir, "village.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "noticeboard",
		"-style", "village",
		"-width", "1.8",
		"-depth", "0.75",
		"-height", "2.5",
		"-notices", "9",
		"-glass=true",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outVillage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh noticeboard village exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mntbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVillage ||
		doc.Style != "village" || doc.Notices != 9 || !doc.Glass || !doc.Lit ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outVillage)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for trailhead and shrine.
	for _, st := range []string{"trailhead", "shrine"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "noticeboard",
			"-style", st,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh noticeboard %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+st) {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
		glbBytes, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", st, err)
		}
		if _, err := gltf.Load(glbBytes, nil); err != nil {
			t.Fatalf("gltf.Load %s failed: %v", st, err)
		}
	}
}

func TestMeshNoticeBoardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "noticeboard"},
		{"gen", "mesh", "noticeboard", "extra.glb", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-notices", "-1", "-o", outPath},
		{"gen", "mesh", "noticeboard", "-notices", "61", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
