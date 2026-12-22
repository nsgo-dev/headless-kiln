package meshtr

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

func TestMeshTrampolinePresetsAndValidity(t *testing.T) {
	presets := []string{
		mtrpPresetBackyard,
		mtrpPresetOlympic,
		mtrpPresetPark,
		mtrpPresetRebounder,
		mtrpPresetWater,
		mtrpPresetOctagon,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mtrpBuildScene(mtrpOptions{
				Preset:   preset,
				Net:      true,
				Ladder:   true,
				PadColor: mtrpPadBlue,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mtrpBuildScene(%s) error: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset=%q want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("expected at least 5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.4 {
				t.Fatalf("expected positive height for %s, got maxY=%v", preset, rep.BoundsMax[1])
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("part %s has 0 vertices", part.Material.Name)
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute mismatch: pos=%d norm=%d uv=%d",
							part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", part.Material.Name, len(part.Mesh.Indices))
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("part %s non-finite position[%d]=%+v", part.Material.Name, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal[%d]=%+v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index[%d]=%d out of range [0,%d)", part.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshTrampolineFlagsAndPadColors(t *testing.T) {
	// Verify -net=false and -ladder=false reduce geometry cleanly.
	_, fullRep, err := mtrpBuildScene(mtrpOptions{
		Preset:   mtrpPresetBackyard,
		Radius:   2.0,
		Net:      true,
		Ladder:   true,
		Springs:  32,
		PadColor: mtrpPadBlue,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, noNetRep, err := mtrpBuildScene(mtrpOptions{
		Preset:   mtrpPresetBackyard,
		Radius:   2.0,
		Net:      false,
		Ladder:   true,
		Springs:  32,
		PadColor: mtrpPadBlue,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("no-net build: %v", err)
	}
	if noNetRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected -net=false to reduce triangles: full=%d noNet=%d", fullRep.Triangles, noNetRep.Triangles)
	}
	if noNetRep.BoundsMax[1] >= fullRep.BoundsMax[1] {
		t.Fatalf("expected -net=false to lower max height: full=%v noNet=%v", fullRep.BoundsMax[1], noNetRep.BoundsMax[1])
	}

	_, noLadderRep, err := mtrpBuildScene(mtrpOptions{
		Preset:   mtrpPresetBackyard,
		Radius:   2.0,
		Net:      false,
		Ladder:   false,
		Springs:  32,
		PadColor: mtrpPadBlue,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("no-ladder build: %v", err)
	}
	if noLadderRep.Triangles >= noNetRep.Triangles {
		t.Fatalf("expected -ladder=false to reduce triangles: withLadder=%d noLadder=%d", noNetRep.Triangles, noLadderRep.Triangles)
	}

	// Verify spring count changes geometry.
	_, moreSpringsRep, err := mtrpBuildScene(mtrpOptions{
		Preset:   mtrpPresetBackyard,
		Radius:   2.0,
		Net:      false,
		Ladder:   false,
		Springs:  60,
		PadColor: mtrpPadBlue,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("more-springs build: %v", err)
	}
	if moreSpringsRep.Triangles <= noLadderRep.Triangles {
		t.Fatalf("expected more springs to add triangles: 32=%d 60=%d", noLadderRep.Triangles, moreSpringsRep.Triangles)
	}

	// Verify all pad colors build cleanly and update pad material color.
	colors := []string{mtrpPadBlue, mtrpPadGreen, mtrpPadRed, mtrpPadBlack, mtrpPadYellow}
	seenPadColors := make(map[[3]float32]string)
	for _, c := range colors {
		built, rep, err := mtrpBuildScene(mtrpOptions{
			Preset:   mtrpPresetOctagon,
			Net:      true,
			Ladder:   true,
			PadColor: c,
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("pad color %s failed: %v", c, err)
		}
		if rep.PadColor != c {
			t.Fatalf("pad color report=%q want %q", rep.PadColor, c)
		}
		foundPad := false
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "trampoline_pad" {
				foundPad = true
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenPadColors[key]; dup {
					t.Fatalf("pad color %s duplicated RGB of %s", c, prev)
				}
				seenPadColors[key] = c
			}
		}
		if !foundPad {
			t.Fatalf("pad color %s missing trampoline_pad material", c)
		}
	}
}

func TestMeshTrampolineDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrpOptions{
		Preset:   mtrpPresetBackyard,
		Radius:   1.9,
		Net:      true,
		Ladder:   true,
		Springs:  36,
		PadColor: mtrpPadGreen,
		Seed:     42,
	}
	if _, err := mtrpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshTrampolineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBackyard := filepath.Join(dir, "backyard.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "trampoline",
		"-preset", "backyard",
		"-radius", "2.1",
		"-net=true",
		"-ladder=true",
		"-springs", "40",
		"-pad-color", "yellow",
		"-seed", "9",
		"-json",
		"-out", outBackyard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtrampoline backyard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBackyard ||
		doc.Preset != "backyard" || doc.Springs != 40 || doc.PadColor != "yellow" ||
		!doc.Net || !doc.Ladder || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outBackyard)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for water preset without net.
	outWater := filepath.Join(dir, "water.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "trampoline",
		"-preset", "water",
		"-net=false",
		"-pad-color", "red",
		"-out", outWater,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtrampoline water exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWater) || !strings.Contains(stdout.String(), "preset=water") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrampolineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "trampoline"},
		{"gen", "mesh", "trampoline", "extra.glb", "-out", outPath},
		{"gen", "mesh", "trampoline", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "trampoline", "-radius", "-1", "-out", outPath},
		{"gen", "mesh", "trampoline", "-radius", "0.1", "-out", outPath},
		{"gen", "mesh", "trampoline", "-radius", "20", "-out", outPath},
		{"gen", "mesh", "trampoline", "-springs", "4", "-out", outPath},
		{"gen", "mesh", "trampoline", "-springs", "200", "-out", outPath},
		{"gen", "mesh", "trampoline", "-pad-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
