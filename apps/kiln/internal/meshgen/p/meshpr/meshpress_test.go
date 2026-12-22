package meshpr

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

func TestMeshPressAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"hydraulic", "shop", "printing", "wine", "stamping", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mhydBuild(mhydOptions{
				Preset:    preset,
				Scale:     1.0,
				Stroke:    0.35,
				Workpiece: true,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mhydBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded at y=0, got boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s: expected positive height, got boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s: empty part %s", preset, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s: attribute count mismatch in %s", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s: invalid index count %d in %s", preset, len(p.Mesh.Indices), p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s: non-finite vertex %d in %s: %v", preset, i, p.Material.Name, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s: non-unit normal %d in %s: %v (len=%v)", preset, i, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s: index %d out of range [0, %d) in %s", preset, idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshPressDeterminismAndParameters(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhydOptions{
		Preset:    "hydraulic",
		Scale:     1.25,
		Stroke:    0.5,
		Workpiece: true,
		Color:     "red",
		Seed:      99,
	}
	if _, err := mhydWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhydWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}

	// Verify -workpiece toggle changes geometry and submesh count.
	_, repWith, err := mhydBuild(mhydOptions{Preset: "shop", Scale: 1.0, Stroke: 0.2, Workpiece: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with workpiece: %v", err)
	}
	_, repWithout, err := mhydBuild(mhydOptions{Preset: "shop", Scale: 1.0, Stroke: 0.2, Workpiece: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without workpiece: %v", err)
	}
	if repWithout.Submeshes >= repWith.Submeshes || repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("expected workpiece=false to reduce submeshes/tris: with=%+v without=%+v", repWith, repWithout)
	}

	// Verify -scale doubles bounding box height while staying grounded on y=0.
	_, rep1, err := mhydBuild(mhydOptions{Preset: "wine", Scale: 1.0, Stroke: 0.25, Workpiece: true, Seed: 3})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mhydBuild(mhydOptions{Preset: "wine", Scale: 2.0, Stroke: 0.25, Workpiece: true, Seed: 3})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded at y=0, got %v", rep2.BoundsMin)
	}
	if math.Abs(rep2.BoundsMax[1]-2*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected height to double with scale=2: h1=%v h2=%v", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Verify -stroke moves the ram (different GLB output).
	outS0 := filepath.Join(dir, "s0.glb")
	outS1 := filepath.Join(dir, "s1.glb")
	if _, err := mhydWriteGLB(outS0, mhydOptions{Preset: "stamping", Scale: 1.0, Stroke: 0.0, Workpiece: true, Seed: 5}); err != nil {
		t.Fatalf("write s0: %v", err)
	}
	if _, err := mhydWriteGLB(outS1, mhydOptions{Preset: "stamping", Scale: 1.0, Stroke: 1.0, Workpiece: true, Seed: 5}); err != nil {
		t.Fatalf("write s1: %v", err)
	}
	s0Bytes, _ := os.ReadFile(outS0)
	s1Bytes, _ := os.ReadFile(outS1)
	if bytes.Equal(s0Bytes, s1Bytes) {
		t.Fatalf("expected stroke=0.0 and stroke=1.0 to produce different geometry")
	}
}

func TestMeshPressCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHydraulic := filepath.Join(dir, "hydraulic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "press",
		"-preset", "hydraulic",
		"-scale", "1.1",
		"-stroke", "0.45",
		"-workpiece",
		"-color", "yellow",
		"-seed", "7",
		"-json",
		"-out", outHydraulic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpress hydraulic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhydPressResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHydraulic ||
		doc.Preset != "hydraulic" || doc.Color != "yellow" || !doc.Workpiece ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHydraulic)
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

	// Plain-text CLI runs for remaining presets and color themes.
	cases := []struct {
		preset string
		color  string
	}{
		{"shop", "red"},
		{"printing", "wood"},
		{"wine", "wood"},
		{"stamping", "gray"},
		{"scifi", "scifi"},
	}
	for _, tc := range cases {
		out := filepath.Join(dir, tc.preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "press",
			"-preset", tc.preset,
			"-color", tc.color,
			"-workpiece=false",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshpress %s exit %d, stderr=%s", tc.preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset="+tc.preset) {
			t.Fatalf("unexpected plain stdout for %s: %q", tc.preset, stdout.String())
		}
		glbData, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		if _, err := gltf.Load(glbData, nil); err != nil {
			t.Fatalf("gltf.Load(%s): %v", tc.preset, err)
		}
	}
}

func TestMeshPressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "press"},
		{"gen", "mesh", "press", "extra.glb", "-out", outPath},
		{"gen", "mesh", "press", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "press", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "press", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "press", "-stroke", "-0.1", "-out", outPath},
		{"gen", "mesh", "press", "-stroke", "1.2", "-out", outPath},
		{"gen", "mesh", "press", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
