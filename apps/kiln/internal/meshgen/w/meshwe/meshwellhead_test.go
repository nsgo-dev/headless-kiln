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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshWellheadAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := map[string]*clikit.Command{"oil": MeshwellheadCommand, "geothermal": MeshwellheadCommand, "mineshaft": MineshaftCommand}

	for style, command := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			_, kind, _ := strings.Cut(command.Name, "mesh")
			if code := clikit.Run([]*clikit.Command{command}, []string{
				"gen", "mesh", kind,
				"-style", style,
				"-width", "2.8",
				"-depth", "2.6",
				"-height", "3.6",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh wellhead %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mwlhResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Cage ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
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
			if math.Abs(gotW-2.8) > 1e-2 || math.Abs(gotD-2.6) > 1e-2 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want 2.8x2.6", style, gotW, gotD)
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
			built, _, err := mwlhBuildScene(mwlhOptions{
				Style:  style,
				Width:  2.8,
				Depth:  2.6,
				Height: 3.6,
				Cage:   true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mwlhBuildScene(%s): %v", style, err)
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
				}
			}
		})
	}
}

func TestMeshWellheadCageToggleAndPlainOutput(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"oil", "geothermal", "mineshaft"} {
		_, repFull, err := mwlhBuildScene(mwlhOptions{
			Style: style, Width: 2.6, Depth: 2.6, Height: 3.4, Cage: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s full build: %v", style, err)
		}
		_, repBare, err := mwlhBuildScene(mwlhOptions{
			Style: style, Width: 2.6, Depth: 2.6, Height: 3.4, Cage: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s bare build: %v", style, err)
		}
		if repBare.Triangles >= repFull.Triangles {
			t.Fatalf("%s: expected bare build (%d tris) < full build (%d tris)", style, repBare.Triangles, repFull.Triangles)
		}
	}

	outPath := filepath.Join(dir, "oil-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wellhead",
		"-style", "oil",
		"-cage=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=oil") || !strings.Contains(out, "cage=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshWellheadDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "wellhead", "-style", "geothermal", "-seed", "42", "-o", out,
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

func TestMeshWellheadUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wellhead"},
		{"gen", "mesh", "wellhead", "extra.glb", "-o", outPath},
		{"gen", "mesh", "wellhead", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "wellhead", "-style", "mineshaft", "-o", outPath}, // now a style of miningrig
		{"gen", "mesh", "wellhead", "-width", "0", "-o", outPath},
		{"gen", "mesh", "wellhead", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "wellhead", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
