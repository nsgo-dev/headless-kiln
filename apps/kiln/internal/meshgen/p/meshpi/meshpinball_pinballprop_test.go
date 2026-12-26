package meshpi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPinballPropStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantMaterial string
		minSubmeshes int
	}{
		{mpnbpStyleClassic, mpnbpMatPainted, 9},
		{mpnbpStyleModern, mpnbpMatCyber, 9},
		{mpnbpStyleVintage, mpnbpMatWood, 9},
	}

	dir := t.TempDir()
	var classicWidth, modernWidth float64

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "pinball",
				"-style", tc.name,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpnbpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.wantMaterial {
				t.Fatalf("style %s default material=%q, want %q", tc.name, doc.Material, tc.wantMaterial)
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

			if tc.name == mpnbpStyleClassic {
				classicWidth = doc.Width
			}
			if tc.name == mpnbpStyleModern {
				modernWidth = doc.Width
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

			foundGlass := false
			for _, m := range g.Materials {
				if m.Name == "pinball_tempered_glass" {
					foundGlass = true
					if !m.DoubleSided {
						t.Fatalf("style %s: expected tempered glass material to be double-sided", tc.name)
					}
				}
			}
			if !foundGlass {
				t.Fatalf("style %s: missing pinball_tempered_glass material", tc.name)
			}

			// Verify mesh buffers directly via mpnbpBuildScene.
			built, _, err := mpnbpBuildScene(mpnbpOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mpnbpBuildScene(%s): %v", tc.name, err)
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
							t.Fatalf("style %s part %s: index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}

	if modernWidth <= classicWidth {
		t.Fatalf("expected modern wide-body width (%.2f) > classic width (%.2f)", modernWidth, classicWidth)
	}
}

func TestMeshPinballPropUnlitAndMaterials(t *testing.T) {
	dir := t.TempDir()
	for _, mat := range []string{mpnbpMatPainted, mpnbpMatCyber, mpnbpMatWood, mpnbpMatChrome} {
		out := filepath.Join(dir, mat+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "pinball",
			"-style", mpnbpStyleClassic,
			"-material", mat,
			"-length", "1.45",
			"-width", "0.62",
			"-height", "1.95",
			"-lit=false",
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("material %s failed: exit=%d stderr=%s", mat, code, stderr.String())
		}
		var doc mpnbpResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Lit || doc.HasEmissive {
			t.Fatalf("material %s expected lit=false and hasEmissive=false, got %+v", mat, doc)
		}
		if doc.Material != mat {
			t.Fatalf("material=%q, want %q", doc.Material, mat)
		}
		if math.Abs(doc.Length-1.45) > 1e-6 || math.Abs(doc.Width-0.62) > 1e-6 || math.Abs(doc.Height-1.95) > 1e-6 {
			t.Fatalf("custom dimensions mismatch: %+v", doc)
		}
	}
}

func TestMeshPinballPropDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")
	out3 := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "pinball",
			"-style", mpnbpStyleModern,
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return b
	}

	b1 := run(out1, "42")
	b2 := run(out2, "42")
	b3 := run(out3, "99")

	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed produced non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshPinballPropUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "pinball", "-style", "classic"},
		{"gen", "mesh", "pinball", "-style", "classic", "extra.glb", "-o", out},
		{"gen", "mesh", "pinball", "-style", "unknown", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-material", "unknown", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-length", "0.2", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-length", "5.0", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-width", "0.1", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-width", "3.0", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-height", "0.5", "-o", out},
		{"gen", "mesh", "pinball", "-style", "classic", "-height", "4.0", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got ExitOK", args)
		}
	}
}
