package meshsh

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

func TestMeshShojiAllPresetsValidAndGrounded(t *testing.T) {
	presets := []string{
		mshjPresetSliding,
		mshjPresetFolding,
		mshjPresetYukimi,
		mshjPresetMoon,
		mshjPresetFusuma,
		mshjPresetTorn,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mshjOptions{
				Preset: preset,
				Scale:  1.0,
				Panels: 4,
				Open:   0.35,
				Lit:    true,
				Finish: mshjFinishCedar,
				Seed:   42,
			}
			built, rep, err := mshjBuild(opts)
			if err != nil {
				t.Fatalf("mshjBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			expectedMats := 4
			if preset == mshjPresetYukimi {
				expectedMats = 5
			}
			if rep.Submeshes != expectedMats {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", preset, expectedMats, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected mesh grounded on y=0, got boundsMin.y=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s: expected reasonable height > 1.5m, got %v", preset, rep.BoundsMax[1])
			}

			// Validate every mesh part: finite positions, unit normals, valid triangle indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid counts pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute count mismatch", preset, p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite vertex %d: %+v", preset, p.Material.Name, i, pos)
						}
						n := m.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %d len=%v", preset, p.Material.Name, i, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s: index %d out of range %d", preset, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshShojiFinishesLitScaleAndPanels(t *testing.T) {
	finishes := []string{
		mshjFinishCedar,
		mshjFinishDarkwood,
		mshjFinishLacquer,
		mshjFinishBamboo,
		mshjFinishAged,
	}
	for _, finish := range finishes {
		built, rep, err := mshjBuild(mshjOptions{
			Preset: mshjPresetSliding,
			Scale:  1.5,
			Panels: 2,
			Open:   0.5,
			Lit:    false,
			Finish: finish,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.BoundsMax[1] < 2.8 {
			t.Fatalf("finish %s with scale 1.5: expected height >= 2.8, got %v", finish, rep.BoundsMax[1])
		}
		if len(built.Drawables[0].Parts) != 4 {
			t.Fatalf("finish %s: expected 4 parts, got %d", finish, len(built.Drawables[0].Parts))
		}
	}

	// Verify -lit adds warm emissive to shoji_paper.
	unlit, _, err := mshjBuild(mshjOptions{
		Preset: mshjPresetSliding,
		Scale:  1.0,
		Panels: 2,
		Open:   0.0,
		Lit:    false,
		Finish: mshjFinishCedar,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	lit, _, err := mshjBuild(mshjOptions{
		Preset: mshjPresetSliding,
		Scale:  1.0,
		Panels: 2,
		Open:   0.0,
		Lit:    true,
		Finish: mshjFinishCedar,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	var unlitEm, litEm float32
	for _, p := range unlit.Drawables[0].Parts {
		if p.Material.Name == "shoji_paper" {
			unlitEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range lit.Drawables[0].Parts {
		if p.Material.Name == "shoji_paper" {
			litEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if unlitEm != 0 || litEm <= 0 {
		t.Fatalf("expected unlit emissive 0 and lit emissive > 0, got unlit=%v lit=%v", unlitEm, litEm)
	}

	// Verify -panels count scales vertex count cleanly.
	_, rep2, err := mshjBuild(mshjOptions{Preset: mshjPresetFolding, Scale: 1, Panels: 2, Open: 0.4, Finish: mshjFinishBamboo, Seed: 3})
	if err != nil {
		t.Fatalf("folding 2 panels: %v", err)
	}
	_, rep6, err := mshjBuild(mshjOptions{Preset: mshjPresetFolding, Scale: 1, Panels: 6, Open: 0.4, Finish: mshjFinishBamboo, Seed: 3})
	if err != nil {
		t.Fatalf("folding 6 panels: %v", err)
	}
	if rep6.Triangles <= rep2.Triangles {
		t.Fatalf("expected 6 panels to have more triangles than 2 panels (%d <= %d)", rep6.Triangles, rep2.Triangles)
	}
}

func TestMeshShojiDeterministicGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "torn_a.glb")
	outB := filepath.Join(dir, "torn_b.glb")

	opts := mshjOptions{
		Preset: mshjPresetTorn,
		Scale:  1.0,
		Panels: 4,
		Open:   0.3,
		Lit:    true,
		Finish: mshjFinishAged,
		Seed:   99,
	}
	if _, err := mshjWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mshjWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output for identical options")
	}
}

func TestMeshShojiCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outYukimi := filepath.Join(dir, "yukimi.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shoji",
		"-preset", "yukimi",
		"-finish", "darkwood",
		"-panels", "4",
		"-open", "0.6",
		"-scale", "1.1",
		"-lit",
		"-seed", "12",
		"-json",
		"-out", outYukimi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshoji yukimi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshjResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outYukimi ||
		doc.Preset != "yukimi" || doc.Finish != "darkwood" || doc.Panels != 4 ||
		!doc.Lit || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outYukimi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in yukimi GLB, got %d", len(g.Materials))
	}

	// Plain text run for moon window preset.
	outMoon := filepath.Join(dir, "moon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shoji",
		"-preset", "moon",
		"-finish", "bamboo",
		"-panels", "4",
		"-open", "0.5",
		"-out", outMoon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshoji moon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMoon) || !strings.Contains(stdout.String(), "preset=moon") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShojiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shoji"},
		{"gen", "mesh", "shoji", "extra.glb", "-out", outPath},
		{"gen", "mesh", "shoji", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "shoji", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "shoji", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "shoji", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "shoji", "-panels", "1", "-out", outPath},
		{"gen", "mesh", "shoji", "-panels", "7", "-out", outPath},
		{"gen", "mesh", "shoji", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "shoji", "-open", "1.1", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
