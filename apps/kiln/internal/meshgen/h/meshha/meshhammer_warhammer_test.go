package meshha

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshWarhammerAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"medieval", "dwarven", "nordic", "colossal", "paladin", "stand"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwhmCommand}, []string{
				"gen", "mesh", "hammer",
				"-o", outPath,
				"-style", preset,
				"-seed", "11",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh hammer %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mwhmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("unexpectedly flat mesh height: boundsMax=%v", doc.BoundsMax)
			}
			if !slices.Contains(doc.Materials, "warhammer_rune") {
				t.Fatalf("expected warhammer_rune material when -runes=true, got %v", doc.Materials)
			}
			if preset == "stand" && !slices.Contains(doc.Materials, "warhammer_stand") {
				t.Fatalf("expected warhammer_stand material for stand style, got %v", doc.Materials)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshWarhammerFinishesAndFlags(t *testing.T) {
	dir := t.TempDir()
	finishes := []string{"steel", "darkiron", "dwarven", "gilded", "obsidian"}

	for _, finish := range finishes {
		t.Run(finish, func(t *testing.T) {
			outPath := filepath.Join(dir, finish+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwhmCommand}, []string{
				"gen", "mesh", "hammer",
				"-o", outPath,
				"-style", "dwarven",
				"-finish", finish,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("finish %s exit %d, stderr=%s", finish, code, stderr.String())
			}
			var doc mwhmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if doc.Finish != finish {
				t.Fatalf("finish = %q, want %q", doc.Finish, finish)
			}
		})
	}

	// Verify -runes=false removes warhammer_rune and -spikes=false alters geometry.
	builtFull, repFull, err := mwhmBuild(mwhmOptions{
		Preset: "paladin",
		Scale:  1.0,
		Spikes: true,
		Runes:  true,
		Finish: "gilded",
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mwhmBuild full: %v", err)
	}
	builtPlain, repPlain, err := mwhmBuild(mwhmOptions{
		Preset: "paladin",
		Scale:  1.0,
		Spikes: false,
		Runes:  false,
		Finish: "gilded",
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mwhmBuild plain: %v", err)
	}
	if slices.Contains(repPlain.Materials, "warhammer_rune") {
		t.Fatalf("expected no warhammer_rune when Runes=false, got %v", repPlain.Materials)
	}
	if repPlain.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without spikes/runes: plain=%d full=%d", repPlain.Triangles, repFull.Triangles)
	}
	if len(builtFull.Drawables) == 0 || len(builtPlain.Drawables) == 0 {
		t.Fatalf("expected non-empty drawables")
	}

	// Verify -scale and -length flags.
	_, repScaled, err := mwhmBuild(mwhmOptions{
		Preset: "medieval",
		Scale:  2.0,
		Spikes: true,
		Runes:  true,
		Length: 1.5,
		Finish: "steel",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mwhmBuild scaled: %v", err)
	}
	_, repUnit, err := mwhmBuild(mwhmOptions{
		Preset: "medieval",
		Scale:  1.0,
		Spikes: true,
		Runes:  true,
		Length: 1.5,
		Finish: "steel",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mwhmBuild unit: %v", err)
	}
	ratio := repScaled.BoundsMax[1] / repUnit.BoundsMax[1]
	if math.Abs(ratio-2.0) > 1e-3 {
		t.Fatalf("expected 2x scaled height, got ratio=%.6f", ratio)
	}
}

func TestMeshWarhammerDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mwhmOptions{
		Preset: "colossal",
		Scale:  1.15,
		Spikes: true,
		Runes:  true,
		Length: 1.9,
		Finish: "obsidian",
		Seed:   42,
	}
	if _, err := mwhmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwhmWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Validate mesh invariants across all presets.
	for _, preset := range []string{"medieval", "dwarven", "nordic", "colossal", "paladin", "stand"} {
		built, _, err := mwhmBuild(mwhmOptions{
			Preset: preset,
			Scale:  1.0,
			Spikes: true,
			Runes:  true,
			Finish: "steel",
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("build %s: %v", preset, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s/%s: invalid counts pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s/%s: mismatched vertex attribute lengths", preset, p.Material.Name)
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %v", preset, p.Material.Name, i, v)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v", preset, p.Material.Name, i, nLen)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s/%s: index %d out of range %d", preset, p.Material.Name, idx, len(m.Positions))
					}
				}
			}
		}
	}
}

func TestMeshWarhammerCLIPlainTextAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "nordic.glb")

	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mwhmCommand}, []string{
		"gen", "mesh", "hammer",
		"-o", outPath,
		"-style", "nordic",
		"-finish", "darkiron",
		"-spikes=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=nordic") || !strings.Contains(stdout.String(), "finish=darkiron") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	errCases := [][]string{
		{"gen", "mesh", "hammer"},
		{"gen", "mesh", "hammer", "-o", outPath, "extra"},
		{"gen", "mesh", "hammer", "-o", outPath, "-style", "katana"},
		{"gen", "mesh", "hammer", "-o", outPath, "-finish", "plastic"},
		{"gen", "mesh", "hammer", "-o", outPath, "-scale", "0.05"},
		{"gen", "mesh", "hammer", "-o", outPath, "-scale", "12.0"},
		{"gen", "mesh", "hammer", "-o", outPath, "-length", "-1"},
		{"gen", "mesh", "hammer", "-o", outPath, "-length", "0.1"},
		{"gen", "mesh", "hammer", "-o", outPath, "-length", "5.0"},
	}
	for _, args := range errCases {
		stdout.Reset()
		stderr.Reset()
		if got := clikit.Run([]*clikit.Command{mwhmCommand}, args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage (%d); stderr=%s", args, got, ExitUsage, stderr.String())
		}
	}
}
