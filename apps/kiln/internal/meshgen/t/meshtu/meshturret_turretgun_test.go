package meshtu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshTurretGunAllStylesJSON(t *testing.T) {
	styles := []string{mtgnStyleSentry, mtgnStyleAutocannon, mtgnStylePlasma}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mtgnCommand}, []string{
				"gen", "mesh", "turret",
				"-o", outPath,
				"-type", style,
				"-width", "1.2",
				"-depth", "1.4",
				"-height", "1.5",
				"-yaw", "25",
				"-elev", "12",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh turret %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mtgnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || doc.Seed != 42 || math.Abs(doc.Yaw-25) > 1e-6 || math.Abs(doc.Pitch-12) > 1e-6 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: mats=%d verts=%d tris=%d", doc.Materials, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive height > 0.5m, got %v", doc.BoundsMax[1])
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

func TestMeshTurretGunMeshValidity(t *testing.T) {
	styles := []string{mtgnStyleSentry, mtgnStyleAutocannon, mtgnStylePlasma}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mtgnBuildScene(mtgnOptions{
				style:  style,
				width:  mtgnDefaultWidth,
				depth:  mtgnDefaultDepth,
				height: mtgnDefaultHeight,
				yaw:    -35,
				pitch:  18,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mtgnBuildScene(%s): %v", style, err)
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

func TestMeshTurretGunDeterminismAndArticulation(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mtgnCommand}, []string{
			"gen", "mesh", "turret",
			"-o", out,
			"-type", "autocannon",
			"-yaw", "15",
			"-elev", "10",
			"-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "type=autocannon") || !strings.Contains(stdout.String(), out) {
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

	// Dimensions scaling: doubling width, depth, height doubles overall bounds height.
	_, rep1, err := mtgnBuildScene(mtgnOptions{
		style:  mtgnStylePlasma,
		width:  mtgnDefaultWidth,
		depth:  mtgnDefaultDepth,
		height: mtgnDefaultHeight,
		yaw:    0,
		pitch:  0,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mtgnBuildScene(mtgnOptions{
		style:  mtgnStylePlasma,
		width:  mtgnDefaultWidth * 2,
		depth:  mtgnDefaultDepth * 2,
		height: mtgnDefaultHeight * 2,
		yaw:    0,
		pitch:  0,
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

	// Pitch articulation: elevating pitch raises max Y of the turret.
	_, repFlat, err := mtgnBuildScene(mtgnOptions{
		style:  mtgnStyleSentry,
		width:  mtgnDefaultWidth,
		depth:  mtgnDefaultDepth,
		height: mtgnDefaultHeight,
		yaw:    0,
		pitch:  0,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("flat pitch: %v", err)
	}
	_, repUp, err := mtgnBuildScene(mtgnOptions{
		style:  mtgnStyleSentry,
		width:  mtgnDefaultWidth,
		depth:  mtgnDefaultDepth,
		height: mtgnDefaultHeight,
		yaw:    0,
		pitch:  40,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("elevated pitch: %v", err)
	}
	if repUp.BoundsMax[1] <= repFlat.BoundsMax[1]+0.05 {
		t.Fatalf("expected higher maxY at pitch=40 (%v) than pitch=0 (%v)", repUp.BoundsMax[1], repFlat.BoundsMax[1])
	}

	// Distinct armor base colors across the three styles.
	seen := make(map[[3]float32]string)
	for _, st := range []string{mtgnStyleSentry, mtgnStyleAutocannon, mtgnStylePlasma} {
		built, _, err := mtgnBuildScene(mtgnOptions{
			style:  st,
			width:  mtgnDefaultWidth,
			depth:  mtgnDefaultDepth,
			height: mtgnDefaultHeight,
			seed:   1,
		})
		if err != nil {
			t.Fatalf("style %s: %v", st, err)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{bc.X, bc.Y, bc.Z}
		if prev, ok := seen[key]; ok {
			t.Fatalf("style %s shares identical armor color with %s", st, prev)
		}
		seen[key] = st
	}
}

func TestMeshTurretGunUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "turret"},
		{"gen", "mesh", "turret", "extra.glb", "-o", outPath},
		{"gen", "mesh", "turret", "-o", outPath, "-type", "unknown"},
		{"gen", "mesh", "turret", "-o", outPath, "-width", "0"},
		{"gen", "mesh", "turret", "-o", outPath, "-depth", "-1"},
		{"gen", "mesh", "turret", "-o", outPath, "-height", "25"},
		{"gen", "mesh", "turret", "-o", outPath, "-yaw", "190"},
		{"gen", "mesh", "turret", "-o", outPath, "-elev", "60"},
		{"gen", "mesh", "turret", "-o", outPath, "-elev", "-30"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mtgnCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
