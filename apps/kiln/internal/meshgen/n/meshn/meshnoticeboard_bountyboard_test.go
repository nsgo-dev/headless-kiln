package meshn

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

func TestMeshBountyBoardAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"medieval", 8},
		{"western", 8},
		{"cyberpunk", 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mbnbCommand}, []string{
				"gen", "mesh", "noticeboard",
				"-style", tc.name,
				"-notices", "8",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh noticeboard %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbnbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Notices != 8 || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mbnbBuild(mbnbOptions{
				Style:   tc.name,
				Notices: 8,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mbnbBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshBountyBoardDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mbnbCommand}, []string{
			"gen", "mesh", "noticeboard", "-style", "medieval", "-notices", "9", "-seed", seed, "-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s exit %d: %s", seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=medieval") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	run(outA, "17")
	run(outB, "17")
	run(outC, "99")

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("same seed produced non-identical GLBs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLBs")
	}
}

func TestMeshBountyBoardOptionsAndLitToggle(t *testing.T) {
	builtLit, repLit, err := mbnbBuild(mbnbOptions{
		Style:   "cyberpunk",
		Width:   2.2,
		Depth:   0.85,
		Height:  2.7,
		Notices: 12,
		Lit:     true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("mbnbBuild lit: %v", err)
	}
	builtDark, repDark, err := mbnbBuild(mbnbOptions{
		Style:   "cyberpunk",
		Width:   2.2,
		Depth:   0.85,
		Height:  2.7,
		Notices: 0,
		Lit:     false,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("mbnbBuild dark: %v", err)
	}

	if repLit.Triangles <= repDark.Triangles {
		t.Fatalf("expected 12 notices to have more triangles than 0 notices (%d vs %d)", repLit.Triangles, repDark.Triangles)
	}
	if repLit.BoundsMax[1] < 2.65 {
		t.Fatalf("expected custom height ~2.7m, got %v", repLit.BoundsMax[1])
	}

	hasEmissiveLit := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			hasEmissiveLit = true
		}
	}
	if !hasEmissiveLit {
		t.Fatalf("expected emissive material when -lit=true")
	}

	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", p.Material.Emissive, p.Material.Name)
		}
	}
}

func TestMeshBountyBoardUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "noticeboard"}},
		{"positional arg", []string{"gen", "mesh", "noticeboard", "-o", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "noticeboard", "-style", "steampunk", "-o", out}},
		{"width too small", []string{"gen", "mesh", "noticeboard", "-width", "0.1", "-o", out}},
		{"height too large", []string{"gen", "mesh", "noticeboard", "-height", "25", "-o", out}},
		{"notices negative", []string{"gen", "mesh", "noticeboard", "-notices", "-1", "-o", out}},
		{"notices too high", []string{"gen", "mesh", "noticeboard", "-notices", "99", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mbnbCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
