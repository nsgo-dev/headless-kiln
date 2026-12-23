package meshe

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

func TestMeshExosuitStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "loader", minSubmeshes: 6},
		{name: "combat", minSubmeshes: 7},
		{name: "frame", minSubmeshes: 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mexsBuild(mexsOptions{
				Style:    tc.name,
				Segments: mexsDefaultSegments,
				Seed:     1,
			})
			if err != nil {
				t.Fatalf("mexsBuild(%s) error: %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected report for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.Width <= 0.5 || rep.Depth <= 0.5 || rep.Height <= 1.5 {
				t.Fatalf("style %s unrealistic bounds: w=%.3f d=%.3f h=%.3f", tc.name, rep.Width, rep.Depth, rep.Height)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid mesh counts: pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if !mexsIsFinite(float64(p.X)) || !mexsIsFinite(float64(p.Y)) || !mexsIsFinite(float64(p.Z)) {
							t.Fatalf("style %s part %s vertex %d non-finite: %v", tc.name, part.Material.Name, i, p)
						}
					}
					for i, uv := range m.UVs {
						if !mexsIsFinite(float64(uv.X)) || !mexsIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", tc.name, part.Material.Name, i, uv)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s normal %d not unit length: %v (len=%f)", tc.name, part.Material.Name, i, n, l)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("style %s part %s index %d out of range: %d >= %d", tc.name, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshExosuitDimensionsAndDeterminism(t *testing.T) {
	// Target dimension overrides preserve grounding and unit normals.
	built, rep, err := mexsBuild(mexsOptions{
		Style:    "combat",
		Width:    2.0,
		Depth:    1.4,
		Height:   3.0,
		Segments: 12,
		Seed:     9,
	})
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.Width-2.0) > 1e-4 || math.Abs(rep.Depth-1.4) > 1e-4 || math.Abs(rep.Height-3.0) > 1e-4 {
		t.Fatalf("dimension fit mismatch: got %.4fx%.4fx%.4f, want 2.0x3.0x1.4", rep.Width, rep.Height, rep.Depth)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded at y=0: boundsMin=%v", rep.BoundsMin)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("scaled normal %d not unit length: %v (len=%f)", i, n, l)
				}
			}
		}
	}

	// Byte-for-byte determinism.
	dir := t.TempDir()
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	opts := mexsOptions{Style: "loader", Segments: 16, Seed: 42}
	if _, err := mexsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mexsWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Different seed alters generated geometry bytes.
	outC := filepath.Join(dir, "det-c.glb")
	if _, err := mexsWriteGLB(outC, mexsOptions{Style: "loader", Segments: 16, Seed: 99}); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshExosuitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLoader := filepath.Join(dir, "loader.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "exosuit",
		"-style", "loader",
		"-height", "2.8",
		"-segments", "16",
		"-seed", "7",
		"-json",
		"-o", outLoader,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh exosuit loader exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mexsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLoader ||
		doc.Style != "loader" || doc.Segments != 16 || doc.Seed != 7 ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.Height-2.8) > 1e-4 {
		t.Fatalf("expected height=2.8, got %.4f", doc.Height)
	}

	data, err := os.ReadFile(outLoader)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for frame style.
	outFrame := filepath.Join(dir, "frame.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "exosuit",
		"-style", "frame",
		"-o", outFrame,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh exosuit frame exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFrame) || !strings.Contains(stdout.String(), "style=frame") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshExosuitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "exosuit"},
		{"gen", "mesh", "exosuit", "extra.glb", "-o", outPath},
		{"gen", "mesh", "exosuit", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "exosuit", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "exosuit", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "exosuit", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "exosuit", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "exosuit", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
