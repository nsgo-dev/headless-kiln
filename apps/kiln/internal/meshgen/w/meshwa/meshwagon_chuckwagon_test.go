package meshwa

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

func TestMeshChuckwagonAllStylesAndGeometry(t *testing.T) {
	styles := []string{"western", "merchant", "caravan"}

	for idx, style := range styles {
		opts := mcwgOptions{
			Style:  style,
			Width:  mcwgDefaultWidth,
			Depth:  mcwgDefaultDepth,
			Height: mcwgDefaultHeight,
			Spokes: mcwgDefaultSpokes,
			Hoops:  mcwgDefaultHoops,
			Seed:   int64(idx + 1),
		}
		built, rep, err := mcwgBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mcwgBuild error: %v", style, err)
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
		if rep.BoundsMax[1] < 2.0 {
			t.Fatalf("style %s: unexpected height boundsMax[1]=%v", style, rep.BoundsMax[1])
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

func TestMeshChuckwagonDeterminismAndParams(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcwgOptions{
		Style:  "western",
		Width:  1.9,
		Depth:  3.8,
		Height: 2.6,
		Spokes: 14,
		Hoops:  6,
		Seed:   42,
	}
	if _, err := mcwgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcwgWriteGLB(outB, opts); err != nil {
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

	// More spokes and hoops increase triangle count.
	_, repLow, err := mcwgBuild(mcwgOptions{
		Style: "merchant", Width: 1.85, Depth: 3.6, Height: 2.55, Spokes: 6, Hoops: 3, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build low: %v", err)
	}
	_, repHigh, err := mcwgBuild(mcwgOptions{
		Style: "merchant", Width: 1.85, Depth: 3.6, Height: 2.55, Spokes: 16, Hoops: 7, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build high: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more spokes/hoops to increase triangles: high=%d <= low=%d", repHigh.Triangles, repLow.Triangles)
	}
}

func TestMeshChuckwagonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWestern := filepath.Join(dir, "western.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mcwgCommand}, []string{
		"gen", "mesh", "wagon",
		"-style", "western",
		"-width", "1.9",
		"-depth", "3.7",
		"-height", "2.6",
		"-spokes", "12",
		"-hoops", "5",
		"-seed", "7",
		"-json",
		"-o", outWestern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh wagon western exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcwgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWestern ||
		doc.Style != "western" || doc.Spokes != 12 || doc.Hoops != 5 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWestern)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for caravan style.
	outCaravan := filepath.Join(dir, "caravan.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mcwgCommand}, []string{
		"gen", "mesh", "wagon",
		"-style", "caravan",
		"-o", outCaravan,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh wagon caravan exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCaravan) || !strings.Contains(stdout.String(), "style=caravan") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshChuckwagonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wagon"},
		{"gen", "mesh", "wagon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "wagon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "wagon", "-width", "0", "-o", outPath},
		{"gen", "mesh", "wagon", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "wagon", "-height", "0", "-o", outPath},
		{"gen", "mesh", "wagon", "-spokes", "5", "-o", outPath},
		{"gen", "mesh", "wagon", "-spokes", "25", "-o", outPath},
		{"gen", "mesh", "wagon", "-hoops", "2", "-o", outPath},
		{"gen", "mesh", "wagon", "-hoops", "11", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mcwgCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
