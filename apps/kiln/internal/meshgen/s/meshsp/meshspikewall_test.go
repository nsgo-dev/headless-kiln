package meshsp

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

func TestMeshSpikeWallStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"floor", "crusher", "barricade"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "spikewall",
				"-style", style,
				"-extend", "1.0",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh spikewall %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mskwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", style, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", style, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mskwBuild(mskwOptions{
				Style:  style,
				Extend: 1.0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mskwBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %d mismatched attribute lengths", style, pi)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid index count %d", style, pi, len(part.Mesh.Indices))
					}
					for vi, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s part %d vert %d non-finite position %v", style, pi, vi, p)
						}
					}
					for vi, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d vert %d non-unit normal %v (len=%v)", style, pi, vi, n, l)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %d index %d out of range (%d)", style, pi, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSpikeWallExtendAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Identical invocations must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "spikewall",
			"-style", "crusher",
			"-width", "2.8",
			"-depth", "2.0",
			"-height", "2.7",
			"-extend", "0.75",
			"-rows", "3",
			"-cols", "5",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=crusher") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("gen mesh spikewall output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Floor trap: extend=1 must rise significantly higher than extend=0.
	_, floorRetracted, err := mskwBuild(mskwOptions{Style: "floor", Extend: 0.0, Seed: 7})
	if err != nil {
		t.Fatalf("floor retracted: %v", err)
	}
	_, floorExtended, err := mskwBuild(mskwOptions{Style: "floor", Extend: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("floor extended: %v", err)
	}
	if floorExtended.BoundsMax[1] <= floorRetracted.BoundsMax[1]+0.30 {
		t.Fatalf("expected floor extended height (%v) > retracted (%v) + 0.30", floorExtended.BoundsMax[1], floorRetracted.BoundsMax[1])
	}

	// Crusher wall: extend=1 must project further along +Z than extend=0.
	_, crusherRetracted, err := mskwBuild(mskwOptions{Style: "crusher", Extend: 0.0, Seed: 7})
	if err != nil {
		t.Fatalf("crusher retracted: %v", err)
	}
	_, crusherExtended, err := mskwBuild(mskwOptions{Style: "crusher", Extend: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("crusher extended: %v", err)
	}
	if crusherExtended.BoundsMax[2] <= crusherRetracted.BoundsMax[2]+0.30 {
		t.Fatalf("expected crusher extended maxZ (%v) > retracted (%v) + 0.30", crusherExtended.BoundsMax[2], crusherRetracted.BoundsMax[2])
	}

	// Barricade: extend=1 must reach higher than extend=0.
	_, barRetracted, err := mskwBuild(mskwOptions{Style: "barricade", Extend: 0.0, Seed: 7})
	if err != nil {
		t.Fatalf("barricade retracted: %v", err)
	}
	_, barExtended, err := mskwBuild(mskwOptions{Style: "barricade", Extend: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("barricade extended: %v", err)
	}
	if barExtended.BoundsMax[1] <= barRetracted.BoundsMax[1]+0.15 {
		t.Fatalf("expected barricade extended maxY (%v) > retracted (%v) + 0.15", barExtended.BoundsMax[1], barRetracted.BoundsMax[1])
	}
}

func TestMeshSpikeWallUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spikewall"},
		{"gen", "mesh", "spikewall", "extra.glb", "-o", outPath},
		{"gen", "mesh", "spikewall", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "spikewall", "-width", "0", "-o", outPath},
		{"gen", "mesh", "spikewall", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "spikewall", "-height", "0", "-o", outPath},
		{"gen", "mesh", "spikewall", "-extend", "-0.1", "-o", outPath},
		{"gen", "mesh", "spikewall", "-extend", "1.2", "-o", outPath},
		{"gen", "mesh", "spikewall", "-rows", "0", "-o", outPath},
		{"gen", "mesh", "spikewall", "-cols", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
