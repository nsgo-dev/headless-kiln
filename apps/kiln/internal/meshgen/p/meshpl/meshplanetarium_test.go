package meshpl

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

func TestMeshPlanetariumAllStylesJSON(t *testing.T) {
	styles := []string{mplntStyleZeiss, mplntStyleCompact, mplntStyleScifi}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "planetarium",
				"-o", outPath,
				"-style", style,
				"-width", "2.6",
				"-depth", "2.5",
				"-height", "3.4",
				"-tilt", "40",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh planetarium %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mplntResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || doc.Seed != 42 || !doc.Lit || math.Abs(doc.Tilt-40) > 1e-6 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: mats=%d verts=%d tris=%d", doc.Materials, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected positive height > 1.0m, got %v", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 6 {
				t.Fatalf("decoded materials = %d, want 6", len(parsed.Materials))
			}
		})
	}
}

func TestMeshPlanetariumMeshValidity(t *testing.T) {
	styles := []string{mplntStyleZeiss, mplntStyleCompact, mplntStyleScifi}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mplntBuildScene(mplntOptions{
				style:  style,
				width:  mplntDefaultWidth,
				depth:  mplntDefaultDepth,
				height: mplntDefaultHeight,
				tilt:   35,
				lit:    true,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mplntBuildScene(%s): %v", style, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", style)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part mesh %q: verts=%d indices=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %q", p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex %d in %q: %+v", i, p.Material.Name, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal %d in %q: len=%v", i, p.Material.Name, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv %d in %q: %+v", i, p.Material.Name, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range (%d >= %d) in %q", i, idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshPlanetariumDeterminismTiltAndLit(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "planetarium",
			"-o", out,
			"-style", "zeiss",
			"-tilt", "45",
			"-lit=true",
			"-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=zeiss") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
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
		t.Fatalf("determinism failed: %d bytes vs %d bytes", len(bytesA), len(bytesB))
	}

	// Tilt variation: tilting the Zeiss dumbbell from 0 deg (vertical) to 75 deg lowers max Y and expands Z depth.
	_, repVertical, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleZeiss,
		width:  mplntDefaultWidth,
		depth:  mplntDefaultDepth,
		height: mplntDefaultHeight,
		tilt:   0,
		lit:    true,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("vertical build: %v", err)
	}
	_, repTilted, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleZeiss,
		width:  mplntDefaultWidth,
		depth:  mplntDefaultDepth,
		height: mplntDefaultHeight,
		tilt:   75,
		lit:    true,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("tilted build: %v", err)
	}
	if repTilted.BoundsMax[1] >= repVertical.BoundsMax[1]-0.2 {
		t.Fatalf("expected 75-deg tilt to lower dumbbell maxY: vertical=%v tilted=%v", repVertical.BoundsMax[1], repTilted.BoundsMax[1])
	}
	depthVert := repVertical.BoundsMax[2] - repVertical.BoundsMin[2]
	depthTilt := repTilted.BoundsMax[2] - repTilted.BoundsMin[2]
	if depthTilt <= depthVert+0.2 {
		t.Fatalf("expected 75-deg tilt to increase Z span: vertical=%v tilted=%v", depthVert, depthTilt)
	}

	// Lit vs unlit variation: optics emissive must be non-zero when lit and zero when unlit.
	builtLit, _, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleScifi,
		width:  mplntDefaultWidth,
		depth:  mplntDefaultDepth,
		height: mplntDefaultHeight,
		tilt:   30,
		lit:    true,
		seed:   3,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleScifi,
		width:  mplntDefaultWidth,
		depth:  mplntDefaultDepth,
		height: mplntDefaultHeight,
		tilt:   30,
		lit:    false,
		seed:   3,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	var litGlow, darkGlow float32
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "planetarium_optics" {
			litGlow = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "planetarium_optics" {
			darkGlow = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litGlow <= 0.5 {
		t.Fatalf("expected positive emissive when -lit=true, got %v", litGlow)
	}
	if darkGlow != 0 {
		t.Fatalf("expected zero emissive when -lit=false, got %v", darkGlow)
	}

	// Scaling: doubling width, depth, height doubles overall bounds height.
	_, rep1, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleCompact,
		width:  mplntDefaultWidth,
		depth:  mplntDefaultDepth,
		height: mplntDefaultHeight,
		tilt:   25,
		lit:    true,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mplntBuildScene(mplntOptions{
		style:  mplntStyleCompact,
		width:  mplntDefaultWidth * 2,
		depth:  mplntDefaultDepth * 2,
		height: mplntDefaultHeight * 2,
		tilt:   25,
		lit:    true,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-3 {
		t.Fatalf("doubled dimensions height = %v, want 2*%v", h2, h1)
	}
}

func TestMeshPlanetariumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "planetarium"},
		{"gen", "mesh", "planetarium", "extra.glb", "-o", outPath},
		{"gen", "mesh", "planetarium", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "planetarium", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "planetarium", "-width", "25", "-o", outPath},
		{"gen", "mesh", "planetarium", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "planetarium", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "planetarium", "-tilt", "-5", "-o", outPath},
		{"gen", "mesh", "planetarium", "-tilt", "95", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
