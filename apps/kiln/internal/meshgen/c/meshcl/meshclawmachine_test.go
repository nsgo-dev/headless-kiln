package meshcl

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

func TestMeshClawMachineAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"arcade", "ufo", "pastel", "retro", "mini", "cyber"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "clawmachine",
				"-preset", preset,
				"-prizes", "10",
				"-lit=true",
				"-claw-drop", "0.4",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshclawmachine %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mclwmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Prizes != 10 || !doc.Lit ||
				doc.Submeshes != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", preset, err)
			}
			if len(g.Materials) != 9 {
				t.Fatalf("%s: expected 9 materials in GLB, got %d", preset, len(g.Materials))
			}
		})
	}
}

func TestMeshClawMachineMeshValidity(t *testing.T) {
	for _, preset := range []string{"arcade", "ufo", "pastel", "retro", "mini", "cyber"} {
		built, rep, err := mclwmBuild(mclwmOptions{
			preset:   preset,
			scale:    1.0,
			prizes:   12,
			lit:      true,
			clawDrop: 0.5,
			seed:     42,
		})
		if err != nil {
			t.Fatalf("mclwmBuild(%s): %v", preset, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("mclwmBuild(%s): empty mesh", preset)
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %s: mismatched attribute lengths", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mclwmIsFinite(float64(p.X)) || !mclwmIsFinite(float64(p.Y)) || !mclwmIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %s: non-finite position at %d: %v", preset, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					if !mclwmIsFinite(float64(n.X)) || !mclwmIsFinite(float64(n.Y)) || !mclwmIsFinite(float64(n.Z)) {
						t.Fatalf("%s part %s: non-finite normal at %d: %v", preset, part.Material.Name, i, n)
					}
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: index count %d not multiple of 3", preset, part.Material.Name, len(m.Indices))
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: index[%d]=%d out of range %d", preset, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshClawMachineFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "clawmachine", "-preset", "arcade", "-prizes", "14", "-color", "blue", "-claw-drop", "0.65", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and flags")
	}

	// Scale multiplies bounding box height proportionally.
	_, rep1, err := mclwmBuild(mclwmOptions{preset: "arcade", scale: 1.0, prizes: 8, lit: true, clawDrop: 0.3, seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mclwmBuild(mclwmOptions{preset: "arcade", scale: 2.0, prizes: 8, lit: true, clawDrop: 0.3, seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// More prizes increases vertex count.
	_, repFew, err := mclwmBuild(mclwmOptions{preset: "pastel", scale: 1.0, prizes: 4, lit: true, clawDrop: 0.2, seed: 3})
	if err != nil {
		t.Fatalf("build few prizes: %v", err)
	}
	_, repMany, err := mclwmBuild(mclwmOptions{preset: "pastel", scale: 1.0, prizes: 18, lit: true, clawDrop: 0.2, seed: 3})
	if err != nil {
		t.Fatalf("build many prizes: %v", err)
	}
	if repMany.Vertices <= repFew.Vertices {
		t.Fatalf("expected 18 prizes (%d verts) > 4 prizes (%d verts)", repMany.Vertices, repFew.Vertices)
	}

	// Unlit disables marquee emissive and omits interior LED strips.
	builtLit, repLit, err := mclwmBuild(mclwmOptions{preset: "cyber", scale: 1.0, prizes: 8, lit: true, clawDrop: 0.3, seed: 5})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, repDark, err := mclwmBuild(mclwmOptions{preset: "cyber", scale: 1.0, prizes: 8, lit: false, clawDrop: 0.3, seed: 5})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}
	if repDark.Vertices >= repLit.Vertices {
		t.Fatalf("expected unlit cyber (%d verts) < lit cyber (%d verts)", repDark.Vertices, repLit.Vertices)
	}
	var litEmissive, darkEmissive float32
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "claw_marquee" {
			litEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "claw_marquee" {
			darkEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEmissive <= 0 || darkEmissive != 0 {
		t.Fatalf("expected lit emissive > 0 (%v) and dark emissive == 0 (%v)", litEmissive, darkEmissive)
	}

	// Plain text CLI output check with explicit -color.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "clawmachine",
		"-preset", "ufo",
		"-color", "yellow",
		"-prizes", "12",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) || !strings.Contains(outStr, "preset=ufo") || !strings.Contains(outStr, "color=yellow") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshClawMachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "clawmachine"},
		{"gen", "mesh", "clawmachine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-prizes", "3", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-prizes", "19", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-claw-drop", "-0.1", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-claw-drop", "1.1", "-out", outPath},
		{"gen", "mesh", "clawmachine", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
