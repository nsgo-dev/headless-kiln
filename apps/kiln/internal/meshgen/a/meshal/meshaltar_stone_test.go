package meshal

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

func TestMeshAltarStoneAllStylesAndValidity(t *testing.T) {
	styles := []string{"druid", "cathedral", "obsidian"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := maltsOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := maltsBuildScene(opts)
			if err != nil {
				t.Fatalf("maltsBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != int(maltsSlotCount) {
				t.Fatalf("style %s: unexpected counts %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("style %s: expected full-height altar > 1.5m, got %v", style, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("style %s: expected 1 drawable, got %d", style, len(built.Drawables))
			}

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: invalid mesh counts verts=%d idx=%d", style, part.MeshID, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %d: mismatched attribute lengths", style, part.MeshID)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d: non-finite position at %d: %+v", style, part.MeshID, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style %s part %d: non-unit normal at %d: len=%v", style, part.MeshID, i, nLen)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d: non-finite UV at %d: %+v", style, part.MeshID, i, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("style %s part %d: out-of-range index %d >= %d", style, part.MeshID, idx, vCount)
					}
				}
			}
		})
	}
}

func TestMeshAltarStoneFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical options must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := maltsOptions{
		Style:  "druid",
		Width:  3.0,
		Depth:  1.8,
		Height: 2.1,
		Lit:    true,
		Seed:   77,
	}
	if _, err := maltsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := maltsWriteGLB(outB, opts); err != nil {
		t.Fatalf("write det_b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(bytesA), len(bytesB))
	}

	// Custom dimensions scale bounding box proportionally while keeping unit normals and y=0 grounding.
	_, repDef, err := maltsBuildScene(maltsOptions{Style: "obsidian", Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("default obsidian: %v", err)
	}
	builtScaled, repScaled, err := maltsBuildScene(maltsOptions{
		Style:  "obsidian",
		Width:  repDef.Width * 1.4,
		Depth:  repDef.Depth * 1.25,
		Height: repDef.Height * 1.2,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled obsidian: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled obsidian: expected grounded BoundsMin[1]=0, got %v", repScaled.BoundsMin)
	}
	if math.Abs(repScaled.BoundsMax[1]-repDef.BoundsMax[1]*1.2) > 1e-2 {
		t.Fatalf("expected scaled height ~%.4f, got %.4f", repDef.BoundsMax[1]*1.2, repScaled.BoundsMax[1])
	}
	for _, part := range builtScaled.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("scaled part %d: non-unit normal at %d: len=%v", part.MeshID, i, nLen)
			}
		}
	}

	// Lit toggle switches ritual rune, candle flame, and brazier ember emissive intensity.
	for _, style := range []string{"druid", "cathedral", "obsidian"} {
		builtLit, _, err := maltsBuildScene(maltsOptions{Style: style, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s lit=true: %v", style, err)
		}
		builtDark, _, err := maltsBuildScene(maltsOptions{Style: style, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("%s lit=false: %v", style, err)
		}
		var litEmiss, darkEmiss float32
		for _, p := range builtLit.Drawables[0].Parts {
			litEmiss += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
		for _, p := range builtDark.Drawables[0].Parts {
			darkEmiss += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
		if litEmiss <= 0 || darkEmiss != 0 {
			t.Fatalf("style %s: expected lit emissive > 0 and unlit == 0, got lit=%v dark=%v", style, litEmiss, darkEmiss)
		}
	}
}

func TestMeshAltarStoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCathedral := filepath.Join(dir, "cathedral_altar.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "altar",
		"-style", "cathedral",
		"-width", "2.9",
		"-depth", "1.6",
		"-height", "2.2",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outCathedral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh altarstone cathedral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc maltsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCathedral ||
		doc.Style != "cathedral" || !doc.Lit || doc.Submeshes != int(maltsSlotCount) ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	// Verify GLB loads cleanly via gltf parser.
	raw, err := os.ReadFile(outCathedral)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != int(maltsSlotCount) {
		t.Fatalf("expected parsed meshes and %d materials, got meshes=%d materials=%d", maltsSlotCount, len(parsed.Meshes), len(parsed.Materials))
	}

	// Text output run for obsidian style.
	outObsidian := filepath.Join(dir, "obsidian_altar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "altar", "-style", "obsidian", "-lit=false", "-o", outObsidian}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh altarstone obsidian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=obsidian") {
		t.Fatalf("expected style=obsidian in stdout, got %q", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "altar", "-style", "druid"},
		{"gen", "mesh", "altar", "-style", "druid", "-o", outCathedral, "extra"},
		{"gen", "mesh", "altar", "-o", outCathedral, "-style", "unknown"},
		{"gen", "mesh", "altar", "-o", outCathedral, "-style", "druid", "-steps=false"},
		{"gen", "mesh", "altar", "-o", outCathedral, "-style", "cathedral", "-pillars", "4"},
		{"gen", "mesh", "altar", "-style", "druid", "-o", outCathedral, "-width", "-1"},
		{"gen", "mesh", "altar", "-style", "druid", "-o", outCathedral, "-depth", "-0.5"},
		{"gen", "mesh", "altar", "-style", "druid", "-o", outCathedral, "-height", "-2"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
