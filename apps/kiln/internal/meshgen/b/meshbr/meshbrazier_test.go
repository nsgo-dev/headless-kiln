package meshbr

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

func TestMeshBrazierAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"tripod", "temple", "hanging", "gothic", "roman", "wall"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mbrzOptions{
				Preset:     preset,
				Scale:      1.0,
				Lit:        true,
				FlameColor: "fire",
				Finish:     mbrzDefaultFinishForPreset(preset),
				Seed:       42,
			}
			built, rep, err := mbrzBuild(opts)
			if err != nil {
				t.Fatalf("mbrzBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset mismatch: got %q want %q", rep.Preset, preset)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit", preset)
			}
			if rep.Submeshes != 5 {
				t.Fatalf("%s: expected 5 submeshes when lit, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s: expected positive height, got maxY=%v", preset, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", preset, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", preset, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mbrzLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", preset, part.Material.Name, i, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", preset, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBrazierFlagsLitScaleFlameAndFinish(t *testing.T) {
	// Unlit omits emissive ember bed and flame.
	_, unlitRep, err := mbrzBuild(mbrzOptions{
		Preset:     "gothic",
		Scale:      1.0,
		Lit:        false,
		FlameColor: "fel",
		Finish:     "iron",
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("mbrzBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when unlit")
	}
	if unlitRep.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes when unlit, got %d", unlitRep.Submeshes)
	}

	// Uniform scale scales height linearly while preserving y=0 grounding.
	_, baseRep, err := mbrzBuild(mbrzOptions{
		Preset:     "roman",
		Scale:      1.0,
		Lit:        true,
		FlameColor: "fire",
		Finish:     "bronze",
		Seed:       3,
	})
	if err != nil {
		t.Fatalf("mbrzBuild base: %v", err)
	}
	_, scaledRep, err := mbrzBuild(mbrzOptions{
		Preset:     "roman",
		Scale:      2.5,
		Lit:        true,
		FlameColor: "fire",
		Finish:     "bronze",
		Seed:       3,
	})
	if err != nil {
		t.Fatalf("mbrzBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled brazier not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.5) > 1e-4 {
		t.Fatalf("scaled height mismatch: got %v want %v", scaledRep.BoundsMax[1], baseRep.BoundsMax[1]*2.5)
	}

	// Verify all flame colors and finishes build cleanly.
	for _, fc := range []string{"fire", "arcane", "fel", "frost"} {
		for _, fin := range []string{"iron", "bronze", "stone", "gilded", "rusted"} {
			_, rep, err := mbrzBuild(mbrzOptions{
				Preset:     "tripod",
				Scale:      1.0,
				Lit:        true,
				FlameColor: fc,
				Finish:     fin,
				Seed:       1,
			})
			if err != nil {
				t.Fatalf("mbrzBuild(flame=%s, finish=%s): %v", fc, fin, err)
			}
			if rep.Submeshes != 5 || !rep.HasEmissive {
				t.Fatalf("unexpected report for flame=%s finish=%s: %+v", fc, fin, rep)
			}
		}
	}
}

func TestMeshBrazierDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mbrzOptions{Preset: "tripod", Scale: 1.0, Lit: true, FlameColor: "arcane", Finish: "iron", Seed: 99}
	opts2 := mbrzOptions{Preset: "tripod", Scale: 1.0, Lit: true, FlameColor: "arcane", Finish: "iron", Seed: 100}

	if _, err := mbrzWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mbrzWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mbrzWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshBrazierCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "brazier",
		"-preset", "gothic",
		"-scale", "1.2",
		"-lit=true",
		"-flame-color", "fel",
		"-finish", "iron",
		"-seed", "11",
		"-json",
		"-out", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbrazier gothic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrzResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Preset != "gothic" || doc.Finish != "iron" || doc.FlameColor != "fel" ||
		!doc.Lit || !doc.HasEmissive || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outGothic)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for temple preset using default stone finish.
	outTemple := filepath.Join(dir, "temple.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "brazier",
		"-preset", "temple",
		"-out", outTemple,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbrazier temple exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTemple) ||
		!strings.Contains(stdout.String(), "preset=temple") ||
		!strings.Contains(stdout.String(), "finish=stone") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBrazierCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "brazier"},
		{"gen", "mesh", "brazier", "extra.glb", "-out", outPath},
		{"gen", "mesh", "brazier", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "brazier", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "brazier", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "brazier", "-scale", "999", "-out", outPath},
		{"gen", "mesh", "brazier", "-flame-color", "plasma", "-out", outPath},
		{"gen", "mesh", "brazier", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
