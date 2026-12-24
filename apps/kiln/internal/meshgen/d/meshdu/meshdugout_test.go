package meshdu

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

func TestMeshDugoutAllStylesAndGeometry(t *testing.T) {
	styles := []string{mdgotStyleBaseball, mdgotStyleSoccer}
	dir := t.TempDir()

	for idx, style := range styles {
		opts := mdgotOptions{
			Style:  style,
			Width:  6.0,
			Depth:  2.2,
			Height: 2.5,
			Gear:   true,
			Seed:   int64(idx + 1),
		}
		built, rep, err := mdgotBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mdgotBuild error: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes < 7 {
			t.Fatalf("style %s: expected at least 7 material submeshes with gear=true, got %d (%v)", style, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height*0.85 {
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

		// Verify exported GLB parses cleanly via gltf.Load.
		outPath := filepath.Join(dir, style+".glb")
		if _, err := mdgotWriteGLB(outPath, opts); err != nil {
			t.Fatalf("style %s: mdgotWriteGLB error: %v", style, err)
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("style %s: read glb: %v", style, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("style %s: gltf.Load failed: %v", style, err)
		}
		if len(g.Materials) != rep.Submeshes {
			t.Fatalf("style %s: expected %d GLB materials, got %d", style, rep.Submeshes, len(g.Materials))
		}
	}
}

func TestMeshDugoutDeterminismGearAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mdgotOptions{
		Style:  mdgotStyleBaseball,
		Width:  7.2,
		Depth:  2.6,
		Height: 2.8,
		Gear:   true,
		Seed:   42,
	}
	if _, err := mdgotWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdgotWriteGLB(outB, opts); err != nil {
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

	// Gear toggle reduces triangle count for both styles.
	for _, style := range []string{mdgotStyleBaseball, mdgotStyleSoccer} {
		withGear := mdgotOptions{
			Style:  style,
			Width:  6.0,
			Depth:  2.2,
			Height: 2.5,
			Gear:   true,
			Seed:   7,
		}
		noGear := withGear
		noGear.Gear = false
		_, repWith, err := mdgotBuild(withGear)
		if err != nil {
			t.Fatalf("style %s with gear: %v", style, err)
		}
		_, repWithout, err := mdgotBuild(noGear)
		if err != nil {
			t.Fatalf("style %s without gear: %v", style, err)
		}
		if repWith.Triangles <= repWithout.Triangles {
			t.Fatalf("style %s: expected gear=true (%d tris) > gear=false (%d tris)", style, repWith.Triangles, repWithout.Triangles)
		}
	}

	// Custom dimensions scale width, depth, and height bounds cleanly.
	smallOpts := mdgotOptions{Style: mdgotStyleSoccer, Width: 3.2, Depth: 1.6, Height: 2.0, Gear: true, Seed: 3}
	largeOpts := mdgotOptions{Style: mdgotStyleSoccer, Width: 9.6, Depth: 3.2, Height: 3.4, Gear: true, Seed: 3}
	_, repSmall, err := mdgotBuild(smallOpts)
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := mdgotBuild(largeOpts)
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	smallSpanX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	largeSpanX := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	smallSpanZ := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	largeSpanZ := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	if largeSpanX <= smallSpanX*2.0 {
		t.Fatalf("expected large width span (%v) > 2x small width span (%v)", largeSpanX, smallSpanX)
	}
	if largeSpanZ <= smallSpanZ*1.5 {
		t.Fatalf("expected large depth span (%v) > 1.5x small depth span (%v)", largeSpanZ, smallSpanZ)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.4 {
		t.Fatalf("expected large height (%v) > 1.4x small height (%v)", repLarge.BoundsMax[1], repSmall.BoundsMax[1])
	}
}

func TestMeshDugoutCLIOperationsAndErrors(t *testing.T) {
	dir := t.TempDir()
	outSoccer := filepath.Join(dir, "soccer.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dugout",
		"-style", "soccer",
		"-width", "6.4",
		"-depth", "2.4",
		"-height", "2.6",
		"-gear=true",
		"-seed", "11",
		"-json",
		"-o", outSoccer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dugout soccer exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdgotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSoccer ||
		doc.Style != "soccer" || !doc.Gear || doc.Seed != 11 ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	// Plain text run for baseball style with gear=false.
	outBaseball := filepath.Join(dir, "baseball.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dugout",
		"-style", "baseball",
		"-width", "5.5",
		"-depth", "2.0",
		"-height", "2.4",
		"-gear=false",
		"-o", outBaseball,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dugout baseball exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBaseball) ||
		!strings.Contains(stdout.String(), "style=baseball") ||
		!strings.Contains(stdout.String(), "gear=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// The park style moved to gen mesh baseball -preset park-dugout.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "dugout", "-style", "park", "-o", filepath.Join(dir, "park.glb")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("gen mesh dugout -style park exit %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(stderr.String(), "gen mesh baseball -preset park-dugout") || !strings.Contains(stderr.String(), "-fence-height for -height") {
		t.Fatalf("stderr %q does not name the replacement", stderr.String())
	}

	// CLI usage errors must return ExitUsage.
	badCases := [][]string{
		{"gen", "mesh", "dugout"},
		{"gen", "mesh", "dugout", "-o", filepath.Join(dir, "x.glb"), "extra-arg"},
		{"gen", "mesh", "dugout", "-style", "cricket", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "dugout", "-width", "0", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "dugout", "-width", "99", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "dugout", "-depth", "0.5", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "dugout", "-height", "1.0", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
