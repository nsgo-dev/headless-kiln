package meshcar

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

func TestMeshCarWashStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mcrwsStyleGantry, 10},
		{mcrwsStyleSelfServe, 10},
		{mcrwsStyleTruck, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "carwash",
				"-style", tc.name,
				"-material", "modern",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrwsResult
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

			defL, defW, defH := mcrwsStyleDefaultDims(tc.name)
			built, _, err := mcrwsBuildScene(mcrwsOptions{
				Style:    tc.name,
				Length:   defL,
				Width:    defW,
				Height:   defH,
				Material: mcrwsMatModern,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcrwsBuildScene(%s): %v", tc.name, err)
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

func TestMeshCarWashDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "carwash",
			"-style", "gantry",
			"-length", "10.5",
			"-width", "5.0",
			"-height", "4.0",
			"-material", "retro",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gantry run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=gantry") {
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

	// Different seeds produce distinct geometry.
	outSeed2 := filepath.Join(dir, "detSeed2.glb")
	if _, err := mcrwsWriteGLB(outSeed2, mcrwsOptions{
		Style: mcrwsStyleGantry, Length: 10.5, Width: 5.0, Height: 4.0,
		Material: mcrwsMatRetro, Lit: true, Seed: 99,
	}); err != nil {
		t.Fatalf("mcrwsWriteGLB seed 99: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read detSeed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different seeds to produce distinct GLBs")
	}

	// All material presets produce valid GLBs.
	for _, mat := range []string{mcrwsMatModern, mcrwsMatRetro, mcrwsMatIndustrial, mcrwsMatWeathered} {
		outMat := filepath.Join(dir, "mat_"+mat+".glb")
		rep, err := mcrwsWriteGLB(outMat, mcrwsOptions{
			Style: mcrwsStyleSelfServe, Length: 7.0, Width: 4.5, Height: 3.5,
			Material: mat, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("mcrwsWriteGLB(%s): %v", mat, err)
		}
		if rep.Material != mat || rep.Triangles <= 0 {
			t.Fatalf("unexpected report for material %s: %+v", mat, rep)
		}
	}

	// -lit=false removes emissive materials cleanly.
	_, repLit, err := mcrwsBuildScene(mcrwsOptions{
		Style: mcrwsStyleTruck, Length: 14.0, Width: 5.8, Height: 5.2,
		Material: mcrwsMatIndustrial, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrwsBuildScene lit: %v", err)
	}
	_, repDark, err := mcrwsBuildScene(mcrwsOptions{
		Style: mcrwsStyleTruck, Length: 14.0, Width: 5.8, Height: 5.2,
		Material: mcrwsMatIndustrial, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrwsBuildScene dark: %v", err)
	}
	if !repLit.HasEmissive || repDark.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and dark hasEmissive=false, got lit=%v dark=%v", repLit.HasEmissive, repDark.HasEmissive)
	}
}

func TestMeshCarWashValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "carwash", "-style", "gantry"}},
		{"bad_style", []string{"gen", "mesh", "carwash", "-style", "tunnel", "-out", out}},
		{"bad_material", []string{"gen", "mesh", "carwash", "-material", "neon", "-out", out}},
		{"bad_length", []string{"gen", "mesh", "carwash", "-length", "2.0", "-out", out}},
		{"bad_width", []string{"gen", "mesh", "carwash", "-width", "20.0", "-out", out}},
		{"bad_height", []string{"gen", "mesh", "carwash", "-height", "1.0", "-out", out}},
		{"extra_positional", []string{"gen", "mesh", "carwash", "-out", out, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("%s: expected non-zero exit code", tc.name)
			}
		})
	}
}
