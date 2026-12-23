package meshpo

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

func TestMeshPorticoAllStylesAndGeometry(t *testing.T) {
	styles := []string{"doric", "corinthian", "ruined"}

	for idx, style := range styles {
		opts := mprtcOptions{
			Style:   style,
			Width:   mprtcDefaultWidth,
			Depth:   mprtcDefaultDepth,
			Height:  mprtcDefaultHeight,
			Columns: mprtcDefaultColumns,
			Seed:    int64(idx + 1),
		}
		built, rep, err := mprtcBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mprtcBuild error: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes != 7 {
			t.Fatalf("style %s: expected 7 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: expected mesh grounded on y=0, got boundsMin[1]=%v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height*0.92 {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v (requested %v)", style, rep.BoundsMax[1], opts.Height)
		}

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

func TestMeshPorticoDeterminismColumnsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mprtcOptions{
		Style:   "ruined",
		Width:   13.5,
		Depth:   6.2,
		Height:  8.4,
		Columns: 6,
		Seed:    42,
	}
	if _, err := mprtcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mprtcWriteGLB(outB, opts); err != nil {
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

	// Column count scaling: 8 columns produces strictly more triangles than 4 columns.
	base4 := mprtcOptions{
		Style:   "corinthian",
		Width:   12.0,
		Depth:   5.6,
		Height:  7.8,
		Columns: 4,
		Seed:    7,
	}
	_, rep4, err := mprtcBuild(base4)
	if err != nil {
		t.Fatalf("build 4 cols: %v", err)
	}
	base8 := base4
	base8.Columns = 8
	_, rep8, err := mprtcBuild(base8)
	if err != nil {
		t.Fatalf("build 8 cols: %v", err)
	}
	if rep8.Triangles <= rep4.Triangles {
		t.Fatalf("expected 8 columns (%d tris) > 4 columns (%d tris)", rep8.Triangles, rep4.Triangles)
	}

	// Custom dimensions scale bounds cleanly.
	wide := mprtcOptions{
		Style:   "doric",
		Width:   18.0,
		Depth:   6.5,
		Height:  9.5,
		Columns: 8,
		Seed:    3,
	}
	_, repWide, err := mprtcBuild(wide)
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	spanX := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	spanZ := repWide.BoundsMax[2] - repWide.BoundsMin[2]
	if spanX < wide.Width*0.95 {
		t.Fatalf("expected X span >= %.2f, got %.2f", wide.Width*0.95, spanX)
	}
	if spanX <= spanZ {
		t.Fatalf("expected wider X span (%.2f) > Z span (%.2f)", spanX, spanZ)
	}
	if math.Abs(repWide.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", repWide.BoundsMin[1])
	}
}

func TestMeshPorticoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDoric := filepath.Join(dir, "doric.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "portico",
		"-style", "doric",
		"-width", "12.5",
		"-depth", "5.8",
		"-height", "8.0",
		"-columns", "6",
		"-seed", "9",
		"-json",
		"-o", outDoric,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portico doric exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprtcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDoric ||
		doc.Style != "doric" || doc.Columns != 6 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outDoric)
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

	// Plain text run for corinthian style.
	outCorinthian := filepath.Join(dir, "corinthian.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "portico",
		"-style", "corinthian",
		"-width", "14.0",
		"-depth", "6.0",
		"-height", "8.8",
		"-columns", "8",
		"-o", outCorinthian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portico corinthian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCorinthian) ||
		!strings.Contains(stdout.String(), "style=corinthian") ||
		!strings.Contains(stdout.String(), "columns=8") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	corinthianData, err := os.ReadFile(outCorinthian)
	if err != nil {
		t.Fatalf("read corinthian glb: %v", err)
	}
	if _, err := gltf.Load(corinthianData, nil); err != nil {
		t.Fatalf("gltf.Load corinthian failed: %v", err)
	}
}

func TestMeshPorticoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "portico"},
		{"gen", "mesh", "portico", "extra.glb", "-o", outPath},
		{"gen", "mesh", "portico", "-style", "gothic", "-o", outPath},
		{"gen", "mesh", "portico", "-width", "0", "-o", outPath},
		{"gen", "mesh", "portico", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "portico", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "portico", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "portico", "-columns", "3", "-o", outPath},
		{"gen", "mesh", "portico", "-columns", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
