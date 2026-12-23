package meshme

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

func TestMeshMedPodStylesAndMeshValidity(t *testing.T) {
	styles := []string{mmpdStyleAutopod, mmpdStyleSurgery, mmpdStyleField}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			opts := mmpdOptions{
				Style:      style,
				Width:      mmpdDefaultWidth,
				Depth:      mmpdDefaultDepth,
				Height:     mmpdDefaultHeight,
				CanopyOpen: 0.3,
				Segments:   18,
				Seed:       7,
			}

			built, rep, err := mmpdBuildScene(opts)
			if err != nil {
				t.Fatalf("mmpdBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 8 {
				t.Fatalf("style %s: unexpected counts verts=%d tris=%d submeshes=%d",
					style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("style %s: expected positive height > 1.0m, got %v", style, rep.BoundsMax[1])
			}

			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", style, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", style, part.Material.Name, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %+v", style, part.Material.Name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal %+v (len=%v)", style, part.Material.Name, n, l)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %+v", style, part.Material.Name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", style, part.Material.Name, idx, nVerts)
						}
					}
				}
			}

			if _, err := mmpdWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mmpdWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshMedPodFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	baseOpts := mmpdOptions{
		Style:      mmpdStyleAutopod,
		Width:      1.4,
		Depth:      2.4,
		Height:     1.9,
		CanopyOpen: 0.4,
		Segments:   20,
		Seed:       42,
	}
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	if _, err := mmpdWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmpdWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, _ := os.ReadFile(outA)
	bytesB, _ := os.ReadFile(outB)
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLBs")
	}

	// Different seed alters scanner/arm placement.
	seedOpts := baseOpts
	seedOpts.Seed = 99
	outSeed := filepath.Join(dir, "det_seed.glb")
	if _, err := mmpdWriteGLB(outSeed, seedOpts); err != nil {
		t.Fatalf("write seed: %v", err)
	}
	bytesSeed, _ := os.ReadFile(outSeed)
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// Increasing segments increases triangle count.
	lowSegs := baseOpts
	lowSegs.Segments = 10
	highSegs := baseOpts
	highSegs.Segments = 32
	_, repLow, _ := mmpdBuildScene(lowSegs)
	_, repHigh, _ := mmpdBuildScene(highSegs)
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected segments=32 (%d tris) > segments=10 (%d tris)", repHigh.Triangles, repLow.Triangles)
	}

	// Canopy opening alters bounding box for autopod.
	closedOpts := baseOpts
	closedOpts.CanopyOpen = 0
	openOpts := baseOpts
	openOpts.CanopyOpen = 1
	_, repClosed, _ := mmpdBuildScene(closedOpts)
	_, repOpen, _ := mmpdBuildScene(openOpts)
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.05 && repOpen.BoundsMin[0] >= repClosed.BoundsMin[0]-0.05 {
		t.Fatalf("expected open canopy to alter bounds: closed=%v..%v open=%v..%v",
			repClosed.BoundsMin, repClosed.BoundsMax, repOpen.BoundsMin, repOpen.BoundsMax)
	}

	// Larger dimensions scale overall bounds.
	smallOpts := mmpdOptions{Style: mmpdStyleField, Width: 1.0, Depth: 1.8, Height: 1.4, CanopyOpen: 0.2, Segments: 16, Seed: 1}
	largeOpts := mmpdOptions{Style: mmpdStyleField, Width: 2.0, Depth: 3.6, Height: 2.8, CanopyOpen: 0.2, Segments: 16, Seed: 1}
	_, repSmall, _ := mmpdBuildScene(smallOpts)
	_, repLarge, _ := mmpdBuildScene(largeOpts)
	if math.Abs(repLarge.BoundsMax[1]-2.0*repSmall.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x height %.4f, got %.4f", 2.0*repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
}

func TestMeshMedPodCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSurgery := filepath.Join(dir, "surgery_bay.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "medpod",
		"-style", "surgery",
		"-width", "1.6",
		"-depth", "2.5",
		"-height", "2.1",
		"-canopy-open", "0.5",
		"-segments", "24",
		"-seed", "11",
		"-json",
		"-o", outSurgery,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh medpod surgery exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmpdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSurgery ||
		doc.Style != "surgery" || doc.Segments != 24 || doc.Submeshes != 8 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Plain text run for field trauma med-bed.
	outField := filepath.Join(dir, "field_bed.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "medpod",
		"-style", "field",
		"-o", outField,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh medpod field exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outField) || !strings.Contains(stdout.String(), "style=field") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMedPodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "medpod"},
		{"gen", "mesh", "medpod", "extra.glb", "-o", outPath},
		{"gen", "mesh", "medpod", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "medpod", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "medpod", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "medpod", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "medpod", "-height", "0.4", "-o", outPath},
		{"gen", "mesh", "medpod", "-canopy-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "medpod", "-canopy-open", "1.5", "-o", outPath},
		{"gen", "mesh", "medpod", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "medpod", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
