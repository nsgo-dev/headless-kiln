package meshli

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

func TestMeshLighthousePropStylesAndValidity(t *testing.T) {
	mlghtStyles := []struct {
		name         string
		minSubmeshes int
	}{
		{"glazed-coastal", 8},
		{"skeletal", 8},
		{"paneled-scifi", 8},
	}

	dir := t.TempDir()
	for _, tc := range mlghtStyles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lighthouse",
				"-style", tc.name,
				"-height", "24",
				"-base-radius", "3.4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlghtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and has_emissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-24.0) > 1e-2 {
				t.Fatalf("style %s expected height ~24.0, got boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := mlghtBuildScene(mlghtOptions{
				Style:      map[string]string{"glazed-coastal": "coastal", "skeletal": "skeletal", "paneled-scifi": "scifi"}[tc.name], // the builder has its own names
				Height:     24,
				BaseRadius: 3.4,
				Material:   mlghtDefaultMaterialForStyle(tc.name),
				Lit:        true,
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("mlghtBuildScene(%s): %v", tc.name, err)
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

func TestMeshLighthousePropDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Identical options and seed must produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lighthouse",
			"-style", "glazed-coastal",
			"-height", "26",
			"-base-radius", "3.6",
			"-material", "weathered",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("coastal run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=glazed-coastal") {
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

	// Different seeds change Fresnel lens rotation & window distribution.
	outSeed2 := filepath.Join(dir, "seed2.glb")
	if _, err := mlghtWriteGLB(outSeed2, mlghtOptions{
		Style: mlghtStyleCoastal, Height: 26, BaseRadius: 3.6, Material: mlghtMatWeathered, Lit: true, Seed: 99,
	}); err != nil {
		t.Fatalf("mlghtWriteGLB seed 99: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected distinct seeds to produce distinct GLBs")
	}

	// Toggling -lit=false removes emissive material cleanly.
	_, repLit, err := mlghtBuildScene(mlghtOptions{
		Style: mlghtStyleScifi, Height: 22, BaseRadius: 3.2, Material: mlghtMatTitanium, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlghtBuildScene lit: %v", err)
	}
	_, repUnlit, err := mlghtBuildScene(mlghtOptions{
		Style: mlghtStyleScifi, Height: 22, BaseRadius: 3.2, Material: mlghtMatTitanium, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlghtBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// Verify all material presets succeed.
	for _, mat := range []string{mlghtMatClassic, mlghtMatWeathered, mlghtMatIron, mlghtMatTitanium, mlghtMatGranite} {
		outMat := filepath.Join(dir, "mat_"+mat+".glb")
		if _, err := mlghtWriteGLB(outMat, mlghtOptions{
			Style: mlghtStyleCoastal, Height: 18, BaseRadius: 2.8, Material: mat, Lit: true, Seed: 1,
		}); err != nil {
			t.Fatalf("mlghtWriteGLB material=%s: %v", mat, err)
		}
	}
}

func TestMeshLighthousePropUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	mlghtCases := [][]string{
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "extra"},
		{"gen", "mesh", "lighthouse", "-o", out, "-style", "pagoda"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "-material", "marble"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "-height", "2.0"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "-height", "120.0"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "-base-radius", "0.5"},
		{"gen", "mesh", "lighthouse", "-style", "glazed-coastal", "-o", out, "-base-radius", "20.0"},
	}

	for _, args := range mlghtCases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected failure for args %v, got ExitOK", args)
		}
	}
}
