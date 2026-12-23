package meshst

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

func TestMeshStreetSweeperAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"municipal", "compact", "runway"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "streetsweeper",
				"-style", style,
				"-width", "2.6",
				"-depth", "6.2",
				"-height", "2.8",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh streetsweeper %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mstswResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Brushes || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-2.8) > 1e-2 {
				t.Fatalf("style %s height mismatch: got %f, want 2.8", style, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-2.6) > 1e-2 || math.Abs(gotD-6.2) > 1e-2 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want 2.6x6.2", style, gotW, gotD)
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

			built, _, err := mstswBuildScene(mstswOptions{
				Style:   style,
				Width:   2.6,
				Depth:   6.2,
				Height:  2.8,
				Brushes: true,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mstswBuildScene(%s): %v", style, err)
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

func TestMeshStreetSweeperBrushesAndLitVariations(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"municipal", "compact", "runway"} {
		builtDeployed, repDeployed, err := mstswBuildScene(mstswOptions{
			Style: style, Width: 2.5, Depth: 6.4, Height: 2.9, Brushes: true, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s deployed build: %v", style, err)
		}
		builtStowed, repStowed, err := mstswBuildScene(mstswOptions{
			Style: style, Width: 2.5, Depth: 6.4, Height: 2.9, Brushes: false, Lit: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s stowed build: %v", style, err)
		}
		if math.Abs(repStowed.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s stowed not grounded: min=%v", style, repStowed.BoundsMin)
		}
		if (style == "municipal" || style == "compact") && repStowed.Triangles >= repDeployed.Triangles {
			t.Fatalf("%s: expected stowed tris (%d) < deployed tris (%d)", style, repStowed.Triangles, repDeployed.Triangles)
		}

		// Verify bristle positions change when brushes are deployed vs stowed.
		var depMinY, stowMinY float64 = math.Inf(1), math.Inf(1)
		for _, p := range builtDeployed.Drawables[0].Parts {
			if p.Material.Name == "streetsweeper_bristle" {
				for _, v := range p.Mesh.Positions {
					if float64(v.Y) < depMinY {
						depMinY = float64(v.Y)
					}
				}
			}
		}
		for _, p := range builtStowed.Drawables[0].Parts {
			if p.Material.Name == "streetsweeper_bristle" {
				for _, v := range p.Mesh.Positions {
					if float64(v.Y) < stowMinY {
						stowMinY = float64(v.Y)
					}
				}
			}
		}
		if depMinY > 1e-3 {
			t.Fatalf("%s: deployed bristles should rest near y=0, got %f", style, depMinY)
		}
		if stowMinY <= depMinY+0.05 {
			t.Fatalf("%s: expected stowed bristles (%f) higher than deployed (%f)", style, stowMinY, depMinY)
		}

		// Verify -lit toggles emissive on headlights, taillights, and beacon.
		emissiveCount := func(parts []struct {
			name string
			sum  float32
		}) int {
			n := 0
			for _, p := range parts {
				if p.sum > 0.1 {
					n++
				}
			}
			return n
		}
		var litVals, darkVals []struct {
			name string
			sum  float32
		}
		for _, p := range builtDeployed.Drawables[0].Parts {
			litVals = append(litVals, struct {
				name string
				sum  float32
			}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
		}
		for _, p := range builtStowed.Drawables[0].Parts {
			darkVals = append(darkVals, struct {
				name string
				sum  float32
			}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
		}
		if emissiveCount(litVals) < 3 {
			t.Fatalf("%s: expected >= 3 emissive materials when -lit=true, got %d", style, emissiveCount(litVals))
		}
		if emissiveCount(darkVals) != 0 {
			t.Fatalf("%s: expected 0 emissive materials when -lit=false, got %d", style, emissiveCount(darkVals))
		}
	}

	outPath := filepath.Join(dir, "municipal-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "streetsweeper",
		"-style", "municipal",
		"-brushes=false",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=municipal") ||
		!strings.Contains(out, "brushes=false") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshStreetSweeperDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "streetsweeper", "-style", "runway", "-seed", "42", "-o", out,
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

func TestMeshStreetSweeperUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "streetsweeper"},
		{"gen", "mesh", "streetsweeper", "extra.glb", "-o", outPath},
		{"gen", "mesh", "streetsweeper", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "streetsweeper", "-width", "0", "-o", outPath},
		{"gen", "mesh", "streetsweeper", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "streetsweeper", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
