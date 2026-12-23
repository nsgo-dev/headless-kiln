package meshdr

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

func TestMeshDrumWarAllStylesAndValidity(t *testing.T) {
	styles := []string{"odaiko", "tribal", "parade"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mdrmwOptions{
				Style:  style,
				Width:  1.4,
				Depth:  1.2,
				Height: 1.8,
				Sticks: true,
				Seed:   42,
			}
			built, rep, err := mdrmwBuildScene(opts)
			if err != nil {
				t.Fatalf("mdrmwBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != int(mdrmwSlotCount) {
				t.Fatalf("style %s: unexpected counts %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8*opts.Height || rep.BoundsMax[1] > 1.35*opts.Height {
				t.Fatalf("style %s: expected BoundsMax[1] near %.2f, got %v", style, opts.Height, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("style %s: expected 1 drawable, got %d", style, len(built.Drawables))
			}

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: invalid mesh counts verts=%d idx=%d", style, part.MeshID, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %d: mismatched attribute lengths", style, part.MeshID)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d: non-finite position at %d: %+v", style, part.MeshID, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style %s part %d: non-unit normal at %d: len=%v", style, part.MeshID, i, nLen)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d: non-finite UV at %d: %+v", style, part.MeshID, i, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("style %s part %d: out-of-range index %d >= %d", style, part.MeshID, idx, vCount)
					}
				}
			}

			// Verify exported GLB loads cleanly via gltf.Load.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mdrmwWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mdrmwWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != int(mdrmwSlotCount) {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", style, mdrmwSlotCount, len(g.Materials))
			}
		})
	}
}

func TestMeshDrumWarSticksDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mdrmwOptions{
		Style:  "odaiko",
		Width:  1.6,
		Depth:  1.3,
		Height: 2.0,
		Sticks: true,
		Seed:   77,
	}
	if _, err := mdrmwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := mdrmwWriteGLB(outB, opts); err != nil {
		t.Fatalf("write det_b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB output, got %d vs %d bytes differing", len(bytesA), len(bytesB))
	}

	// Different seed produces distinct GLB bytes.
	outC := filepath.Join(dir, "det_c.glb")
	optsDiffSeed := opts
	optsDiffSeed.Seed = 78
	if _, err := mdrmwWriteGLB(outC, optsDiffSeed); err != nil {
		t.Fatalf("write det_c: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read det_c: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB output")
	}

	// -sticks toggle removes the drumstick submesh and reduces vertex/triangle counts across all styles.
	for _, style := range []string{"odaiko", "tribal", "parade"} {
		_, repWith, err := mdrmwBuildScene(mdrmwOptions{Style: style, Width: 1.4, Depth: 1.2, Height: 1.8, Sticks: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s sticks=true: %v", style, err)
		}
		_, repWithout, err := mdrmwBuildScene(mdrmwOptions{Style: style, Width: 1.4, Depth: 1.2, Height: 1.8, Sticks: false, Seed: 5})
		if err != nil {
			t.Fatalf("%s sticks=false: %v", style, err)
		}
		if repWith.Submeshes != int(mdrmwSlotCount) || repWithout.Submeshes != int(mdrmwSlotCount)-1 {
			t.Fatalf("style %s: expected submeshes %d vs %d, got %d vs %d",
				style, mdrmwSlotCount, mdrmwSlotCount-1, repWith.Submeshes, repWithout.Submeshes)
		}
		if repWith.Vertices <= repWithout.Vertices || repWith.Triangles <= repWithout.Triangles {
			t.Fatalf("style %s: expected sticks=true to add geometry, got verts %d vs %d",
				style, repWith.Vertices, repWithout.Vertices)
		}
		if math.Abs(repWithout.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s sticks=false: expected grounded BoundsMin[1]=0, got %v", style, repWithout.BoundsMin)
		}
	}

	// Custom dimensions scale bounding box proportionally.
	_, repSmall, err := mdrmwBuildScene(mdrmwOptions{Style: "parade", Width: 1.0, Depth: 1.0, Height: 1.4, Sticks: true, Seed: 3})
	if err != nil {
		t.Fatalf("small parade: %v", err)
	}
	_, repLarge, err := mdrmwBuildScene(mdrmwOptions{Style: "parade", Width: 2.0, Depth: 2.0, Height: 2.8, Sticks: true, Seed: 3})
	if err != nil {
		t.Fatalf("large parade: %v", err)
	}
	if math.Abs(repLarge.BoundsMax[1]-repSmall.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("expected 2x height %.4f, got %.4f", repSmall.BoundsMax[1]*2.0, repLarge.BoundsMax[1])
	}
	smallSpanX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	largeSpanX := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	if math.Abs(largeSpanX-smallSpanX*2.0) > 1e-2 {
		t.Fatalf("expected 2x width %.4f, got %.4f", smallSpanX*2.0, largeSpanX)
	}
}

func TestMeshDrumWarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOdaiko := filepath.Join(dir, "odaiko.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "drumwar",
		"-style", "odaiko",
		"-width", "1.5",
		"-depth", "1.3",
		"-height", "1.9",
		"-sticks=true",
		"-seed", "7",
		"-json",
		"-o", outOdaiko,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drumwar odaiko exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdrmwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOdaiko ||
		doc.Style != "odaiko" || !doc.Sticks ||
		doc.Submeshes != int(mdrmwSlotCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOdaiko)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != int(mdrmwSlotCount) {
		t.Fatalf("expected %d materials in GLB, got %d", mdrmwSlotCount, len(g.Materials))
	}

	// Plain text run for tribal style without sticks.
	outTribal := filepath.Join(dir, "tribal.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "drumwar",
		"-style", "tribal",
		"-sticks=false",
		"-o", outTribal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drumwar tribal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTribal) ||
		!strings.Contains(stdout.String(), "style=tribal") ||
		!strings.Contains(stdout.String(), "sticks=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDrumWarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "drumwar"},
		{"gen", "mesh", "drumwar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "drumwar", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "drumwar", "-width", "0", "-o", outPath},
		{"gen", "mesh", "drumwar", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "drumwar", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
