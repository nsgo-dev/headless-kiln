package meshar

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

func TestMeshArcadeBoxStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		flag         string
		minSubmeshes int
	}{
		{marcbStyleUpright, "woodgrain-upright", 9},
		{marcbStyleCandy, "candy-cab", 9},
		{marcbStyleCyber, "cyber", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "arcade",
				"-style", tc.flag,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc marcbResult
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

			defW, defD, defH, defMat := marcbStyleDefaults(tc.name)
			built, _, err := marcbBuild(marcbOptions{
				Style:    tc.name,
				Material: defMat,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("marcbBuild(%s): %v", tc.name, err)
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

func TestMeshArcadeBoxDeterminismMaterialsAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "arcade",
			"-style", "woodgrain-upright",
			"-material", "retrored",
			"-width", "0.72",
			"-depth", "0.86",
			"-height", "1.82",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bA), len(bB))
	}

	// Unlit mode clears emissive materials.
	outUnlit := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "arcade",
		"-style", "cyber",
		"-material", "neon",
		"-lit=false",
		"-json",
		"-o", outUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc marcbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal unlit json: %v", err)
	}
	if doc.Lit || doc.HasEmissive {
		t.Fatalf("expected lit=false and hasEmissive=false, got %+v", doc)
	}
	if doc.Material != marcbMatNeon {
		t.Fatalf("expected material=%s, got %s", marcbMatNeon, doc.Material)
	}

	// Distinct styles produce distinct bounding heights.
	var candyOut, cyberOut bytes.Buffer
	if code := Run([]string{"gen", "mesh", "arcade", "-style", "candy-cab", "-json", "-o", filepath.Join(dir, "c.glb")}, nil, &candyOut, &stderr); code != ExitOK {
		t.Fatalf("candy run failed: %d", code)
	}
	if code := Run([]string{"gen", "mesh", "arcade", "-style", "cyber", "-json", "-o", filepath.Join(dir, "y.glb")}, nil, &cyberOut, &stderr); code != ExitOK {
		t.Fatalf("cyber run failed: %d", code)
	}
	var candyDoc, cyberDoc marcbResult
	_ = json.Unmarshal(candyOut.Bytes(), &candyDoc)
	_ = json.Unmarshal(cyberOut.Bytes(), &cyberDoc)
	if cyberDoc.BoundsMax[1] <= candyDoc.BoundsMax[1]+0.3 {
		t.Fatalf("expected cyber pod (%.2fm) taller than sit-down candy cab (%.2fm)", cyberDoc.BoundsMax[1], candyDoc.BoundsMax[1])
	}
}

func TestMeshArcadeBoxValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright"}, "-o"},
		{"positional arg", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright", "-o", validOut, "extra"}, "positional"},
		{"bad style", []string{"gen", "mesh", "arcade", "-o", validOut, "-style", "bogus"}, "-style"},
		{"bad material", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright", "-o", validOut, "-material", "marble"}, "-material"},
		{"width too small", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright", "-o", validOut, "-width", "0.1"}, "-width"},
		{"depth too large", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright", "-o", validOut, "-depth", "5.0"}, "-depth"},
		{"height too small", []string{"gen", "mesh", "arcade", "-style", "woodgrain-upright", "-o", validOut, "-height", "0.4"}, "-height"},
		{"players not for box", []string{"gen", "mesh", "arcade", "-style", "cyber", "-o", validOut, "-players", "2"}, "-players"},
		{"material not for upright", []string{"gen", "mesh", "arcade", "-style", "upright", "-o", validOut, "-material", "neon"}, "-material"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to mention %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
