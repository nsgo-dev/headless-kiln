package meshfo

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

func TestMeshFortuneBoxAllStylesAndValidity(t *testing.T) {
	styles := []string{"automaton", "omikuji", "oracle"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mftbOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mftbBuildScene(opts)
			if err != nil {
				t.Fatalf("mftbBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
				t.Fatalf("style %s: unexpected counts %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.2 {
				t.Fatalf("style %s: expected full-height cabinet > 1.2m, got %v", style, rep.BoundsMax)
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

func TestMeshFortuneBoxFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical options must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mftbOptions{
		Style:  "automaton",
		Width:  1.15,
		Depth:  0.90,
		Height: 2.35,
		Lit:    true,
		Seed:   77,
	}
	if _, err := mftbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := mftbWriteGLB(outB, opts); err != nil {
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

	// Custom dimensions scale bounding box proportionally while keeping unit normals.
	_, repDef, err := mftbBuildScene(mftbOptions{Style: "oracle", Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("default oracle: %v", err)
	}
	builtScaled, repScaled, err := mftbBuildScene(mftbOptions{
		Style:  "oracle",
		Width:  repDef.Width * 1.5,
		Depth:  repDef.Depth * 1.25,
		Height: repDef.Height * 1.2,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled oracle: %v", err)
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

	// Lit toggle switches crystal & bulb emissive intensity.
	for _, style := range []string{"automaton", "omikuji", "oracle"} {
		builtLit, _, err := mftbBuildScene(mftbOptions{Style: style, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s lit=true: %v", style, err)
		}
		builtDark, _, err := mftbBuildScene(mftbOptions{Style: style, Lit: false, Seed: 3})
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

func TestMeshFortuneBoxCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAutomaton := filepath.Join(dir, "zoltar.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fortunebox",
		"-style", "automaton",
		"-width", "1.1",
		"-depth", "0.9",
		"-height", "2.3",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outAutomaton,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fortunebox automaton exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mftbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAutomaton ||
		doc.Style != "automaton" || !doc.Lit || doc.Submeshes != 9 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	// Verify GLB loads cleanly via gltf parser.
	raw, err := os.ReadFile(outAutomaton)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != 9 {
		t.Fatalf("expected parsed meshes and 9 materials, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Text output run for omikuji style.
	outOmikuji := filepath.Join(dir, "omikuji.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "fortunebox", "-style", "omikuji", "-lit=false", "-o", outOmikuji}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fortunebox omikuji exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=omikuji") {
		t.Fatalf("expected style=omikuji in stdout, got %q", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "fortunebox"},
		{"gen", "mesh", "fortunebox", "-o", outAutomaton, "extra"},
		{"gen", "mesh", "fortunebox", "-o", outAutomaton, "-style", "unknown"},
		{"gen", "mesh", "fortunebox", "-o", outAutomaton, "-width", "-1"},
		{"gen", "mesh", "fortunebox", "-o", outAutomaton, "-depth", "-0.5"},
		{"gen", "mesh", "fortunebox", "-o", outAutomaton, "-height", "-2"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
