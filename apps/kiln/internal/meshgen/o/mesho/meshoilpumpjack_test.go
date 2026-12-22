package mesho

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

func TestMeshOilPumpjackStylesAndValidity(t *testing.T) {
	styles := []struct {
		name       string
		defaultMat string
		minSubmesh int
	}{
		{mojpkStyleClassic, mojpkMatPainted, 8},
		{mojpkStyleWasteland, mojpkMatRusted, 8},
		{mojpkStyleModern, mojpkMatIndustrial, 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "oilpumpjack",
				"-style", tc.name,
				"-phase", "0.25",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mojpkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.defaultMat {
				t.Fatalf("style %s expected default material %s, got %s", tc.name, tc.defaultMat, doc.Material)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh {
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

			// Verify mesh buffers directly via mojpkBuildScene.
			defL, defW, defH := mojpkStyleDefaultDims(tc.name)
			built, _, err := mojpkBuildScene(mojpkOptions{
				Style:    tc.name,
				Material: tc.defaultMat,
				Length:   defL,
				Width:    defW,
				Height:   defH,
				Phase:    0.25,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mojpkBuildScene(%s): %v", tc.name, err)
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

func TestMeshOilPumpjackDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "oilpumpjack",
			"-style", "classic",
			"-material", "desert",
			"-length", "8.0",
			"-width", "2.8",
			"-height", "5.8",
			"-phase", "0.35",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("classic run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=classic") {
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

	// -phase variation: phase=0.0 vs phase=0.25 vs phase=0.75 articulates walking beam, horsehead, cranks & pitman arms.
	for _, style := range []string{mojpkStyleClassic, mojpkStyleWasteland, mojpkStyleModern} {
		defL, defW, defH := mojpkStyleDefaultDims(style)
		outP0 := filepath.Join(dir, style+"_p0.glb")
		outP1 := filepath.Join(dir, style+"_p1.glb")
		if _, err := mojpkWriteGLB(outP0, mojpkOptions{
			Style: style, Material: mojpkDefaultMaterialForStyle(style),
			Length: defL, Width: defW, Height: defH, Phase: 0.25, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mojpkWriteGLB(%s p0): %v", style, err)
		}
		if _, err := mojpkWriteGLB(outP1, mojpkOptions{
			Style: style, Material: mojpkDefaultMaterialForStyle(style),
			Length: defL, Width: defW, Height: defH, Phase: 0.75, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mojpkWriteGLB(%s p1): %v", style, err)
		}
		b0, err := os.ReadFile(outP0)
		if err != nil {
			t.Fatalf("read %s p0: %v", style, err)
		}
		b1, err := os.ReadFile(outP1)
		if err != nil {
			t.Fatalf("read %s p1: %v", style, err)
		}
		if bytes.Equal(b0, b1) {
			t.Fatalf("style %s: expected -phase=0.25 and -phase=0.75 to produce distinct articulated geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mojpkBuildScene(mojpkOptions{
		Style: mojpkStyleModern, Material: mojpkMatOffshore,
		Length: 6.4, Width: 2.5, Height: 3.9, Phase: 0.2, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mojpkBuildScene lit: %v", err)
	}
	_, repUnlit, err := mojpkBuildScene(mojpkOptions{
		Style: mojpkStyleModern, Material: mojpkMatOffshore,
		Length: 6.4, Width: 2.5, Height: 3.9, Phase: 0.2, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mojpkBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshOilPumpjackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "oilpumpjack"},
		{"gen", "mesh", "oilpumpjack", "extra.glb", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-style", "unknown", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-material", "unknown", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-length", "1.0", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-length", "50.0", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-width", "0.5", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-width", "20.0", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-height", "1.0", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-height", "30.0", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-phase", "-0.1", "-out", out},
		{"gen", "mesh", "oilpumpjack", "-phase", "1.2", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
