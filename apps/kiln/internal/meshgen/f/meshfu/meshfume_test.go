package meshfu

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

func TestMeshFumeAllPresetsAndValidity(t *testing.T) {
	presets := []string{"hood", "glovebox", "biosafety", "industrial", "scifi", "abandoned"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mfumOptions{
				Preset:    preset,
				Scale:     1.0,
				Sash:      0.4,
				Glassware: true,
				Lit:       true,
				Seed:      42,
			}
			built, rep, err := mfumBuildScene(opts)
			if err != nil {
				t.Fatalf("mfumBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("preset %s: unexpected counts %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin[1]=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s: expected full-height prop > 1.0m, got %v", preset, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("preset %s: expected 1 drawable, got %d", preset, len(built.Drawables))
			}

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d: invalid mesh counts verts=%d idx=%d", preset, part.MeshID, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %d: mismatched attribute lengths", preset, part.MeshID)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %d: non-finite position at %d: %+v", preset, part.MeshID, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("preset %s part %d: non-unit normal at %d: len=%v", preset, part.MeshID, i, nLen)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("preset %s part %d: out-of-range index %d >= %d", preset, part.MeshID, idx, vCount)
					}
				}
			}
		})
	}
}

func TestMeshFumeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical options must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mfumOptions{
		Preset:    "hood",
		Scale:     1.2,
		Sash:      0.5,
		Glassware: true,
		Lit:       true,
		Finish:    "clinical",
		Seed:      123,
	}
	if _, err := mfumWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := mfumWriteGLB(outB, opts); err != nil {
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

	// Glassware toggle changes triangle count.
	_, repWithGlass, err := mfumBuildScene(mfumOptions{Preset: "hood", Scale: 1, Sash: 0.35, Glassware: true, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("with glassware: %v", err)
	}
	_, repNoGlass, err := mfumBuildScene(mfumOptions{Preset: "hood", Scale: 1, Sash: 0.35, Glassware: false, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("without glassware: %v", err)
	}
	if repWithGlass.Triangles <= repNoGlass.Triangles {
		t.Fatalf("expected glassware=true (%d tris) > glassware=false (%d tris)", repWithGlass.Triangles, repNoGlass.Triangles)
	}

	// Scale affects bounding box proportionally.
	_, repScale1, err := mfumBuildScene(mfumOptions{Preset: "glovebox", Scale: 1.0, Sash: 0.35, Glassware: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, repScale2, err := mfumBuildScene(mfumOptions{Preset: "glovebox", Scale: 2.0, Sash: 0.35, Glassware: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(repScale2.BoundsMax[1]-repScale1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", repScale1.BoundsMax[1]*2.0, repScale2.BoundsMax[1])
	}

	// Lit toggle changes lamp emissive intensity.
	builtLit, _, err := mfumBuildScene(mfumOptions{Preset: "biosafety", Scale: 1, Sash: 0.3, Glassware: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	builtDark, _, err := mfumBuildScene(mfumOptions{Preset: "biosafety", Scale: 1, Sash: 0.3, Glassware: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	var litEmiss, darkEmiss float32
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "fume_task_lamp" {
			litEmiss = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "fume_task_lamp" {
			darkEmiss = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEmiss <= 0 || darkEmiss != 0 {
		t.Fatalf("expected lit emissive > 0 and unlit == 0, got lit=%v dark=%v", litEmiss, darkEmiss)
	}

	// All finish palettes succeed.
	for _, finish := range []string{"clinical", "gray", "steel", "weathered", "scifi"} {
		_, rep, err := mfumBuildScene(mfumOptions{Preset: "scifi", Scale: 1, Sash: 0.5, Glassware: true, Lit: true, Finish: finish, Seed: 9})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("expected finish %q, got %q", finish, rep.Finish)
		}
	}
}

func TestMeshFumeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHood := filepath.Join(dir, "hood.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fumehood",
		"-style", "hood",
		"-scale", "1.1",
		"-sash", "0.65",
		"-glassware=true",
		"-lit=true",
		"-finish", "gray",
		"-seed", "7",
		"-json",
		"-o", outHood,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fumehood hood exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfumResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHood ||
		doc.Preset != "hood" || doc.Finish != "gray" || !doc.Glassware || !doc.Lit ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHood)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for glovebox preset.
	outGlove := filepath.Join(dir, "glovebox.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fumehood",
		"-style", "glovebox",
		"-finish", "steel",
		"-o", outGlove,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fumehood glovebox exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGlove) ||
		!strings.Contains(stdout.String(), "preset=glovebox") ||
		!strings.Contains(stdout.String(), "finish=steel") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFumeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fumehood"},
		{"gen", "mesh", "fumehood", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fumehood", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "fumehood", "-finish", "chrome", "-o", outPath},
		{"gen", "mesh", "fumehood", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "fumehood", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "fumehood", "-sash", "-0.1", "-o", outPath},
		{"gen", "mesh", "fumehood", "-sash", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
