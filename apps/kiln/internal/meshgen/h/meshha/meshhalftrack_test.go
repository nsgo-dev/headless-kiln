package meshha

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

func TestMeshHalfTrackAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"transport", 10},
		{"recon", 10},
		{"antiair", 10},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "halftrack",
				"-style", tc.name,
				"-turret", "25",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh halftrack %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhlftResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Turret != 25 || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.8 {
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

			built, _, err := mhlftBuild(mhlftOptions{
				Style:  tc.name,
				Turret: 25,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhlftBuild %s: %v", tc.name, err)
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
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite uv %v", tc.name, part.Material.Name, uv)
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

func TestMeshHalfTrackDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "halftrack", "-style", "transport", "-seed", seed, "-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s exit %d: %s", seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=transport") {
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

func TestMeshHalfTrackTurretAndLitVariations(t *testing.T) {
	builtFwdLit, repFwdLit, err := mhlftBuild(mhlftOptions{
		Style:  "antiair",
		Width:  2.6,
		Depth:  7.0,
		Height: 3.0,
		Turret: 0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mhlftBuild forward lit: %v", err)
	}
	builtSideDark, repSideDark, err := mhlftBuild(mhlftOptions{
		Style:  "antiair",
		Width:  2.6,
		Depth:  7.0,
		Height: 3.0,
		Turret: 90,
		Lit:    false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mhlftBuild side dark: %v", err)
	}

	// Rotating the quad AA turret by 90 degrees swings the long barrels out along +X, expanding X bounds.
	if repSideDark.BoundsMax[0] <= repFwdLit.BoundsMax[0]+0.2 {
		t.Fatalf("expected -turret 90 to widen +X bounds (fwd=%v, side=%v)", repFwdLit.BoundsMax[0], repSideDark.BoundsMax[0])
	}
	if repFwdLit.BoundsMax[1] < 2.5 {
		t.Fatalf("expected scaled height >= 2.5m, got %v", repFwdLit.BoundsMax[1])
	}

	emissiveCount := 0
	for _, p := range builtFwdLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			emissiveCount++
		}
	}
	if emissiveCount < 2 {
		t.Fatalf("expected at least 2 emissive materials (headlight & taillight) when -lit=true, got %d", emissiveCount)
	}

	for _, p := range builtSideDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", p.Material.Emissive, p.Material.Name)
		}
	}
}

func TestMeshHalfTrackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "halftrack"}},
		{"positional arg", []string{"gen", "mesh", "halftrack", "-o", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "halftrack", "-style", "hovertank", "-o", out}},
		{"width too small", []string{"gen", "mesh", "halftrack", "-width", "0.2", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "halftrack", "-depth", "25", "-o", out}},
		{"height too small", []string{"gen", "mesh", "halftrack", "-height", "0.5", "-o", out}},
		{"turret below min", []string{"gen", "mesh", "halftrack", "-turret", "-200", "-o", out}},
		{"turret above max", []string{"gen", "mesh", "halftrack", "-turret", "200", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
