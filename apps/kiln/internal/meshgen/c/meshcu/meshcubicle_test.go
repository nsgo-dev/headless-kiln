package meshcu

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

func TestMeshCubiclePresetsAndMeshValidity(t *testing.T) {
	presets := []string{"standard", "quad", "retro", "modern", "callcenter", "security"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mcblBuild(mcblOptions{
				Preset:   preset,
				Scale:    1.0,
				Chair:    true,
				Monitors: 2,
				Lit:      true,
				Color:    "gray",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcblBuild(%s) failed: %v", preset, err)
			}
			if built == nil || len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %+v", built)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("expected multi-material mesh (>=6 submeshes) for %s, got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected realistic cubicle height > 1.0m for %s, got %v", preset, rep.BoundsMax)
			}

			// Verify every vertex position/normal/UV is finite and every triangle index is in range.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				nVerts := len(m.Positions)
				if nVerts == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d invalid counts: verts=%d indices=%d", preset, pi, nVerts, len(m.Indices))
				}
				if len(m.Normals) != nVerts || len(m.UVs) != nVerts {
					t.Fatalf("preset %s part %d attribute length mismatch: pos=%d norm=%d uv=%d", preset, pi, nVerts, len(m.Normals), len(m.UVs))
				}
				for vi, p := range m.Positions {
					if !mcblIsFinite(float64(p.X)) || !mcblIsFinite(float64(p.Y)) || !mcblIsFinite(float64(p.Z)) {
						t.Fatalf("preset %s part %d vert %d non-finite pos: %v", preset, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("preset %s part %d vert %d non-unit normal: %v (len=%v)", preset, pi, vi, n, nLen)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("preset %s part %d index[%d]=%d out of bounds (%d)", preset, pi, ii, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshCubicleFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options produce byte-identical GLBs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcblOptions{
		Preset:   "standard",
		Scale:    1.0,
		Chair:    true,
		Monitors: 2,
		Lit:      true,
		Color:    "blue",
		Seed:     42,
	}
	if _, err := mcblWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcblWriteGLB(outB, opts); err != nil {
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

	// Chair flag toggles chair geometry.
	_, withChair, err := mcblBuild(mcblOptions{Preset: "standard", Scale: 1.0, Chair: true, Monitors: 2, Lit: true, Color: "gray", Seed: 1})
	if err != nil {
		t.Fatalf("with chair: %v", err)
	}
	_, noChair, err := mcblBuild(mcblOptions{Preset: "standard", Scale: 1.0, Chair: false, Monitors: 2, Lit: true, Color: "gray", Seed: 1})
	if err != nil {
		t.Fatalf("without chair: %v", err)
	}
	if withChair.Triangles <= noChair.Triangles {
		t.Fatalf("expected -chair=true (%d tris) > -chair=false (%d tris)", withChair.Triangles, noChair.Triangles)
	}

	// Monitors count increases triangle count from 1 -> 2 -> 3.
	var prevTris int
	for m := 1; m <= 3; m++ {
		_, rep, err := mcblBuild(mcblOptions{Preset: "standard", Scale: 1.0, Chair: false, Monitors: m, Lit: true, Color: "gray", Seed: 1})
		if err != nil {
			t.Fatalf("monitors=%d: %v", m, err)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected monitors=%d tris (%d) > prev (%d)", m, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}

	// Scale multiplies bounds proportionally while keeping BoundsMin.Y == 0.
	_, scaled, err := mcblBuild(mcblOptions{Preset: "modern", Scale: 1.5, Chair: true, Monitors: 1, Lit: true, Color: "green", Seed: 3})
	if err != nil {
		t.Fatalf("scaled modern: %v", err)
	}
	_, unscaled, err := mcblBuild(mcblOptions{Preset: "modern", Scale: 1.0, Chair: true, Monitors: 1, Lit: true, Color: "green", Seed: 3})
	if err != nil {
		t.Fatalf("unscaled modern: %v", err)
	}
	if math.Abs(scaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded scaled boundsMin.Y=0, got %v", scaled.BoundsMin)
	}
	if math.Abs(scaled.BoundsMax[1]-unscaled.BoundsMax[1]*1.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", unscaled.BoundsMax[1]*1.5, scaled.BoundsMax[1])
	}

	// Lit flag toggles screen emissive factor.
	builtLit, _, err := mcblBuild(mcblOptions{Preset: "security", Scale: 1.0, Chair: true, Monitors: 2, Lit: true, Color: "charcoal", Seed: 1})
	if err != nil {
		t.Fatalf("lit security: %v", err)
	}
	builtDark, _, err := mcblBuild(mcblOptions{Preset: "security", Scale: 1.0, Chair: true, Monitors: 2, Lit: false, Color: "charcoal", Seed: 1})
	if err != nil {
		t.Fatalf("unlit security: %v", err)
	}
	var litEm, darkEm float32
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "cubicle_screen" {
			litEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "cubicle_screen" {
			darkEm = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEm <= 0 || darkEm != 0 {
		t.Fatalf("expected litEm > 0 and darkEm == 0, got litEm=%v darkEm=%v", litEm, darkEm)
	}

	// All 5 color themes produce distinct fabric material base colors.
	seenColors := map[[3]float32]string{}
	for _, col := range []string{"gray", "blue", "beige", "charcoal", "green"} {
		b, _, err := mcblBuild(mcblOptions{Preset: "standard", Scale: 1.0, Chair: false, Monitors: 1, Lit: false, Color: col, Seed: 1})
		if err != nil {
			t.Fatalf("color=%s: %v", col, err)
		}
		for _, p := range b.Drawables[0].Parts {
			if p.Material.Name == "cubicle_fabric" {
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenColors[key]; dup {
					t.Fatalf("color %s duplicated fabric RGB of %s", col, prev)
				}
				seenColors[key] = col
			}
		}
	}
	if len(seenColors) != 5 {
		t.Fatalf("expected 5 distinct fabric colors, got %d", len(seenColors))
	}
}

func TestMeshCubicleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outQuad := filepath.Join(dir, "quad.glb")

	// JSON run for quad cubicle cluster.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cubicle",
		"-preset", "quad",
		"-scale", "1.1",
		"-chair=true",
		"-monitors", "3",
		"-lit=true",
		"-color", "blue",
		"-seed", "9",
		"-json",
		"-out", outQuad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcubicle quad exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outQuad ||
		doc.Preset != "quad" || doc.Color != "blue" || !doc.Chair || doc.Monitors != 3 || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outQuad)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >=6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for retro 1990s cubicle.
	outRetro := filepath.Join(dir, "retro.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cubicle",
		"-preset", "retro",
		"-color", "beige",
		"-monitors", "1",
		"-out", outRetro,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcubicle retro exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRetro) ||
		!strings.Contains(stdout.String(), "preset=retro") ||
		!strings.Contains(stdout.String(), "color=beige") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCubicleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cubicle"},
		{"gen", "mesh", "cubicle", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cubicle", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "cubicle", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "cubicle", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "cubicle", "-monitors", "0", "-out", outPath},
		{"gen", "mesh", "cubicle", "-monitors", "4", "-out", outPath},
		{"gen", "mesh", "cubicle", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
