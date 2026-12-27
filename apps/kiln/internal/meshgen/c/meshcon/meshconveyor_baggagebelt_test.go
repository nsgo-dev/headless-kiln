package meshcon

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

func TestMeshBaggageBeltAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"carousel", "factory", "scifi"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mbgblCommand}, []string{
				"gen", "mesh", "conveyor",
				"-style", style,
				"-length", "7.6",
				"-width", "3.0",
				"-height", "2.4",
				"-crates", "4",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh conveyor %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbgblResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Luggage != 4 || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-2.4) > 1e-2 {
				t.Fatalf("style %s height mismatch: got %f, want 2.4", style, doc.BoundsMax[1])
			}
			gotL := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotW := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotL-7.6) > 1e-2 || math.Abs(gotW-3.0) > 1e-2 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want 7.6x3.0", style, gotL, gotW)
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

			built, _, err := mbgblBuildScene(mbgblOptions{
				Style:   style,
				Length:  7.6,
				Width:   3.0,
				Height:  2.4,
				Luggage: 4,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mbgblBuildScene(%s): %v", style, err)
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

func TestMeshBaggageBeltLuggageLitAndMaterialPresets(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"carousel", "factory", "scifi"} {
		builtEmpty, repEmpty, err := mbgblBuildScene(mbgblOptions{
			Style: style, Length: 7.2, Width: 3.2, Height: 2.5, Luggage: 0, Lit: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s empty build: %v", style, err)
		}
		builtLoaded, repLoaded, err := mbgblBuildScene(mbgblOptions{
			Style: style, Length: 7.2, Width: 3.2, Height: 2.5, Luggage: 6, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s loaded build: %v", style, err)
		}
		if math.Abs(repEmpty.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s empty not grounded: min=%v", style, repEmpty.BoundsMin)
		}
		if repLoaded.Triangles <= repEmpty.Triangles {
			t.Fatalf("%s: expected loaded tris (%d) > empty tris (%d)", style, repLoaded.Triangles, repEmpty.Triangles)
		}

		// Verify -lit toggles emissive on display and warning beacon.
		countEmissive := func(parts []struct {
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
		for _, p := range builtLoaded.Drawables[0].Parts {
			litVals = append(litVals, struct {
				name string
				sum  float32
			}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
		}
		for _, p := range builtEmpty.Drawables[0].Parts {
			darkVals = append(darkVals, struct {
				name string
				sum  float32
			}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
		}
		if countEmissive(litVals) < 2 {
			t.Fatalf("%s: expected >= 2 emissive materials when -lit=true, got %d", style, countEmissive(litVals))
		}
		if countEmissive(darkVals) != 0 {
			t.Fatalf("%s: expected 0 emissive materials when -lit=false, got %d", style, countEmissive(darkVals))
		}
	}

	// Verify all material presets succeed and report the chosen preset.
	for _, matPreset := range []string{"stainless", "industrial", "painted", "titanium"} {
		_, rep, err := mbgblBuildScene(mbgblOptions{
			Style: "carousel", Length: 7.2, Width: 3.2, Height: 2.5, Luggage: 2, Lit: true, Material: matPreset, Seed: 1,
		})
		if err != nil {
			t.Fatalf("material preset %s: %v", matPreset, err)
		}
		if rep.Material != matPreset {
			t.Fatalf("material preset mismatch: got %q, want %q", rep.Material, matPreset)
		}
	}

	outPath := filepath.Join(dir, "carousel-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbgblCommand}, []string{
		"gen", "mesh", "conveyor",
		"-style", "carousel",
		"-material", "painted",
		"-crates", "0",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=carousel") ||
		!strings.Contains(out, "material=painted") || !strings.Contains(out, "luggage=0") || !strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshBaggageBeltDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbgblCommand}, []string{
			"gen", "mesh", "conveyor", "-style", "scifi", "-crates", "5", "-seed", "42", "-o", out,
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

func TestMeshBaggageBeltUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "conveyor"},
		{"gen", "mesh", "conveyor", "extra.glb", "-o", outPath},
		{"gen", "mesh", "conveyor", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "conveyor", "-material", "wood", "-o", outPath},
		{"gen", "mesh", "conveyor", "-length", "0", "-o", outPath},
		{"gen", "mesh", "conveyor", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "conveyor", "-height", "0", "-o", outPath},
		{"gen", "mesh", "conveyor", "-crates", "-1", "-o", outPath},
		{"gen", "mesh", "conveyor", "-crates", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbgblCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
