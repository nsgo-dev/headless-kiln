package meshta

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

func TestMeshTankTruckAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"fuel", "aviation", "water"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "tanktruck",
				"-style", style,
				"-width", "2.6",
				"-depth", "10.8",
				"-height", "3.6",
				"-hatches", "4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh tanktruck %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mtnktResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Hatches != 4 || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-3.6) > 1e-2 {
				t.Fatalf("style %s height mismatch: got %f, want 3.6", style, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-2.6) > 1e-2 || math.Abs(gotD-10.8) > 1e-2 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want 2.6x10.8", style, gotW, gotD)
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

			// Validate mesh integrity directly from builder.
			built, _, err := mtnktBuildScene(mtnktOptions{
				Style:   style,
				Width:   2.6,
				Depth:   10.8,
				Height:  3.6,
				Hatches: 4,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mtnktBuildScene(%s): %v", style, err)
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
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite uv %v", style, p.MeshID, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", style, p.MeshID, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshTankTruckHatchesLitAndPlainOutput(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"fuel", "aviation", "water"} {
		_, repTwo, err := mtnktBuildScene(mtnktOptions{
			Style: style, Width: 2.6, Depth: 10.8, Height: 3.6, Hatches: 2, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s 2-hatch build: %v", style, err)
		}
		_, repFive, err := mtnktBuildScene(mtnktOptions{
			Style: style, Width: 2.6, Depth: 10.8, Height: 3.6, Hatches: 5, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s 5-hatch build: %v", style, err)
		}
		if repFive.Triangles <= repTwo.Triangles {
			t.Fatalf("%s: expected 5-hatch build (%d tris) > 2-hatch build (%d tris)", style, repFive.Triangles, repTwo.Triangles)
		}

		builtLit, repLit, err := mtnktBuildScene(mtnktOptions{
			Style: style, Width: 2.6, Depth: 10.8, Height: 3.6, Hatches: 4, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		builtDark, repDark, err := mtnktBuildScene(mtnktOptions{
			Style: style, Width: 2.6, Depth: 10.8, Height: 3.6, Hatches: 4, Lit: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if repDark.Triangles >= repLit.Triangles {
			t.Fatalf("%s: expected unlit build (%d tris) < lit build (%d tris)", style, repDark.Triangles, repLit.Triangles)
		}

		litEmissiveCount := 0
		for _, p := range builtLit.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				litEmissiveCount++
			}
		}
		darkEmissiveCount := 0
		for _, p := range builtDark.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				darkEmissiveCount++
			}
		}
		if litEmissiveCount < 3 || darkEmissiveCount != 0 {
			t.Fatalf("%s: unexpected emissive material counts: lit=%d (want >=3), dark=%d (want 0)", style, litEmissiveCount, darkEmissiveCount)
		}
	}

	outPath := filepath.Join(dir, "fuel-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tanktruck",
		"-style", "fuel",
		"-hatches", "3",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=fuel") || !strings.Contains(out, "hatches=3") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshTankTruckDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "tanktruck", "-style", "aviation", "-hatches", "4", "-lit=true", "-seed", "42", "-o", out,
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

func TestMeshTankTruckUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tanktruck"},
		{"gen", "mesh", "tanktruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-width", "0", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-height", "0", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-hatches", "1", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-hatches", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
