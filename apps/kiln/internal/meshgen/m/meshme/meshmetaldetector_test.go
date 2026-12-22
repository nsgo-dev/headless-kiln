package meshme

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshMetalDetectorPresetsAndValidity(t *testing.T) {
	presets := []string{"arch", "bodyscanner", "handheld", "minesweeper", "checkpoint", "scifi"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mmtdBuild(mmtdOptions{
				Preset: preset,
				Scale:  1.0,
				Alarm:  false,
				Tray:   true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmtdBuild(%s) error: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset mismatch: got %q want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("expected substantial multi-material mesh for %s, got verts=%d tris=%d submeshes=%d",
					preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s height too small: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %v", preset, p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal at %d: %v (len=%v)", preset, p.Material.Name, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			if preset == "bodyscanner" || preset == "scifi" {
				hasGlass := false
				for _, d := range built.Drawables {
					for _, p := range d.Parts {
						if p.Material.Name == "metaldetector_glass" && p.Material.AlphaMode == render3d.AlphaBlend {
							hasGlass = true
						}
					}
				}
				if !hasGlass {
					t.Fatalf("%s expected translucent glass material with AlphaBlend", preset)
				}
			}
		})
	}
}

func TestMeshMetalDetectorFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options produce byte-identical GLB files.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mmtdOptions{
		Preset: "checkpoint",
		Scale:  1.0,
		Alarm:  true,
		Tray:   true,
		Lit:    true,
		Finish: "black",
		Seed:   77,
	}
	if _, err := mmtdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmtdWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Scale check.
	_, rep1, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 1.0, Tray: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 2.0, Tray: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected height to double with -scale 2: h1=%v h2=%v", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Tray toggle check across all presets.
	for _, preset := range []string{"arch", "bodyscanner", "handheld", "minesweeper", "checkpoint", "scifi"} {
		_, repWith, err := mmtdBuild(mmtdOptions{Preset: preset, Scale: 1.0, Tray: true, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s tray=true: %v", preset, err)
		}
		_, repWithout, err := mmtdBuild(mmtdOptions{Preset: preset, Scale: 1.0, Tray: false, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s tray=false: %v", preset, err)
		}
		if repWith.Triangles <= repWithout.Triangles {
			t.Fatalf("%s expected more triangles with -tray=true (%d) than -tray=false (%d)",
				preset, repWith.Triangles, repWithout.Triangles)
		}
	}

	// Alarm & Lit material checks.
	builtClear, _, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 1.0, Alarm: false, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("clear arch: %v", err)
	}
	builtAlarm, _, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 1.0, Alarm: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("alarm arch: %v", err)
	}
	builtUnlit, _, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 1.0, Alarm: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit arch: %v", err)
	}

	var clearR, clearG, clearEmitG float32
	for _, p := range builtClear.Drawables[0].Parts {
		if p.Material.Name == "metaldetector_led_status" {
			clearR = p.Material.BaseColor.X
			clearG = p.Material.BaseColor.Y
			clearEmitG = p.Material.Emissive.Y
		}
	}
	var alarmR, alarmG, alarmEmitR float32
	for _, p := range builtAlarm.Drawables[0].Parts {
		if p.Material.Name == "metaldetector_led_status" {
			alarmR = p.Material.BaseColor.X
			alarmG = p.Material.BaseColor.Y
			alarmEmitR = p.Material.Emissive.X
		}
	}
	var unlitEmitR, unlitEmitG float32
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Name == "metaldetector_led_status" {
			unlitEmitR = p.Material.Emissive.X
			unlitEmitG = p.Material.Emissive.Y
		}
	}
	if clearG <= clearR || clearEmitG <= 0.5 {
		t.Fatalf("expected green glowing LED when alarm=false lit=true, got r=%v g=%v emitG=%v", clearR, clearG, clearEmitG)
	}
	if alarmR <= alarmG || alarmEmitR <= 0.5 {
		t.Fatalf("expected red glowing LED when alarm=true lit=true, got r=%v g=%v emitR=%v", alarmR, alarmG, alarmEmitR)
	}
	if unlitEmitR != 0 || unlitEmitG != 0 {
		t.Fatalf("expected zero emissive when lit=false, got (%v, %v)", unlitEmitR, unlitEmitG)
	}

	// All finish overrides work cleanly.
	for _, finish := range []string{"gray", "black", "white", "olive", "scifi"} {
		_, rep, err := mmtdBuild(mmtdOptions{Preset: "arch", Scale: 1.0, Finish: finish, Tray: true, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("expected finish %q, got %q", finish, rep.Finish)
		}
	}
}

func TestMeshMetalDetectorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArch := filepath.Join(dir, "arch.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "metaldetector",
		"-preset", "arch",
		"-scale", "1.1",
		"-alarm",
		"-tray=true",
		"-lit=true",
		"-finish", "gray",
		"-seed", "9",
		"-json",
		"-out", outArch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmetaldetector arch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmtdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArch ||
		doc.Preset != "arch" || doc.Finish != "gray" || !doc.Alarm || !doc.Tray || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outArch)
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

	// Plain text run for bodyscanner preset.
	outScan := filepath.Join(dir, "bodyscanner.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "metaldetector",
		"-preset", "bodyscanner",
		"-finish", "white",
		"-tray=false",
		"-out", outScan,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmetaldetector bodyscanner exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScan) || !strings.Contains(stdout.String(), "preset=bodyscanner") || !strings.Contains(stdout.String(), "tray=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMetalDetectorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "metaldetector"},
		{"gen", "mesh", "metaldetector", "extra.glb", "-out", outPath},
		{"gen", "mesh", "metaldetector", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "metaldetector", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "metaldetector", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "metaldetector", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
