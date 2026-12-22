package meshe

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

func TestMeshExitSignAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"american", "runningman", "scifi"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "exitsign",
				"-style", style,
				"-mount", "ceiling",
				"-arrow", "both",
				"-width", "0.42",
				"-depth", "0.12",
				"-height", "0.26",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshexitsign %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mextsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Mount != "ceiling" || doc.Arrow != "both" ||
				!doc.Lit || !doc.Lamps ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-0.26) > 1e-3 {
				t.Fatalf("style %s height mismatch: got %f, want 0.26", style, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-0.42) > 1e-3 || math.Abs(gotD-0.12) > 1e-3 {
				t.Fatalf("style %s footprint mismatch: got %.4fx%.4f, want 0.42x0.12", style, gotW, gotD)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mextsBuildScene(mextsOptions{
				Style:    style,
				Mount:    "ceiling",
				Arrow:    "both",
				Material: "auto",
				Width:    0.42,
				Depth:    0.12,
				Height:   0.26,
				Lit:      true,
				Lamps:    true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mextsBuildScene(%s): %v", style, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", style, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", style, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", style, p.MeshID, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", style, p.MeshID, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite UV %v", style, p.MeshID, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshExitSignMountsLampsLitAndMaterials(t *testing.T) {
	dir := t.TempDir()

	for _, mount := range []string{"ceiling", "wall", "chain"} {
		_, rep, err := mextsBuildScene(mextsOptions{
			Style: "american", Mount: mount, Arrow: "left", Material: "black",
			Width: 0.36, Depth: 0.10, Height: 0.24, Lit: true, Lamps: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("mount %s build failed: %v", mount, err)
		}
		if rep.Triangles <= 0 || math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("mount %s invalid geometry: %+v", mount, rep)
		}
	}

	for _, style := range []string{"american", "runningman", "scifi"} {
		builtLit, repLit, err := mextsBuildScene(mextsOptions{
			Style: style, Mount: "chain", Arrow: "right", Material: "auto",
			Width: 0.36, Depth: 0.10, Height: 0.24, Lit: true, Lamps: true, Seed: 5,
		})
		if err != nil {
			t.Fatalf("%s lit+lamps build: %v", style, err)
		}
		builtDark, repDark, err := mextsBuildScene(mextsOptions{
			Style: style, Mount: "chain", Arrow: "none", Material: "aluminum",
			Width: 0.36, Depth: 0.10, Height: 0.24, Lit: false, Lamps: false, Seed: 5,
		})
		if err != nil {
			t.Fatalf("%s dark+nolamps build: %v", style, err)
		}
		if repDark.Triangles >= repLit.Triangles {
			t.Fatalf("%s: expected nolamps/noarrow tris (%d) < lamps+arrow tris (%d)", style, repDark.Triangles, repLit.Triangles)
		}

		mextsCountEmissive := func(partsLen int, getEmissive func(int) float32) int {
			n := 0
			for i := 0; i < partsLen; i++ {
				if getEmissive(i) > 0.1 {
					n++
				}
			}
			return n
		}
		litParts := builtLit.Drawables[0].Parts
		darkParts := builtDark.Drawables[0].Parts
		litCount := mextsCountEmissive(len(litParts), func(i int) float32 {
			e := litParts[i].Material.Emissive
			return e.X + e.Y + e.Z
		})
		darkCount := mextsCountEmissive(len(darkParts), func(i int) float32 {
			e := darkParts[i].Material.Emissive
			return e.X + e.Y + e.Z
		})
		if litCount < 3 {
			t.Fatalf("%s: expected >= 3 emissive materials when -lit=true, got %d", style, litCount)
		}
		if darkCount != 0 {
			t.Fatalf("%s: expected 0 emissive materials when -lit=false, got %d", style, darkCount)
		}
	}

	outPath := filepath.Join(dir, "runningman-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "exitsign",
		"-style", "runningman",
		"-mount", "wall",
		"-arrow", "left",
		"-material", "industrial",
		"-lit=false",
		"-lamps=false",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=runningman") ||
		!strings.Contains(out, "mount=wall") || !strings.Contains(out, "lit=false") ||
		!strings.Contains(out, "lamps=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshExitSignDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "exitsign", "-style", "scifi", "-mount", "chain", "-seed", "42", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %s", out, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical flags and seed")
	}
}

func TestMeshExitSignUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "exitsign"},
		{"gen", "mesh", "exitsign", "extra.glb", "-out", outPath},
		{"gen", "mesh", "exitsign", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "exitsign", "-mount", "roof", "-out", outPath},
		{"gen", "mesh", "exitsign", "-arrow", "up", "-out", outPath},
		{"gen", "mesh", "exitsign", "-material", "wood", "-out", outPath},
		{"gen", "mesh", "exitsign", "-width", "0", "-out", outPath},
		{"gen", "mesh", "exitsign", "-depth", "-0.1", "-out", outPath},
		{"gen", "mesh", "exitsign", "-height", "0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
