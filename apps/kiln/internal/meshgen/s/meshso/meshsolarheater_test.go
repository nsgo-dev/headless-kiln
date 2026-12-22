package meshso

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

func TestMeshSolarHeaterStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		material     string
		minSubmeshes int
	}{
		{mslhtStyleTubes, mslhtMatGalvanized, 8},
		{mslhtStyleFlatplate, mslhtMatWhite, 8},
		{mslhtStyleTrough, mslhtMatIndustrial, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "solarheater",
				"-style", tc.name,
				"-material", tc.material,
				"-tilt", "38",
				"-tubes", "16",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslhtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name || doc.Material != tc.material {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s: materials len=%d want %d", tc.name, len(doc.Materials), doc.Submeshes)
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

			// Verify mesh buffers directly via mslhtBuildScene.
			defW, defD, defH := mslhtStyleDefaults(tc.name)
			built, _, err := mslhtBuildScene(mslhtOptions{
				Style:    tc.name,
				Material: tc.material,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Tilt:     38,
				Tubes:    16,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mslhtBuildScene(%s): %v", tc.name, err)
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

func TestMeshSolarHeaterDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "solarheater",
			"-style", "tubes",
			"-material", "stainless",
			"-width", "2.6",
			"-depth", "2.1",
			"-height", "1.8",
			"-tilt", "40",
			"-tubes", "20",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("tubes run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=tubes") {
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

	// -tubes variation increases geometry count.
	_, repFew, err := mslhtBuildScene(mslhtOptions{
		Style: mslhtStyleTubes, Material: mslhtMatGalvanized,
		Width: 2.2, Depth: 2.0, Height: 1.75, Tilt: 35, Tubes: 8, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mslhtBuildScene few tubes: %v", err)
	}
	_, repMany, err := mslhtBuildScene(mslhtOptions{
		Style: mslhtStyleTubes, Material: mslhtMatGalvanized,
		Width: 2.2, Depth: 2.0, Height: 1.75, Tilt: 35, Tubes: 24, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mslhtBuildScene many tubes: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected more tubes to produce more triangles: 8=%d 24=%d", repFew.Triangles, repMany.Triangles)
	}

	// -tilt variation alters output geometry across all styles.
	for _, style := range []string{mslhtStyleTubes, mslhtStyleFlatplate, mslhtStyleTrough} {
		w, d, h := mslhtStyleDefaults(style)
		outLow := filepath.Join(dir, style+"_low.glb")
		outHigh := filepath.Join(dir, style+"_high.glb")
		if _, err := mslhtWriteGLB(outLow, mslhtOptions{
			Style: style, Material: mslhtMatWeathered, Width: w, Depth: d, Height: h, Tilt: 15, Tubes: 14, Seed: 3,
		}); err != nil {
			t.Fatalf("mslhtWriteGLB(%s low tilt): %v", style, err)
		}
		if _, err := mslhtWriteGLB(outHigh, mslhtOptions{
			Style: style, Material: mslhtMatWeathered, Width: w, Depth: d, Height: h, Tilt: 55, Tubes: 14, Seed: 3,
		}); err != nil {
			t.Fatalf("mslhtWriteGLB(%s high tilt): %v", style, err)
		}
		bLow, err := os.ReadFile(outLow)
		if err != nil {
			t.Fatalf("read %s low: %v", style, err)
		}
		bHigh, err := os.ReadFile(outHigh)
		if err != nil {
			t.Fatalf("read %s high: %v", style, err)
		}
		if bytes.Equal(bLow, bHigh) {
			t.Fatalf("style %s: expected -tilt=15 and -tilt=55 to produce distinct geometry", style)
		}
	}

	// Material preset variation alters exported GLB materials.
	outGalv := filepath.Join(dir, "mat_galv.glb")
	outWeath := filepath.Join(dir, "mat_weath.glb")
	if _, err := mslhtWriteGLB(outGalv, mslhtOptions{
		Style: mslhtStyleTubes, Material: mslhtMatGalvanized, Width: 2.2, Depth: 2.0, Height: 1.75, Tilt: 35, Tubes: 12, Seed: 5,
	}); err != nil {
		t.Fatalf("galvanized: %v", err)
	}
	if _, err := mslhtWriteGLB(outWeath, mslhtOptions{
		Style: mslhtStyleTubes, Material: mslhtMatWeathered, Width: 2.2, Depth: 2.0, Height: 1.75, Tilt: 35, Tubes: 12, Seed: 5,
	}); err != nil {
		t.Fatalf("weathered: %v", err)
	}
	bGalv, _ := os.ReadFile(outGalv)
	bWeath, _ := os.ReadFile(outWeath)
	if bytes.Equal(bGalv, bWeath) {
		t.Fatalf("expected galvanized and weathered presets to produce distinct GLBs")
	}
}

func TestMeshSolarHeaterValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "solarheater"}},
		{"positional arg", []string{"gen", "mesh", "solarheater", "-out", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "solarheater", "-out", out, "-style", "geothermal"}},
		{"bad material", []string{"gen", "mesh", "solarheater", "-out", out, "-material", "bamboo"}},
		{"width too small", []string{"gen", "mesh", "solarheater", "-out", out, "-width", "0.2"}},
		{"depth too large", []string{"gen", "mesh", "solarheater", "-out", out, "-depth", "20"}},
		{"height too small", []string{"gen", "mesh", "solarheater", "-out", out, "-height", "0.1"}},
		{"tilt too low", []string{"gen", "mesh", "solarheater", "-out", out, "-tilt", "5"}},
		{"tilt too high", []string{"gen", "mesh", "solarheater", "-out", out, "-tilt", "80"}},
		{"tubes too few", []string{"gen", "mesh", "solarheater", "-out", out, "-tubes", "2"}},
		{"tubes too many", []string{"gen", "mesh", "solarheater", "-out", out, "-tubes", "100"}},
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
