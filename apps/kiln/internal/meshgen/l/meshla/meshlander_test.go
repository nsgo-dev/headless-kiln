package meshla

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

func TestMeshLanderStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		wantLegs       int
		wantMinSubmesh int
	}{
		{"lunar", 4.8, 4.8, 5.6, 4, 6},
		{"cargo", 6.2, 5.4, 5.2, 4, 7},
		{"colony", 6.4, 6.4, 7.8, 6, 7},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mlndOptions{
				Style:    tc.style,
				Width:    tc.width,
				Depth:    tc.depth,
				Height:   tc.height,
				Legs:     0,
				Segments: 20,
				Seed:     42,
			}
			built, rep, err := mlndBuild(opts)
			if err != nil {
				t.Fatalf("mlndBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Legs != tc.wantLegs {
				t.Fatalf("legs = %d, want %d", rep.Legs, tc.wantLegs)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("lander not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}

			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-tc.width) > 1e-2 || math.Abs(gotH-tc.height) > 1e-2 || math.Abs(gotD-tc.depth) > 1e-2 {
				t.Fatalf("bounds size = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", gotW, gotH, gotD, tc.width, tc.height, tc.depth)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mlndIsFinite(float64(p.X)) || !mlndIsFinite(float64(p.Y)) || !mlndIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mlndIsFinite(float64(uv.X)) || !mlndIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshLanderDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "lander",
			"-style", "lunar",
			"-width", "5.0",
			"-depth", "5.0",
			"-height", "5.8",
			"-legs", "4",
			"-segments", "18",
			"-seed", "123",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshLanderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLunar := filepath.Join(dir, "lunar.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lander",
		"-style", "lunar",
		"-width", "4.8",
		"-depth", "4.8",
		"-height", "5.6",
		"-seed", "7",
		"-json",
		"-o", outLunar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lander lunar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLunar ||
		doc.Style != "lunar" || doc.Legs != 4 || doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLunar)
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

	// Plain text run for colony lander with custom leg count.
	outColony := filepath.Join(dir, "colony.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "lander",
		"-style", "colony",
		"-legs", "6",
		"-o", outColony,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lander colony exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outColony) || !strings.Contains(stdout.String(), "style=colony") || !strings.Contains(stdout.String(), "legs=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLanderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lander"},
		{"gen", "mesh", "lander", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lander", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "lander", "-width", "0", "-o", outPath},
		{"gen", "mesh", "lander", "-width", "50", "-o", outPath},
		{"gen", "mesh", "lander", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "lander", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "lander", "-legs", "2", "-o", outPath},
		{"gen", "mesh", "lander", "-legs", "9", "-o", outPath},
		{"gen", "mesh", "lander", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "lander", "-segments", "80", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
