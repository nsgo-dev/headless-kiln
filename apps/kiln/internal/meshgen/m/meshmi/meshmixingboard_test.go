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

func TestMeshMixingBoardAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"studio", "live", "broadcast", "compact", "lighting", "vintage"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mmxbBuild(mmxbOptions{
				preset: preset,
				scale:  1.0,
				lit:    true,
				stand:  true,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mmxbBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected lit %s preset to have emissive materials", preset)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s not grounded at y=0: minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.15 {
				t.Fatalf("preset %s unexpectedly flat: maxY=%v", preset, rep.BoundsMax[1])
			}

			// Validate every submesh's positions, normals, UVs, and triangle indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in %s/%s: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in %s/%s", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position %d in %s/%s: %v", i, preset, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("non-unit normal %d in %s/%s: %v (len=%v)", i, preset, part.Material.Name, n, l)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("out-of-range index %d (%d >= %d) in %s/%s", i, idx, len(m.Positions), preset, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshMixingBoardFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options produce byte-identical GLB outputs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsA := []string{"gen", "mesh", "mixingboard", "-preset", "studio", "-channels", "16", "-finish", "cyber", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "mixingboard", "-preset", "studio", "-channels", "16", "-finish", "cyber", "-seed", "99", "-out", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderr.String())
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
		t.Fatalf("meshmixingboard is not deterministic: %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// -lit=false disables emissive materials while keeping geometry grounded.
	_, repUnlit, err := mmxbBuild(mmxbOptions{preset: "live", scale: 1.0, lit: false, stand: true, seed: 5})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}

	// -stand=false reduces overall height and stays grounded at y=0.
	_, repStand, err := mmxbBuild(mmxbOptions{preset: "studio", scale: 1.0, lit: true, stand: true, seed: 5})
	if err != nil {
		t.Fatalf("stand build: %v", err)
	}
	_, repNoStand, err := mmxbBuild(mmxbOptions{preset: "studio", scale: 1.0, lit: true, stand: false, seed: 5})
	if err != nil {
		t.Fatalf("no-stand build: %v", err)
	}
	if math.Abs(repNoStand.BoundsMin[1]) > 1e-5 {
		t.Fatalf("no-stand not grounded: minY=%v", repNoStand.BoundsMin[1])
	}
	if repNoStand.BoundsMax[1] >= repStand.BoundsMax[1]-0.3 {
		t.Fatalf("expected -stand=false to be shorter: stand=%v nostand=%v", repStand.BoundsMax[1], repNoStand.BoundsMax[1])
	}

	// -scale multiplies bounding box uniformly.
	_, repDouble, err := mmxbBuild(mmxbOptions{preset: "compact", scale: 2.0, lit: true, stand: false, seed: 5})
	if err != nil {
		t.Fatalf("scale=2 build: %v", err)
	}
	_, repUnit, err := mmxbBuild(mmxbOptions{preset: "compact", scale: 1.0, lit: true, stand: false, seed: 5})
	if err != nil {
		t.Fatalf("scale=1 build: %v", err)
	}
	if math.Abs(repDouble.BoundsMax[1]-2.0*repUnit.BoundsMax[1]) > 1e-4 {
		t.Fatalf("scale did not double height: unit=%v double=%v", repUnit.BoundsMax[1], repDouble.BoundsMax[1])
	}

	// -channels scales console width and vertex count.
	_, repCh8, err := mmxbBuild(mmxbOptions{preset: "studio", scale: 1.0, channels: 8, lit: true, stand: true, seed: 1})
	if err != nil {
		t.Fatalf("channels=8: %v", err)
	}
	_, repCh24, err := mmxbBuild(mmxbOptions{preset: "studio", scale: 1.0, channels: 24, lit: true, stand: true, seed: 1})
	if err != nil {
		t.Fatalf("channels=24: %v", err)
	}
	if repCh24.Vertices <= repCh8.Vertices || repCh24.BoundsMax[0] <= repCh8.BoundsMax[0] {
		t.Fatalf("expected 24 channels to be wider and denser than 8: ch8=%+v ch24=%+v", repCh8, repCh24)
	}

	// All finishes succeed.
	for _, fin := range []string{"studio", "black", "vintage", "broadcast", "cyber"} {
		_, repFin, err := mmxbBuild(mmxbOptions{preset: "vintage", finish: fin, scale: 1.0, lit: true, stand: true, seed: 3})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if repFin.Finish != fin {
			t.Fatalf("expected finish %s, got %s", fin, repFin.Finish)
		}
	}
}

func TestMeshMixingBoardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "broadcast.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mixingboard",
		"-preset", "broadcast",
		"-channels", "12",
		"-finish", "broadcast",
		"-scale", "1.1",
		"-lit=true",
		"-stand=true",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmixingboard broadcast exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmxbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "broadcast" || doc.Finish != "broadcast" || doc.Channels != 12 ||
		!doc.Lit || !doc.Stand || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}

	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text output run for lighting preset.
	outPlain := filepath.Join(dir, "lighting.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mixingboard",
		"-preset", "lighting",
		"-lit=false",
		"-stand=false",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmixingboard lighting exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=lighting") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMixingBoardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mixingboard"},
		{"gen", "mesh", "mixingboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-out", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "mixingboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-finish", "chrome", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-channels", "4", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-channels", "32", "-out", outPath},
		{"gen", "mesh", "mixingboard", "-channels", "-2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
