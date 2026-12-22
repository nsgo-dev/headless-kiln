package meshwe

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

func TestMeshWelderAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"mig", "oxy", "robot", "spot", "portable", "plasma"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "welder",
				"-preset", preset,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshwelder %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mwldWelderResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || !doc.Helmet || !doc.Cables ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: min=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.25 {
				t.Fatalf("preset %s height too small: max=%v", preset, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s material count mismatch: glb=%d report=%d", preset, len(g.Materials), doc.Submeshes)
			}

			// Validate mesh integrity directly from builder.
			built, _, err := mwldBuildScene(mwldOptions{
				Preset: preset,
				Scale:  1.0,
				Helmet: true,
				Cables: true,
				Color:  mwldDefaultColorForPreset(preset),
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mwldBuildScene(%s): %v", preset, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("preset %s part %d attribute length mismatch", preset, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d indices not multiple of 3", preset, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %d index %d out of range %d", preset, p.MeshID, idx, nVerts)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %d non-unit normal %v (len=%f)", preset, p.MeshID, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshWelderFlagsAndColors(t *testing.T) {
	dir := t.TempDir()

	// Compare full vs -helmet=false -cables=false.
	_, repFull, err := mwldBuildScene(mwldOptions{
		Preset: "mig", Scale: 1.0, Helmet: true, Cables: true, Color: "blue", Seed: 1,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, repBare, err := mwldBuildScene(mwldOptions{
		Preset: "mig", Scale: 1.0, Helmet: false, Cables: false, Color: "blue", Seed: 1,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if repBare.Triangles >= repFull.Triangles {
		t.Fatalf("expected bare build (%d tris) < full build (%d tris)", repBare.Triangles, repFull.Triangles)
	}

	// Verify -scale doubles bounding height.
	_, repScaled, err := mwldBuildScene(mwldOptions{
		Preset: "mig", Scale: 2.0, Helmet: true, Cables: true, Color: "blue", Seed: 1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2.0 height mismatch: got %f, want %f", repScaled.BoundsMax[1], repFull.BoundsMax[1]*2.0)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled build not grounded: minY=%f", repScaled.BoundsMin[1])
	}

	// Test all color themes via plain CLI output.
	colors := []string{"blue", "red", "yellow", "industrial", "scifi"}
	for _, c := range colors {
		outPath := filepath.Join(dir, "mig-"+c+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "welder",
			"-preset", "mig",
			"-color", c,
			"-scale", "1.25",
			"-helmet=false",
			"-cables=true",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", c, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, outPath) || !strings.Contains(out, "color="+c) || !strings.Contains(out, "helmet=false") {
			t.Fatalf("unexpected plain stdout for color %s: %q", c, out)
		}
	}
}

func TestMeshWelderDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "welder", "-preset", "robot", "-seed", "42", "-out", out,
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

func TestMeshWelderUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "welder"},
		{"gen", "mesh", "welder", "extra.glb", "-out", outPath},
		{"gen", "mesh", "welder", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "welder", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "welder", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "welder", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
