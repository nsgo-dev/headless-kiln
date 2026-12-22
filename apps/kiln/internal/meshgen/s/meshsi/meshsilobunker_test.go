package meshsi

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

func TestMeshSiloBunkerStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mslbnStyleICBM, 8},
		{mslbnStylePillbox, 8},
		{mslbnStyleOrbital, 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "silobunker",
				"-style", tc.name,
				"-open", "0.45",
				"-lit=true",
				"-material", "concrete",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslbnResult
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

			defW, defD, defH := mslbnStyleDefaults(tc.name)
			built, _, err := mslbnBuildScene(mslbnOptions{
				Style:    tc.name,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Open:     0.45,
				Lit:      true,
				Material: mslbnMatConcrete,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mslbnBuildScene(%s): %v", tc.name, err)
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

func TestMeshSiloBunkerDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "silobunker",
			"-style", "icbm",
			"-width", "20",
			"-depth", "24",
			"-height", "4.5",
			"-open", "0.5",
			"-material", "olive",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("icbm run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=icbm") {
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

	// -open variation: sealed (0.0) vs fully open (1.0) shifts blast door geometry in every style.
	for _, style := range []string{mslbnStyleICBM, mslbnStylePillbox, mslbnStyleOrbital} {
		defW, defD, defH := mslbnStyleDefaults(style)
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mslbnWriteGLB(outClosed, mslbnOptions{
			Style: style, Width: defW, Depth: defD, Height: defH, Open: 0.0, Lit: true, Material: mslbnMatConcrete, Seed: 3,
		}); err != nil {
			t.Fatalf("mslbnWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mslbnWriteGLB(outOpen, mslbnOptions{
			Style: style, Width: defW, Depth: defD, Height: defH, Open: 1.0, Lit: true, Material: mslbnMatConcrete, Seed: 3,
		}); err != nil {
			t.Fatalf("mslbnWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct door geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mslbnBuildScene(mslbnOptions{
		Style: mslbnStyleOrbital, Width: 20, Depth: 20, Height: 5.5, Open: 0.5, Lit: true, Material: mslbnMatTitanium, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mslbnBuildScene lit: %v", err)
	}
	_, repUnlit, err := mslbnBuildScene(mslbnOptions{
		Style: mslbnStyleOrbital, Width: 20, Depth: 20, Height: 5.5, Open: 0.5, Lit: false, Material: mslbnMatTitanium, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mslbnBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
	if repUnlit.Triangles >= repLit.Triangles {
		t.Fatalf("expected fewer triangles when -lit=false: lit=%d unlit=%d", repLit.Triangles, repUnlit.Triangles)
	}

	// -material presets: each preset exports cleanly with distinct material palettes.
	matBytes := make(map[string][]byte)
	for _, mat := range []string{mslbnMatConcrete, mslbnMatWeathered, mslbnMatOlive, mslbnMatArctic, mslbnMatTitanium} {
		out := filepath.Join(dir, "mat_"+mat+".glb")
		if _, err := mslbnWriteGLB(out, mslbnOptions{
			Style: mslbnStylePillbox, Width: 14, Depth: 16, Height: 4.8, Open: 0.4, Lit: true, Material: mat, Seed: 1,
		}); err != nil {
			t.Fatalf("mslbnWriteGLB(material=%s): %v", mat, err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read mat_%s: %v", mat, err)
		}
		matBytes[mat] = data
	}
	if bytes.Equal(matBytes[mslbnMatConcrete], matBytes[mslbnMatTitanium]) {
		t.Fatalf("expected distinct GLB material bytes for concrete vs titanium presets")
	}
}

func TestMeshSiloBunkerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "silobunker"},
		{"gen", "mesh", "silobunker", "extra.glb", "-out", out},
		{"gen", "mesh", "silobunker", "-style", "unknown", "-out", out},
		{"gen", "mesh", "silobunker", "-material", "wood", "-out", out},
		{"gen", "mesh", "silobunker", "-width", "3", "-out", out},
		{"gen", "mesh", "silobunker", "-width", "120", "-out", out},
		{"gen", "mesh", "silobunker", "-depth", "2", "-out", out},
		{"gen", "mesh", "silobunker", "-depth", "150", "-out", out},
		{"gen", "mesh", "silobunker", "-height", "1", "-out", out},
		{"gen", "mesh", "silobunker", "-height", "40", "-out", out},
		{"gen", "mesh", "silobunker", "-open", "-0.1", "-out", out},
		{"gen", "mesh", "silobunker", "-open", "1.5", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
