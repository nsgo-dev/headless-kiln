package meshso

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

func TestMeshSoccerAllPresets(t *testing.T) {
	presets := []string{"regulation", "futsal", "street", "training", "dugout", "beach"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "soccer",
				"-preset", preset,
				"-balls", "2",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshsoccer preset=%s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mscrSoccerResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d", preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if doc.BoundsMin[1] < -1e-4 || doc.BoundsMin[1] > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.GoalHeight {
				t.Fatalf("preset %s boundsMax Y (%v) should exceed goalHeight (%v)", preset, doc.BoundsMax[1], doc.GoalHeight)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: glb materials=%d, report submeshes=%d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSoccerFlagsAndMeshValidity(t *testing.T) {
	// Verify net=false reduces triangles compared to net=true.
	builtNet, repNet, err := mscrBuild(mscrOptions{
		Preset: "regulation",
		Net:    true,
		Balls:  3,
		Flags:  true,
		Cones:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mscrBuild with net failed: %v", err)
	}
	_, repNoNet, err := mscrBuild(mscrOptions{
		Preset: "regulation",
		Net:    false,
		Balls:  3,
		Flags:  true,
		Cones:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mscrBuild without net failed: %v", err)
	}
	if repNoNet.Triangles >= repNet.Triangles {
		t.Fatalf("expected net=false tris (%d) < net=true tris (%d)", repNoNet.Triangles, repNet.Triangles)
	}

	// Verify all vertex positions/normals/UVs are finite, normals are unit length, and indices are in range.
	for _, dr := range builtNet.Drawables {
		for _, p := range dr.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("part %s mismatched attribute lengths: pos=%d norm=%d uv=%d", p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("part %s normal %d not unit length: len=%v n=%v", p.Material.Name, i, l, n)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("part %s index %d out of bounds (%d >= %d)", p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}

	// Verify custom dimension overrides and plain-text CLI output.
	dir := t.TempDir()
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "soccer",
		"-preset", "futsal",
		"-width", "4.0",
		"-goal-height", "2.2",
		"-depth", "1.4",
		"-net=true",
		"-balls", "4",
		"-flags",
		"-cones",
		"-seed", "99",
		"-out", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsoccer custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCustom) || !strings.Contains(stdout.String(), "preset=futsal") || !strings.Contains(stdout.String(), "balls=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSoccerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "soccer",
			"-preset", "dugout",
			"-balls", "3",
			"-cones",
			"-seed", "12345",
			"-out", out,
		}
	}
	var out1, err1, out2, err2 bytes.Buffer
	if code := Run(argsFor(outA), nil, &out1, &err1); code != ExitOK {
		t.Fatalf("first run failed: %d stderr=%s", code, err1.String())
	}
	if code := Run(argsFor(outB), nil, &out2, &err2); code != ExitOK {
		t.Fatalf("second run failed: %d stderr=%s", code, err2.String())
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshSoccerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "soccer"},
		{"gen", "mesh", "soccer", "extra.glb", "-out", outPath},
		{"gen", "mesh", "soccer", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "soccer", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "soccer", "-goal-height", "-0.5", "-out", outPath},
		{"gen", "mesh", "soccer", "-depth", "-2", "-out", outPath},
		{"gen", "mesh", "soccer", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "soccer", "-balls", "13", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
