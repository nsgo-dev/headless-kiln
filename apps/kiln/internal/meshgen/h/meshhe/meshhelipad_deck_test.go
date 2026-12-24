package meshhe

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

func TestMeshHelipadPropStylesAndValidity(t *testing.T) {
	cases := []struct {
		name         string
		style        string
		shape        string
		material     string
		minSubmeshes int
	}{
		{"rooftop_octagon", mhlpdStyleRooftop, mhlpdShapeOctagon, mhlpdMatAuto, 8},
		{"military_octagon", mhlpdStyleMilitary, mhlpdShapeOctagon, mhlpdMatAuto, 8},
		{"scifi_circle", mhlpdStyleScifi, mhlpdShapeCircle, mhlpdMatAuto, 8},
		{"rooftop_circle_steel", mhlpdStyleRooftop, mhlpdShapeCircle, mhlpdMatSteel, 8},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "helipad",
				"-preset", tc.style+"-deck",
				"-shape", tc.shape,
				"-material", tc.material,
				"-radius", "8",
				"-deck-height", "2.4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("%s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhlpdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.style || doc.Shape != tc.shape {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("%s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1]+2.4 {
				t.Fatalf("%s expected height above deck (windsock mast): min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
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
				t.Fatalf("%s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("%s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via mhlpdBuildScene.
			built, _, err := mhlpdBuildScene(mhlpdOptions{
				Style:    tc.style,
				Shape:    tc.shape,
				Material: tc.material,
				Diameter: 16,
				Width:    16,
				Height:   2.4,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mhlpdBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshHelipadPropDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "helipad",
			"-preset", "military-deck",
			"-shape", "octagon",
			"-radius", "9",
			"-width", "20",
			"-deck-height", "1.6",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("military run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=military-deck") {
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

	// Different seeds produce distinct GLBs (windsock heading & service station placement).
	outSeed2 := filepath.Join(dir, "seed2.glb")
	if _, err := mhlpdWriteGLB(outSeed2, mhlpdOptions{
		Style: mhlpdStyleMilitary, Shape: mhlpdShapeOctagon, Material: mhlpdMatAuto,
		Diameter: 18, Width: 20, Height: 1.6, Lit: true, Seed: 99,
	}); err != nil {
		t.Fatalf("mhlpdWriteGLB(seed2): %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected distinct seeds to produce different GLBs")
	}

	// Shape variation: octagon vs circle produces distinct geometry.
	outOct := filepath.Join(dir, "oct.glb")
	outCirc := filepath.Join(dir, "circ.glb")
	if _, err := mhlpdWriteGLB(outOct, mhlpdOptions{
		Style: mhlpdStyleRooftop, Shape: mhlpdShapeOctagon, Material: mhlpdMatConcrete,
		Diameter: 16, Width: 16, Height: 2.4, Lit: true, Seed: 3,
	}); err != nil {
		t.Fatalf("mhlpdWriteGLB(oct): %v", err)
	}
	if _, err := mhlpdWriteGLB(outCirc, mhlpdOptions{
		Style: mhlpdStyleRooftop, Shape: mhlpdShapeCircle, Material: mhlpdMatConcrete,
		Diameter: 16, Width: 16, Height: 2.4, Lit: true, Seed: 3,
	}); err != nil {
		t.Fatalf("mhlpdWriteGLB(circ): %v", err)
	}
	bOct, _ := os.ReadFile(outOct)
	bCirc, _ := os.ReadFile(outCirc)
	if bytes.Equal(bOct, bCirc) {
		t.Fatalf("expected octagon and circle shapes to produce distinct GLBs")
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mhlpdBuildScene(mhlpdOptions{
		Style: mhlpdStyleScifi, Shape: mhlpdShapeOctagon, Material: mhlpdMatComposite,
		Diameter: 16, Width: 16, Height: 3.0, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mhlpdBuildScene lit: %v", err)
	}
	_, repDark, err := mhlpdBuildScene(mhlpdOptions{
		Style: mhlpdStyleScifi, Shape: mhlpdShapeOctagon, Material: mhlpdMatComposite,
		Diameter: 16, Width: 16, Height: 3.0, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mhlpdBuildScene dark: %v", err)
	}
	if !repLit.HasEmissive || repDark.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and dark hasEmissive=false, got lit=%v dark=%v", repLit.HasEmissive, repDark.HasEmissive)
	}
}

func TestMeshHelipadPropValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	badCases := [][]string{
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "extra-arg"},
		{"gen", "mesh", "helipad", "-o", out, "-preset", "unknown"},
		{"gen", "mesh", "helipad", "-o", out, "-preset", "scifi-deck", "-segments", "12"},
		{"gen", "mesh", "helipad", "-o", out, "-preset", "rooftop", "-shape", "circle"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "-shape", "hex"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "-material", "wood"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "-radius", "1.0"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "-width", "50.0"},
		{"gen", "mesh", "helipad", "-preset", "rooftop-deck", "-o", out, "-deck-height", "0.05"},
	}

	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected failure for args %v, got ExitOK", args)
		}
	}
}
