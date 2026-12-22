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

func TestMeshPopcornAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"cart", "cinema", "tabletop", "cottoncandy", "fairground", "buckets"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "popcorn",
				"-preset", preset,
				"-scale", "1.0",
				"-lit=true",
				"-buckets", "2",
				"-color", "red",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshpopcorn %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mpcrPopResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json (%s): %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc (%s): %+v", preset, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected non-empty multi-material mesh (%s): verts=%d tris=%d submeshes=%d", preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 (%s), got %v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.1 {
				t.Fatalf("expected positive height (%s), got %v", preset, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb (%s): %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed (%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch (%s): glb=%d report=%d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPopcornMeshValidityAndFlags(t *testing.T) {
	// Verify mesh validity (finite vertices/normals, valid indices, unit normals).
	built, rep, err := mpcrBuildScene(mpcrOptions{
		Preset:  "cart",
		Scale:   1.5,
		Lit:     true,
		Buckets: 3,
		Color:   "gold",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("mpcrBuildScene failed: %v", err)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
		t.Fatalf("unexpected drawables/parts count")
	}
	for _, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("invalid mesh counts in material %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("attribute length mismatch in material %s", part.Material.Name)
		}
		for i, p := range m.Positions {
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
				math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
				t.Fatalf("non-finite position at %d in %s: %+v", i, part.Material.Name, p)
			}
		}
		for i, n := range m.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("non-unit normal at %d in %s: %+v (len=%v)", i, part.Material.Name, n, l)
			}
		}
		for _, idx := range m.Indices {
			if int(idx) >= len(m.Positions) {
				t.Fatalf("out-of-range index %d >= %d in %s", idx, len(m.Positions), part.Material.Name)
			}
		}
	}

	// Verify -buckets increases geometry.
	_, rep0, err := mpcrBuildScene(mpcrOptions{Preset: "cart", Scale: 1, Lit: true, Buckets: 0, Color: "red", Seed: 1})
	if err != nil {
		t.Fatalf("buckets=0: %v", err)
	}
	_, rep5, err := mpcrBuildScene(mpcrOptions{Preset: "cart", Scale: 1, Lit: true, Buckets: 5, Color: "red", Seed: 1})
	if err != nil {
		t.Fatalf("buckets=5: %v", err)
	}
	if rep5.Vertices <= rep0.Vertices {
		t.Fatalf("expected buckets=5 (%d verts) > buckets=0 (%d verts)", rep5.Vertices, rep0.Vertices)
	}

	// Verify -lit=false omits lamp submesh on cart.
	_, repUnlit, err := mpcrBuildScene(mpcrOptions{Preset: "cart", Scale: 1, Lit: false, Buckets: 2, Color: "black", Seed: 1})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	for _, name := range repUnlit.Materials {
		if name == "lamp" {
			t.Fatalf("expected no lamp material when lit=false, got %v", repUnlit.Materials)
		}
	}

	// Verify all color themes build cleanly.
	for _, c := range []string{"red", "black", "gold", "pink", "blue"} {
		if _, _, err := mpcrBuildScene(mpcrOptions{Preset: "cottoncandy", Scale: 1, Lit: true, Buckets: 2, Color: c, Seed: 3}); err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
	}
}

func TestMeshPopcornDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mpcrOptions{Preset: "fairground", Scale: 1.0, Lit: true, Buckets: 3, Color: "red", Seed: 99}
	if _, err := mpcrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpcrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mpcrWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}
}

func TestMeshPopcornCLIPlainAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "popcorn",
		"-preset", "cinema",
		"-color", "black",
		"-buckets", "3",
		"-lit=false",
		"-scale", "1.2",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpopcorn plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset=cinema") || !strings.Contains(stdout.String(), "color=black") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"gen", "mesh", "popcorn"},
		{"gen", "mesh", "popcorn", "extra.glb", "-out", outPath},
		{"gen", "mesh", "popcorn", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "popcorn", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "popcorn", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "popcorn", "-buckets", "-1", "-out", outPath},
		{"gen", "mesh", "popcorn", "-buckets", "6", "-out", outPath},
		{"gen", "mesh", "popcorn", "-color", "purple", "-out", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
