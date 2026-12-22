package meshwa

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

func TestMeshWaterHeaterStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mwthrStyleStanding, 10},
		{mwthrStyleBoiler, 10},
		{mwthrStyleTankless, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "waterheater",
				"-style", tc.name,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwthrResult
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

			w, d, h := mwthrDefaultDimsForStyle(tc.name)
			built, _, err := mwthrBuildScene(mwthrOptions{
				Style:    tc.name,
				Material: mwthrDefaultMaterialForStyle(tc.name),
				Width:    w,
				Depth:    d,
				Height:   h,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mwthrBuildScene(%s): %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if !mwthrIsFinite(float64(v.X)) || !mwthrIsFinite(float64(v.Y)) || !mwthrIsFinite(float64(v.Z)) {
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
						if !mwthrIsFinite(float64(uv.X)) || !mwthrIsFinite(float64(uv.Y)) {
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

func TestMeshWaterHeaterDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "waterheater",
			"-style", "boiler",
			"-material", "copper",
			"-width", "1.80",
			"-depth", "1.05",
			"-height", "1.65",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("boiler run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=boiler") || !strings.Contains(stdout.String(), "material=copper") {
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

	// Material presets produce distinct GLBs.
	outEnamel := filepath.Join(dir, "enamel.glb")
	outRusted := filepath.Join(dir, "rusted.glb")
	if _, err := mwthrWriteGLB(outEnamel, mwthrOptions{
		Style: mwthrStyleStanding, Material: mwthrMatEnamel, Width: 0.62, Depth: 0.62, Height: 1.85, Lit: true, Seed: 3,
	}); err != nil {
		t.Fatalf("enamel write: %v", err)
	}
	if _, err := mwthrWriteGLB(outRusted, mwthrOptions{
		Style: mwthrStyleStanding, Material: mwthrMatRusted, Width: 0.62, Depth: 0.62, Height: 1.85, Lit: true, Seed: 3,
	}); err != nil {
		t.Fatalf("rusted write: %v", err)
	}
	bEnamel, _ := os.ReadFile(outEnamel)
	bRusted, _ := os.ReadFile(outRusted)
	if bytes.Equal(bEnamel, bRusted) {
		t.Fatalf("expected distinct GLBs for enamel vs rusted material presets")
	}

	// -lit=false disables emissive output cleanly.
	_, repLit, err := mwthrBuildScene(mwthrOptions{
		Style: mwthrStyleTankless, Material: mwthrMatGalvanized, Width: 0.48, Depth: 0.30, Height: 0.95, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mwthrBuildScene lit: %v", err)
	}
	_, repDark, err := mwthrBuildScene(mwthrOptions{
		Style: mwthrStyleTankless, Material: mwthrMatGalvanized, Width: 0.48, Depth: 0.30, Height: 0.95, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mwthrBuildScene dark: %v", err)
	}
	if !repLit.HasEmissive || repDark.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and dark hasEmissive=false, got lit=%v dark=%v", repLit.HasEmissive, repDark.HasEmissive)
	}

	// Seed variation changes geometry (valve wheel angles / gauge needles).
	outS1 := filepath.Join(dir, "seed1.glb")
	outS2 := filepath.Join(dir, "seed99.glb")
	if _, err := mwthrWriteGLB(outS1, mwthrOptions{
		Style: mwthrStyleStanding, Material: mwthrMatEnamel, Width: 0.62, Depth: 0.62, Height: 1.85, Lit: true, Seed: 1,
	}); err != nil {
		t.Fatalf("seed 1 write: %v", err)
	}
	if _, err := mwthrWriteGLB(outS2, mwthrOptions{
		Style: mwthrStyleStanding, Material: mwthrMatEnamel, Width: 0.62, Depth: 0.62, Height: 1.85, Lit: true, Seed: 99,
	}); err != nil {
		t.Fatalf("seed 99 write: %v", err)
	}
	bS1, _ := os.ReadFile(outS1)
	bS2, _ := os.ReadFile(outS2)
	if bytes.Equal(bS1, bS2) {
		t.Fatalf("expected distinct GLBs for different seeds")
	}
}

func TestMeshWaterHeaterUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "waterheater"}},
		{"invalid style", []string{"gen", "mesh", "waterheater", "-style", "solar", "-out", out}},
		{"invalid material", []string{"gen", "mesh", "waterheater", "-material", "wood", "-out", out}},
		{"width too small", []string{"gen", "mesh", "waterheater", "-width", "0.05", "-out", out}},
		{"depth too large", []string{"gen", "mesh", "waterheater", "-depth", "9.0", "-out", out}},
		{"height negative", []string{"gen", "mesh", "waterheater", "-height", "-1.0", "-out", out}},
		{"extra positional arg", []string{"gen", "mesh", "waterheater", "-out", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("case %s unexpectedly succeeded: stdout=%s", tc.name, stdout.String())
			}
		})
	}
}
