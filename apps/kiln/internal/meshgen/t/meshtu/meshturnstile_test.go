package meshtu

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

func TestMeshTurnstileAllPresetsAndValidity(t *testing.T) {
	presets := []string{
		mtrnstPresetSubway,
		mtrnstPresetSpeedgate,
		mtrnstPresetFullheight,
		mtrnstPresetVintage,
		mtrnstPresetStadium,
		mtrnstPresetCyber,
	}

	for _, preset := range presets {
		for _, open := range []bool{false, true} {
			opts := mtrnstOptions{
				Preset: preset,
				Scale:  1.0,
				Lanes:  2,
				Open:   open,
				Lit:    true,
				Seed:   42,
			}
			built, rep, err := mtrnstBuildScene(opts)
			if err != nil {
				t.Fatalf("preset=%s open=%t: build error: %v", preset, open, err)
			}
			if rep.Preset != preset || rep.Lanes != 2 || rep.Open != open || !rep.Lit {
				t.Fatalf("preset=%s open=%t: unexpected report metadata: %+v", preset, open, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset=%s open=%t: expected populated multi-material mesh, got verts=%d tris=%d submeshes=%d",
					preset, open, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset=%s open=%t: not grounded at Y=0: boundsMin=%v", preset, open, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("preset=%s open=%t: degenerate bounds: min=%v max=%v", preset, open, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate all mesh attributes and indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset=%s: mismatched mesh arrays pos=%d norm=%d uv=%d",
							preset, len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset=%s: invalid index count %d", preset, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset=%s: non-finite vertex position %v", preset, pos)
						}
					}
					for _, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset=%s: non-unit normal %v (len=%f)", preset, nrm, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset=%s: out-of-range index %d >= %d", preset, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshTurnstileFlagsAndScaling(t *testing.T) {
	// Verify lanes increases width and triangle count.
	_, rep1, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetSubway, Scale: 1.0, Lanes: 1, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("1 lane: %v", err)
	}
	_, rep4, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetSubway, Scale: 1.0, Lanes: 4, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("4 lanes: %v", err)
	}
	if rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected 4 lanes (%d tris) > 1 lane (%d tris)", rep4.Triangles, rep1.Triangles)
	}
	if (rep4.BoundsMax[0] - rep4.BoundsMin[0]) <= (rep1.BoundsMax[0] - rep1.BoundsMin[0]) {
		t.Fatalf("expected 4 lanes wider than 1 lane")
	}

	// Verify scale scales bounds linearly while remaining grounded at Y=0.
	_, rep2x, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetSpeedgate, Scale: 2.0, Lanes: 1, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("2x scale: %v", err)
	}
	_, rep1x, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetSpeedgate, Scale: 1.0, Lanes: 1, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("1x scale: %v", err)
	}
	if math.Abs(rep2x.BoundsMax[1]-2.0*rep1x.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x height (%.4f vs %.4f)", rep2x.BoundsMax[1], 2.0*rep1x.BoundsMax[1])
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-4 {
		t.Fatalf("2x scale not grounded: %v", rep2x.BoundsMin)
	}

	// Verify -lit=false removes emissive intensity while -lit=true sets emissive > 0.
	builtLit, _, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetCyber, Scale: 1.0, Lanes: 1, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("cyber lit: %v", err)
	}
	builtUnlit, _, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetCyber, Scale: 1.0, Lanes: 1, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("cyber unlit: %v", err)
	}
	hasEmissive := func(parts []struct {
		emX, emY, emZ float32
	}) bool {
		for _, p := range parts {
			if p.emX > 0 || p.emY > 0 || p.emZ > 0 {
				return true
			}
		}
		return false
	}
	var litEms, unlitEms []struct{ emX, emY, emZ float32 }
	for _, p := range builtLit.Drawables[0].Parts {
		litEms = append(litEms, struct{ emX, emY, emZ float32 }{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		unlitEms = append(unlitEms, struct{ emX, emY, emZ float32 }{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z})
	}
	if !hasEmissive(litEms) {
		t.Fatalf("expected emissive material when -lit=true")
	}
	if hasEmissive(unlitEms) {
		t.Fatalf("expected zero emissive when -lit=false")
	}

	// Verify all explicit finishes build cleanly.
	for _, fin := range []string{mtrnstFinishSteel, mtrnstFinishDark, mtrnstFinishBrass, mtrnstFinishYellow, mtrnstFinishCyber} {
		_, rep, err := mtrnstBuildScene(mtrnstOptions{Preset: mtrnstPresetSubway, Scale: 1.0, Lanes: 1, Finish: fin, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("finish=%s: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("expected finish=%s, got %s", fin, rep.Finish)
		}
	}
}

func TestMeshTurnstileDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrnstOptions{
		Preset: mtrnstPresetFullheight,
		Scale:  1.15,
		Lanes:  2,
		Open:   false,
		Lit:    true,
		Finish: mtrnstFinishDark,
		Seed:   99,
	}
	if _, err := mtrnstWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrnstWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical options")
	}
}

func TestMeshTurnstileCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSpeedgate := filepath.Join(dir, "speedgate.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "turnstile",
		"-preset", "speedgate",
		"-lanes", "3",
		"-scale", "1.1",
		"-open=true",
		"-lit=true",
		"-finish", "dark",
		"-seed", "7",
		"-json",
		"-out", outSpeedgate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshturnstile speedgate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrnstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSpeedgate ||
		doc.Preset != "speedgate" || doc.Finish != "dark" || doc.Lanes != 3 ||
		!doc.Open || !doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("turnstile not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSpeedgate)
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

	// Plain text run for subway preset.
	outSubway := filepath.Join(dir, "subway.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "turnstile",
		"-preset", "subway",
		"-lanes", "2",
		"-out", outSubway,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshturnstile subway exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSubway) || !strings.Contains(stdout.String(), "preset=subway") || !strings.Contains(stdout.String(), "lanes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTurnstileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "turnstile"},
		{"gen", "mesh", "turnstile", "extra.glb", "-out", outPath},
		{"gen", "mesh", "turnstile", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "turnstile", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "turnstile", "-scale", "12", "-out", outPath},
		{"gen", "mesh", "turnstile", "-lanes", "0", "-out", outPath},
		{"gen", "mesh", "turnstile", "-lanes", "5", "-out", outPath},
		{"gen", "mesh", "turnstile", "-finish", "gold", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
