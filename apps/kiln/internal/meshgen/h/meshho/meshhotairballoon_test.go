package meshho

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

func TestMeshHotAirBalloonStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mhablStyleClassic,
		mhablStyleMontgolfier,
		mhablStyleSteampunk,
	}

	seenPrimaryColor := make(map[[3]int]string)

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mhablBuild(mhablOptions{
				Style:  style,
				Width:  mhablDefaultWidth,
				Depth:  mhablDefaultDepth,
				Height: mhablDefaultHeight,
				Gores:  16,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhablBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 10 {
				t.Fatalf("expected 10 materials for lit %s, got %d (%v)", style, len(rep.Materials), rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			// Verify every part has valid indices, finite coordinates, unit normals, and finite UVs.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, style, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, style, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", style, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
						if math.IsNaN(nx) || math.IsInf(nx, 0) ||
							math.IsNaN(ny) || math.IsInf(ny, 0) ||
							math.IsNaN(nz) || math.IsInf(nz, 0) {
							t.Fatalf("non-finite normal in %s/%s: %+v", style, p.Material.Name, n)
						}
						nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s/%s: len=%v (%+v)", style, p.Material.Name, nLen, n)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s/%s: %+v", style, p.Material.Name, uv)
						}
					}
				}
			}

			// Verify each style has a distinct primary envelope color.
			col := built.Drawables[0].Parts[0].Material.BaseColor
			key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
			if prev, dup := seenPrimaryColor[key]; dup {
				t.Fatalf("style %s duplicated primary envelope color of %s", style, prev)
			}
			seenPrimaryColor[key] = style

			// Verify exported GLB loads cleanly via gltf.Load.
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			if _, err := mhablWriteGLB(outPath, mhablOptions{
				Style:  style,
				Width:  mhablDefaultWidth,
				Depth:  mhablDefaultDepth,
				Height: mhablDefaultHeight,
				Gores:  16,
				Lit:    true,
				Seed:   42,
			}); err != nil {
				t.Fatalf("mhablWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 10 {
				t.Fatalf("expected 10 GLB materials for %s, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshHotAirBalloonGoresLitAndDimensions(t *testing.T) {
	// -lit=true adds burner flame geometry and material compared to -lit=false.
	_, repLit, err := mhablBuild(mhablOptions{
		Style: mhablStyleClassic, Width: 10, Depth: 10, Height: 15, Gores: 16, Lit: true, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	_, repUnlit, err := mhablBuild(mhablOptions{
		Style: mhablStyleClassic, Width: 10, Depth: 10, Height: 15, Gores: 16, Lit: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	if repLit.Triangles <= repUnlit.Triangles || len(repLit.Materials) != len(repUnlit.Materials)+1 {
		t.Fatalf("expected -lit=true to add flame triangles and material: lit=%+v unlit=%+v", repLit, repUnlit)
	}

	// Higher -gores count increases envelope triangles monotonically.
	_, repG8, err := mhablBuild(mhablOptions{
		Style: mhablStyleMontgolfier, Width: 10, Depth: 10, Height: 15, Gores: 8, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("gores=8: %v", err)
	}
	_, repG16, err := mhablBuild(mhablOptions{
		Style: mhablStyleMontgolfier, Width: 10, Depth: 10, Height: 15, Gores: 16, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("gores=16: %v", err)
	}
	_, repG24, err := mhablBuild(mhablOptions{
		Style: mhablStyleMontgolfier, Width: 10, Depth: 10, Height: 15, Gores: 24, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("gores=24: %v", err)
	}
	if !(repG8.Triangles < repG16.Triangles && repG16.Triangles < repG24.Triangles) {
		t.Fatalf("expected triangle count to grow with -gores: 8=%d 16=%d 24=%d", repG8.Triangles, repG16.Triangles, repG24.Triangles)
	}

	// Custom dimensions scale width, depth, and height proportionally while remaining grounded.
	_, repBig, err := mhablBuild(mhablOptions{
		Style: mhablStyleClassic, Width: 20, Depth: 16, Height: 30, Gores: 12, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs(repBig.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected custom-sized balloon grounded at y=0, got %v", repBig.BoundsMin)
	}
	spanX := repBig.BoundsMax[0] - repBig.BoundsMin[0]
	spanY := repBig.BoundsMax[1] - repBig.BoundsMin[1]
	spanZ := repBig.BoundsMax[2] - repBig.BoundsMin[2]
	if spanX < 19.5 || spanZ < 15.5 || spanY < 29.0 {
		t.Fatalf("unexpected custom spans: X=%.2f Y=%.2f Z=%.2f", spanX, spanY, spanZ)
	}
}

func TestMeshHotAirBalloonDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhablOptions{
		Style:  mhablStyleSteampunk,
		Width:  11.5,
		Depth:  11.0,
		Height: 16.5,
		Gores:  18,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mhablWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhablWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshHotAirBalloonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "classic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hotairballoon",
		"-style", "classic",
		"-width", "10",
		"-depth", "10",
		"-height", "15",
		"-gores", "16",
		"-lit=true",
		"-seed", "5",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hotairballoon classic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhablResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "classic" || doc.Gores != 16 || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 10 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded balloon, boundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for montgolfier unlit.
	outPlain := filepath.Join(dir, "montgolfier.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hotairballoon",
		"-style", "montgolfier",
		"-gores", "12",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hotairballoon montgolfier exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "style=montgolfier") ||
		!strings.Contains(stdout.String(), "gores=12") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHotAirBalloonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hotairballoon"},
		{"gen", "mesh", "hotairballoon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-width", "0", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-height", "-5", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-gores", "6", "-o", outPath},
		{"gen", "mesh", "hotairballoon", "-gores", "32", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
