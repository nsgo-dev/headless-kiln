package meshme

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

func TestMeshMechLegsStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mmchlStyleReverse, 10},
		{mmchlStyleBiped, 10},
		{mmchlStyleQuad, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "mechlegs",
				"-style", tc.name,
				"-stride", "0.45",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmchlResult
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

			// Verify mesh buffers directly via mmchlBuildScene.
			built, _, err := mmchlBuildScene(mmchlOptions{
				Style:  tc.name,
				Stride: 0.45,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mmchlBuildScene(%s): %v", tc.name, err)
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

func TestMeshMechLegsDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "mechlegs",
			"-style", "biped",
			"-width", "3.8",
			"-depth", "3.0",
			"-height", "5.6",
			"-stride", "0.6",
			"-material", "crimson",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("biped run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=biped") || !strings.Contains(stdout.String(), "material=crimson") {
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

	// -stride variation: neutral (0.0) vs full stride (1.0) shifts leg geometry in every style.
	for _, style := range []string{mmchlStyleReverse, mmchlStyleBiped, mmchlStyleQuad} {
		outNeutral := filepath.Join(dir, style+"_neutral.glb")
		outStride := filepath.Join(dir, style+"_stride.glb")
		if _, err := mmchlWriteGLB(outNeutral, mmchlOptions{
			Style: style, Stride: 0.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mmchlWriteGLB(%s neutral): %v", style, err)
		}
		if _, err := mmchlWriteGLB(outStride, mmchlOptions{
			Style: style, Stride: 1.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mmchlWriteGLB(%s stride): %v", style, err)
		}
		bNeutral, err := os.ReadFile(outNeutral)
		if err != nil {
			t.Fatalf("read %s neutral: %v", style, err)
		}
		bStride, err := os.ReadFile(outStride)
		if err != nil {
			t.Fatalf("read %s stride: %v", style, err)
		}
		if bytes.Equal(bNeutral, bStride) {
			t.Fatalf("style %s: expected -stride=0.0 and -stride=1.0 to produce distinct leg poses", style)
		}
	}

	// -material presets: distinct presets produce distinct GLB bytes.
	outMil := filepath.Join(dir, "mat_military.glb")
	outArc := filepath.Join(dir, "mat_arctic.glb")
	if _, err := mmchlWriteGLB(outMil, mmchlOptions{Style: mmchlStyleReverse, Material: mmchlMatMilitary, Lit: true, Seed: 1}); err != nil {
		t.Fatalf("military preset: %v", err)
	}
	if _, err := mmchlWriteGLB(outArc, mmchlOptions{Style: mmchlStyleReverse, Material: mmchlMatArctic, Lit: true, Seed: 1}); err != nil {
		t.Fatalf("arctic preset: %v", err)
	}
	bMil, _ := os.ReadFile(outMil)
	bArc, _ := os.ReadFile(outArc)
	if bytes.Equal(bMil, bArc) {
		t.Fatalf("expected distinct GLB output for military vs arctic material presets")
	}

	// -lit variation: toggling -lit=false disables emissive materials cleanly.
	_, repLit, err := mmchlBuildScene(mmchlOptions{
		Style: mmchlStyleQuad, Stride: 0.35, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mmchlBuildScene lit: %v", err)
	}
	_, repUnlit, err := mmchlBuildScene(mmchlOptions{
		Style: mmchlStyleQuad, Stride: 0.35, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mmchlBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshMechLegsUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mechlegs"},
		{"gen", "mesh", "mechlegs", "extra.glb", "-out", out},
		{"gen", "mesh", "mechlegs", "-style", "hexapod", "-out", out},
		{"gen", "mesh", "mechlegs", "-material", "neonpink", "-out", out},
		{"gen", "mesh", "mechlegs", "-width", "-1", "-out", out},
		{"gen", "mesh", "mechlegs", "-width", "0.2", "-out", out},
		{"gen", "mesh", "mechlegs", "-width", "100", "-out", out},
		{"gen", "mesh", "mechlegs", "-depth", "0.1", "-out", out},
		{"gen", "mesh", "mechlegs", "-height", "99", "-out", out},
		{"gen", "mesh", "mechlegs", "-stride", "-0.1", "-out", out},
		{"gen", "mesh", "mechlegs", "-stride", "1.5", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
