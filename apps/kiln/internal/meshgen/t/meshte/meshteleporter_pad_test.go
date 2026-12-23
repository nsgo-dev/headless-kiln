package meshte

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

func TestMeshTeleporterPadStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mtlpzStyleStarship, 8},
		{mtlpzStyleQuantum, 8},
		{mtlpzStyleArcane, 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "teleporter",
				"-preset", tc.name,
				"-finish", "default",
				"-diameter", "4.8",
				"-height", "3.8",
				"-active=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtlpzResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			built, _, err := mtlpzBuildScene(mtlpzOptions{
				Style:    tc.name,
				Material: mtlpzMatDefault,
				Diameter: 4.8,
				Height:   3.8,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mtlpzBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshTeleporterPadDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "teleporter",
			"-preset", "quantum",
			"-finish", "titanium",
			"-diameter", "5.0",
			"-height", "4.0",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("quantum run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=quantum") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// Material preset variation: titanium vs obsidian produces distinct GLBs.
	outObs := filepath.Join(dir, "obsidian.glb")
	if _, err := mtlpzWriteGLB(outObs, mtlpzOptions{
		Style: mtlpzStyleQuantum, Material: mtlpzMatObsidian, Diameter: 5.0, Height: 4.0, Lit: true, Seed: 42,
	}); err != nil {
		t.Fatalf("mtlpzWriteGLB obsidian: %v", err)
	}
	bytesObs, err := os.ReadFile(outObs)
	if err != nil {
		t.Fatalf("read obsidian: %v", err)
	}
	if bytes.Equal(bytesA, bytesObs) {
		t.Fatalf("expected distinct GLBs for titanium vs obsidian material presets")
	}

	// -lit=false removes all emissive materials cleanly.
	_, repLit, err := mtlpzBuildScene(mtlpzOptions{
		Style: mtlpzStyleArcane, Material: mtlpzMatMarble, Diameter: 4.4, Height: 3.6, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mtlpzBuildScene lit: %v", err)
	}
	_, repUnlit, err := mtlpzBuildScene(mtlpzOptions{
		Style: mtlpzStyleArcane, Material: mtlpzMatMarble, Diameter: 4.4, Height: 3.6, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mtlpzBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// Diameter and height scaling affect bounds monotonically.
	_, repSmall, err := mtlpzBuildScene(mtlpzOptions{
		Style: mtlpzStyleStarship, Material: mtlpzMatBrass, Diameter: 3.0, Height: 2.5, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mtlpzBuildScene small: %v", err)
	}
	_, repLarge, err := mtlpzBuildScene(mtlpzOptions{
		Style: mtlpzStyleStarship, Material: mtlpzMatBrass, Diameter: 8.0, Height: 6.5, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mtlpzBuildScene large: %v", err)
	}
	if repLarge.BoundsMax[0] <= repSmall.BoundsMax[0] || repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected larger diameter/height to expand bounds: small=%v large=%v", repSmall.BoundsMax, repLarge.BoundsMax)
	}
}

func TestMeshTeleporterPadValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "teleporter"}},
		{"bad_style", []string{"gen", "mesh", "teleporter", "-preset", "wormhole", "-o", out}},
		{"bad_material", []string{"gen", "mesh", "teleporter", "-preset", "starship", "-finish", "wood", "-o", out}},
		{"diameter_low", []string{"gen", "mesh", "teleporter", "-preset", "starship", "-diameter", "0.5", "-o", out}},
		{"diameter_high", []string{"gen", "mesh", "teleporter", "-preset", "starship", "-diameter", "20.0", "-o", out}},
		{"height_low", []string{"gen", "mesh", "teleporter", "-preset", "starship", "-height", "0.4", "-o", out}},
		{"height_high", []string{"gen", "mesh", "teleporter", "-preset", "starship", "-height", "25.0", "-o", out}},
		{"positional_arg", []string{"gen", "mesh", "teleporter", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("case %s unexpectedly succeeded: stdout=%s", tc.name, stdout.String())
			}
		})
	}
}

func TestMeshTeleporterPadFlagsRejectedElsewhere(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "teleporter", "-preset", "quantum", "-scale", "2", "-o", out},
		{"gen", "mesh", "teleporter", "-preset", "arcane", "-pylons", "4", "-o", out},
		{"gen", "mesh", "teleporter", "-preset", "starship", "-finish", "white", "-o", out},
		{"gen", "mesh", "teleporter", "-preset", "pad", "-diameter", "5", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
