package meshre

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

func TestMeshReactorCoreStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mrctcStyleWarp, 9},
		{mrctcStyleTokamak, 9},
		{mrctcStyleFission, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "reactorcore",
				"-style", tc.name,
				"-lit=true",
				"-catwalk=true",
				"-material", "titanium",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrctcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive || !doc.Catwalk {
				t.Fatalf("style %s expected lit=true, hasEmissive=true, catwalk=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s: materials list len=%d, want %d", tc.name, len(doc.Materials), doc.Submeshes)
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

			built, _, err := mrctcBuildScene(mrctcOptions{
				Style:    tc.name,
				Catwalk:  true,
				Lit:      true,
				Material: mrctcMatTitanium,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mrctcBuildScene(%s): %v", tc.name, err)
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

func TestMeshReactorCoreDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "reactorcore",
			"-style", "tokamak",
			"-diameter", "10.5",
			"-height", "6.8",
			"-coils", "12",
			"-pipes", "6",
			"-material", "copper",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("tokamak run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=tokamak") {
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

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	for _, style := range []string{mrctcStyleWarp, mrctcStyleTokamak, mrctcStyleFission} {
		_, repLit, err := mrctcBuildScene(mrctcOptions{
			Style: style, Catwalk: true, Lit: true, Material: mrctcMatTitanium, Seed: 5,
		})
		if err != nil {
			t.Fatalf("mrctcBuildScene(%s lit): %v", style, err)
		}
		_, repUnlit, err := mrctcBuildScene(mrctcOptions{
			Style: style, Catwalk: true, Lit: false, Material: mrctcMatTitanium, Seed: 5,
		})
		if err != nil {
			t.Fatalf("mrctcBuildScene(%s unlit): %v", style, err)
		}
		if !repLit.HasEmissive || repUnlit.HasEmissive {
			t.Fatalf("style %s: expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", style, repLit.HasEmissive, repUnlit.HasEmissive)
		}
	}

	// -catwalk variation: disabling catwalk reduces triangle count.
	_, repWithCat, err := mrctcBuildScene(mrctcOptions{
		Style: mrctcStyleFission, Catwalk: true, Lit: true, Material: mrctcMatIndustrial, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mrctcBuildScene with catwalk: %v", err)
	}
	_, repNoCat, err := mrctcBuildScene(mrctcOptions{
		Style: mrctcStyleFission, Catwalk: false, Lit: true, Material: mrctcMatIndustrial, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mrctcBuildScene without catwalk: %v", err)
	}
	if repNoCat.Triangles >= repWithCat.Triangles {
		t.Fatalf("expected fewer triangles without catwalk: with=%d without=%d", repWithCat.Triangles, repNoCat.Triangles)
	}

	// -material presets: all presets produce valid distinct outputs.
	presets := []string{mrctcMatTitanium, mrctcMatIndustrial, mrctcMatCopper, mrctcMatCeramic, mrctcMatWeathered}
	var prev []byte
	for _, preset := range presets {
		outP := filepath.Join(dir, "mat_"+preset+".glb")
		if _, err := mrctcWriteGLB(outP, mrctcOptions{
			Style: mrctcStyleWarp, Catwalk: true, Lit: true, Material: preset, Seed: 9,
		}); err != nil {
			t.Fatalf("mrctcWriteGLB(material=%s): %v", preset, err)
		}
		cur, err := os.ReadFile(outP)
		if err != nil {
			t.Fatalf("read %s: %v", outP, err)
		}
		if prev != nil && bytes.Equal(prev, cur) {
			t.Fatalf("expected distinct GLB bytes for material preset %s", preset)
		}
		prev = cur
	}
}

func TestMeshReactorCoreUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "reactorcore"},
		{"gen", "mesh", "reactorcore", "extra.glb", "-out", out},
		{"gen", "mesh", "reactorcore", "-style", "unknown", "-out", out},
		{"gen", "mesh", "reactorcore", "-material", "wood", "-out", out},
		{"gen", "mesh", "reactorcore", "-diameter", "1.0", "-out", out},
		{"gen", "mesh", "reactorcore", "-diameter", "30.0", "-out", out},
		{"gen", "mesh", "reactorcore", "-height", "1.5", "-out", out},
		{"gen", "mesh", "reactorcore", "-height", "50.0", "-out", out},
		{"gen", "mesh", "reactorcore", "-coils", "1", "-out", out},
		{"gen", "mesh", "reactorcore", "-coils", "20", "-out", out},
		{"gen", "mesh", "reactorcore", "-pipes", "1", "-out", out},
		{"gen", "mesh", "reactorcore", "-pipes", "16", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
