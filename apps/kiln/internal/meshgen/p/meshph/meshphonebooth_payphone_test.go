package meshph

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

// mpypbTestStyles maps the builder's style names to the phonebooth -style values that run them.
var mpypbTestStyles = map[string]string{mpypbStyleBritish: "k6", mpypbStyleNYC: "nyc", mpypbStyleJapanese: "green-kiosk"}

func TestMeshPayphoneBoothStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mpypbStyleBritish, 9},
		{mpypbStyleNYC, 9},
		{mpypbStyleJapanese, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "phonebooth",
				"-style", mpypbTestStyles[tc.name],
				"-material", "default",
				"-width", "1.08",
				"-depth", "1.08",
				"-height", "2.48",
				"-door-angle", "32",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpypbResult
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

			built, _, err := mpypbBuildScene(mpypbOptions{
				Style:    tc.name,
				Material: mpypbMatDefault,
				Width:    1.08,
				Depth:    1.08,
				Height:   2.48,
				Open:     0.40,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mpypbBuildScene(%s): %v", tc.name, err)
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

func TestMeshPayphoneBoothDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "phonebooth",
			"-style", "nyc",
			"-material", "weathered",
			"-width", "1.10",
			"-depth", "1.05",
			"-height", "2.40",
			"-door-angle", "44",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("nyc run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=nyc") {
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

	// -open variation: closed (0.0) vs open (1.0) shifts door geometry in every style.
	for _, style := range []string{mpypbStyleBritish, mpypbStyleNYC, mpypbStyleJapanese} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mpypbWriteGLB(outClosed, mpypbOptions{
			Style: style, Material: mpypbMatDefault, Width: 1.05, Depth: 1.05, Height: 2.45, Open: 0.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mpypbWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mpypbWriteGLB(outOpen, mpypbOptions{
			Style: style, Material: mpypbMatDefault, Width: 1.05, Depth: 1.05, Height: 2.45, Open: 1.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mpypbWriteGLB(%s open): %v", style, err)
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

	// Material presets produce distinct GLB bytes.
	presets := []string{mpypbMatDefault, mpypbMatWeathered, mpypbMatChrome, mpypbMatNight}
	presetBytes := make([][]byte, len(presets))
	for i, mat := range presets {
		out := filepath.Join(dir, "mat_"+mat+".glb")
		if _, err := mpypbWriteGLB(out, mpypbOptions{
			Style: mpypbStyleBritish, Material: mat, Width: 1.05, Depth: 1.05, Height: 2.45, Open: 0.25, Lit: true, Seed: 1,
		}); err != nil {
			t.Fatalf("mpypbWriteGLB(material=%s): %v", mat, err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read mat_%s: %v", mat, err)
		}
		presetBytes[i] = b
	}
	for i := 0; i < len(presets); i++ {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(presetBytes[i], presetBytes[j]) {
				t.Fatalf("expected material presets %q and %q to produce distinct GLBs", presets[i], presets[j])
			}
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mpypbBuildScene(mpypbOptions{
		Style: mpypbStyleJapanese, Material: mpypbMatNight, Width: 1.05, Depth: 1.05, Height: 2.45, Open: 0.25, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mpypbBuildScene lit: %v", err)
	}
	_, repUnlit, err := mpypbBuildScene(mpypbOptions{
		Style: mpypbStyleJapanese, Material: mpypbMatNight, Width: 1.05, Depth: 1.05, Height: 2.45, Open: 0.25, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mpypbBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshPayphoneBoothUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "phonebooth", "-style", "k6"},
		{"gen", "mesh", "phonebooth", "-style", "k6", "extra.glb", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "unknown", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-material", "unknown", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-width", "0.2", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-width", "5.0", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-depth", "0.2", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-depth", "5.0", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-height", "1.0", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-height", "6.0", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "k6", "-door-angle", "-1", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "nyc", "-door-angle", "85", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "green-kiosk", "-glass-color", "#88ccff", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "british", "-material", "chrome", "-o", out},
		{"gen", "mesh", "phonebooth", "-style", "police", "-width", "1.2", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
