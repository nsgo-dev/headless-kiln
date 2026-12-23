package meshsa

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

func TestMeshSandboxAllStylesJSON(t *testing.T) {
	styles := []string{msdbxStyleCanopy, msdbxStyleOctagon, msdbxStyleBoat}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sandbox",
				"-o", outPath,
				"-style", style,
				"-width", "2.2",
				"-depth", "2.2",
				"-height", "1.9",
				"-toys=true",
				"-canopy=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh sandbox %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc msdbxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || doc.Seed != 42 || !doc.Toys || !doc.Canopy {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: mats=%d verts=%d tris=%d", doc.Materials, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("expected positive canopy/mast height > 1.2m, got %v", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshSandboxMeshValidity(t *testing.T) {
	styles := []string{msdbxStyleCanopy, msdbxStyleOctagon, msdbxStyleBoat}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := msdbxBuildScene(msdbxOptions{
				style:  style,
				width:  msdbxDefaultWidth,
				depth:  msdbxDefaultDepth,
				height: msdbxDefaultHeight,
				toys:   true,
				canopy: true,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("msdbxBuildScene(%s): %v", style, err)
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

func TestMeshSandboxToysAndCanopyVariations(t *testing.T) {
	for _, style := range []string{msdbxStyleCanopy, msdbxStyleOctagon, msdbxStyleBoat} {
		t.Run(style, func(t *testing.T) {
			_, fullRep, err := msdbxBuildScene(msdbxOptions{
				style:  style,
				width:  msdbxDefaultWidth,
				depth:  msdbxDefaultDepth,
				height: msdbxDefaultHeight,
				toys:   true,
				canopy: true,
				seed:   11,
			})
			if err != nil {
				t.Fatalf("full build: %v", err)
			}

			_, noToysRep, err := msdbxBuildScene(msdbxOptions{
				style:  style,
				width:  msdbxDefaultWidth,
				depth:  msdbxDefaultDepth,
				height: msdbxDefaultHeight,
				toys:   false,
				canopy: true,
				seed:   11,
			})
			if err != nil {
				t.Fatalf("no-toys build: %v", err)
			}
			if noToysRep.Triangles >= fullRep.Triangles {
				t.Fatalf("%s: expected no-toys tris (%d) < full tris (%d)", style, noToysRep.Triangles, fullRep.Triangles)
			}
			if noToysRep.Materials >= fullRep.Materials {
				t.Fatalf("%s: expected no-toys mats (%d) < full mats (%d)", style, noToysRep.Materials, fullRep.Materials)
			}

			_, noCanopyRep, err := msdbxBuildScene(msdbxOptions{
				style:  style,
				width:  msdbxDefaultWidth,
				depth:  msdbxDefaultDepth,
				height: msdbxDefaultHeight,
				toys:   true,
				canopy: false,
				seed:   11,
			})
			if err != nil {
				t.Fatalf("no-canopy build: %v", err)
			}
			if noCanopyRep.Triangles >= fullRep.Triangles {
				t.Fatalf("%s: expected no-canopy tris (%d) < full tris (%d)", style, noCanopyRep.Triangles, fullRep.Triangles)
			}
			if style != msdbxStyleBoat && noCanopyRep.BoundsMax[1] >= fullRep.BoundsMax[1] {
				t.Fatalf("%s: expected no-canopy height (%.3f) < full height (%.3f)", style, noCanopyRep.BoundsMax[1], fullRep.BoundsMax[1])
			}

			_, bareRep, err := msdbxBuildScene(msdbxOptions{
				style:  style,
				width:  msdbxDefaultWidth,
				depth:  msdbxDefaultDepth,
				height: msdbxDefaultHeight,
				toys:   false,
				canopy: false,
				seed:   11,
			})
			if err != nil {
				t.Fatalf("bare build: %v", err)
			}
			if math.Abs(bareRep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s bare not grounded: minY=%v", style, bareRep.BoundsMin[1])
			}
			if bareRep.Triangles == 0 || bareRep.Materials < 3 {
				t.Fatalf("%s bare unexpectedly empty: tris=%d mats=%d", style, bareRep.Triangles, bareRep.Materials)
			}
		})
	}
}

func TestMeshSandboxDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "sandbox",
			"-o", out,
			"-style", "octagon",
			"-width", "2.4",
			"-depth", "2.4",
			"-height", "2.0",
			"-toys=true",
			"-canopy=true",
			"-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		text := stdout.String()
		if !strings.Contains(text, "style=octagon") || !strings.Contains(text, out) || !strings.Contains(text, "toys=true") {
			t.Fatalf("unexpected text output: %s", text)
		}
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
		t.Fatalf("expected deterministic GLB output for identical seed (lenA=%d lenB=%d)", len(rawA), len(rawB))
	}
}

func TestMeshSandboxValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "sandbox"}},
		{"positional arg", []string{"gen", "mesh", "sandbox", "-o", outPath, "extra"}},
		{"invalid style", []string{"gen", "mesh", "sandbox", "-o", outPath, "-style", "castle"}},
		{"width too small", []string{"gen", "mesh", "sandbox", "-o", outPath, "-width", "0.2"}},
		{"depth too large", []string{"gen", "mesh", "sandbox", "-o", outPath, "-depth", "25"}},
		{"height too small", []string{"gen", "mesh", "sandbox", "-o", outPath, "-height", "0.05"}},
		{"height too large", []string{"gen", "mesh", "sandbox", "-o", outPath, "-height", "10"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
