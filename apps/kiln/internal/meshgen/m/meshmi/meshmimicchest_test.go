package meshmi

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

func TestMeshMimicChestAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"classic", 8},
		{"ironbound", 6},
		{"eldritch", 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mmmcBuild(mmmcOptions{
				Style:  tc.name,
				Width:  mmmcDefaultWidth,
				Depth:  mmmcDefaultDepth,
				Height: mmmcDefaultHeight,
				Mouth:  0.72,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmmcBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.minMaterials, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected mesh grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
							p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: %+v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index at %s[%d]: %d >= %d", p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshMimicChestMouthAndDimensionsEffect(t *testing.T) {
	// Opening the mouth increases vertical height across all styles.
	for _, style := range []string{"classic", "ironbound", "eldritch"} {
		_, repClosed, err := mmmcBuild(mmmcOptions{
			Style: style, Width: 1.1, Depth: 0.72, Height: 0.78, Mouth: 0.0, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, repOpen, err := mmmcBuild(mmmcOptions{
			Style: style, Width: 1.1, Depth: 0.72, Height: 0.78, Mouth: 0.95, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.05 {
			t.Fatalf("%s: expected open mouth height (%v) > closed height (%v)",
				style, repOpen.BoundsMax[1], repClosed.BoundsMax[1])
		}
	}

	// Scaling width, depth, and height expands the bounding box cleanly while staying grounded.
	_, repSmall, err := mmmcBuild(mmmcOptions{
		Style: "classic", Width: 0.8, Depth: 0.5, Height: 0.6, Mouth: 0.5, Seed: 3,
	})
	if err != nil {
		t.Fatalf("small: %v", err)
	}
	_, repLarge, err := mmmcBuild(mmmcOptions{
		Style: "classic", Width: 2.4, Depth: 1.5, Height: 1.8, Mouth: 0.5, Seed: 3,
	})
	if err != nil {
		t.Fatalf("large: %v", err)
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-5 {
		t.Fatalf("large mesh not grounded: boundsMin.y=%v", repLarge.BoundsMin[1])
	}
	smallSpanX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	largeSpanX := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	if largeSpanX < smallSpanX*2.5 {
		t.Fatalf("expected wider bounding box for 3x width: small=%v large=%v", smallSpanX, largeSpanX)
	}
}

func TestMeshMimicChestDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mmmcOptions{
		Style:  "eldritch",
		Width:  1.2,
		Depth:  0.8,
		Height: 0.85,
		Mouth:  0.75,
		Seed:   99,
	}
	if _, err := mmmcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmmcWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mmmcWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected bit-for-bit deterministic GLB output for identical options")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshMimicChestCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outEldritch := filepath.Join(dir, "eldritch.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mimicchest",
		"-style", "eldritch",
		"-width", "1.3",
		"-depth", "0.85",
		"-height", "0.9",
		"-mouth", "0.8",
		"-seed", "17",
		"-json",
		"-o", outEldritch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mimicchest eldritch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmmcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outEldritch ||
		doc.Style != "eldritch" || doc.Mouth != 0.8 || doc.Seed != 17 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outEldritch)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 8 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for ironbound style.
	outIron := filepath.Join(dir, "ironbound.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mimicchest",
		"-style", "ironbound",
		"-mouth", "0.55",
		"-o", outIron,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mimicchest ironbound exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outIron) ||
		!strings.Contains(stdout.String(), "style=ironbound") ||
		!strings.Contains(stdout.String(), "mouth=0.55") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMimicChestCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mimicchest"},
		{"gen", "mesh", "mimicchest", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-style", "pirate", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-width", "25", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-mouth", "-0.1", "-o", outPath},
		{"gen", "mesh", "mimicchest", "-mouth", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
