package meshho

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

func TestMeshHoverboardAllPresetsAndValidity(t *testing.T) {
	presets := []string{"retro", "cyber", "racer", "industrial", "minimal", "dock"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mhvbBuildModel(mhvbOptions{
				Preset: preset,
				Scale:  1.0,
				Glow:   true,
				Fins:   false,
				Dock:   false,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mhvbBuildModel(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset mismatch: got %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected positive geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			wantMinSub := 5
			if preset == "dock" {
				wantMinSub = 6
				if !rep.Dock {
					t.Fatalf("expected dock preset to report Dock=true")
				}
			}
			if rep.Submeshes < wantMinSub {
				t.Fatalf("expected at least %d submeshes, got %d", wantMinSub, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded on y=0, got BoundsMin[1]=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			// Validate all mesh attributes and indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute count mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("part %d indices not multiple of 3: %d", pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if !mhvbTestFinite32(p.X) || !mhvbTestFinite32(p.Y) || !mhvbTestFinite32(p.Z) {
						t.Fatalf("part %d vertex %d non-finite position: %+v", pi, vi, p)
					}
					n := m.Normals[vi]
					if !mhvbTestFinite32(n.X) || !mhvbTestFinite32(n.Y) || !mhvbTestFinite32(n.Z) {
						t.Fatalf("part %d vertex %d non-finite normal: %+v", pi, vi, n)
					}
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("part %d vertex %d non-unit normal len=%v", pi, vi, nl)
					}
					uv := m.UVs[vi]
					if !mhvbTestFinite32(uv.X) || !mhvbTestFinite32(uv.Y) {
						t.Fatalf("part %d vertex %d non-finite uv: %+v", pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("part %d index %d out of range (%d >= %d)", pi, ii, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshHoverboardFlagsAndThemes(t *testing.T) {
	// Themes.
	themes := []string{"retro", "cyber", "racer", "stealth", "arctic"}
	for _, th := range themes {
		_, rep, err := mhvbBuildModel(mhvbOptions{
			Preset: "cyber",
			Scale:  1.0,
			Glow:   true,
			Theme:  th,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("theme %s failed: %v", th, err)
		}
		if rep.Theme != th {
			t.Fatalf("theme mismatch: got %q, want %q", rep.Theme, th)
		}
	}

	// Scale proportionality.
	_, baseRep, err := mhvbBuildModel(mhvbOptions{Preset: "retro", Scale: 1.0, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("base retro: %v", err)
	}
	_, scaledRep, err := mhvbBuildModel(mhvbOptions{Preset: "retro", Scale: 2.0, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled retro: %v", err)
	}
	baseH := baseRep.BoundsMax[1] - baseRep.BoundsMin[1]
	scaledH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	if math.Abs(scaledH-baseH*2.0) > 1e-4 {
		t.Fatalf("expected scaled height %.6f, got %.6f", baseH*2.0, scaledH)
	}

	// Glow toggle.
	builtGlow, repGlow, err := mhvbBuildModel(mhvbOptions{Preset: "cyber", Scale: 1.0, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("glow=true: %v", err)
	}
	builtNoGlow, repNoGlow, err := mhvbBuildModel(mhvbOptions{Preset: "cyber", Scale: 1.0, Glow: false, Seed: 1})
	if err != nil {
		t.Fatalf("glow=false: %v", err)
	}
	if repGlow.Vertices <= repNoGlow.Vertices {
		t.Fatalf("expected glow=true (%d) to have more vertices than glow=false (%d)", repGlow.Vertices, repNoGlow.Vertices)
	}
	var glowEmissive, noGlowEmissive float32
	for _, p := range builtGlow.Drawables[0].Parts {
		if p.Material.Name == "hoverboard_glow" {
			glowEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtNoGlow.Drawables[0].Parts {
		if p.Material.Name == "hoverboard_glow" {
			noGlowEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if glowEmissive <= 0 || noGlowEmissive != 0 {
		t.Fatalf("expected emissive > 0 when glow=true (%v) and == 0 when glow=false (%v)", glowEmissive, noGlowEmissive)
	}

	// Fins toggle.
	_, repNoFins, err := mhvbBuildModel(mhvbOptions{Preset: "cyber", Scale: 1.0, Glow: true, Fins: false, Seed: 1})
	if err != nil {
		t.Fatalf("fins=false: %v", err)
	}
	_, repFins, err := mhvbBuildModel(mhvbOptions{Preset: "cyber", Scale: 1.0, Glow: true, Fins: true, Seed: 1})
	if err != nil {
		t.Fatalf("fins=true: %v", err)
	}
	if repFins.Vertices <= repNoFins.Vertices || repFins.BoundsMax[1] <= repNoFins.BoundsMax[1] {
		t.Fatalf("expected fins=true to add geometry and height: noFins=%+v fins=%+v", repNoFins, repFins)
	}

	// Dock toggle.
	_, repDock, err := mhvbBuildModel(mhvbOptions{Preset: "minimal", Scale: 1.0, Glow: true, Dock: true, Seed: 1})
	if err != nil {
		t.Fatalf("dock=true: %v", err)
	}
	if !repDock.Dock || repDock.Submeshes != 6 {
		t.Fatalf("expected dock=true with 6 submeshes, got %+v", repDock)
	}
}

func TestMeshHoverboardDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhvbOptions{
		Preset: "racer",
		Scale:  1.25,
		Glow:   true,
		Fins:   true,
		Dock:   true,
		Theme:  "stealth",
		Seed:   42,
	}
	if _, err := mhvbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhvbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB outputs for identical options (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshHoverboardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCyber := filepath.Join(dir, "cyber.glb")

	// JSON execution.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hoverboard",
		"-preset", "cyber",
		"-theme", "cyber",
		"-scale", "1.1",
		"-glow=true",
		"-fins=true",
		"-dock=true",
		"-seed", "7",
		"-json",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhoverboard cyber exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhvbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCyber ||
		doc.Preset != "cyber" || doc.Theme != "cyber" || !doc.Glow || !doc.Fins || !doc.Dock ||
		doc.Seed != 7 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCyber)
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

	// Plain text execution.
	outRetro := filepath.Join(dir, "retro.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hoverboard",
		"-preset", "retro",
		"-out", outRetro,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhoverboard retro exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRetro) || !strings.Contains(stdout.String(), "preset=retro") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHoverboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hoverboard"},
		{"gen", "mesh", "hoverboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "hoverboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "hoverboard", "-theme", "neon", "-out", outPath},
		{"gen", "mesh", "hoverboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "hoverboard", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mhvbTestFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
