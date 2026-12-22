package meshsp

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

func TestMeshSprinklerHeadStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		wantCage     bool
		wantPipe     bool
		wantMat      string
	}{
		{msprhStylePendent, 6, false, true, msprhMatBrass},
		{msprhStyleIndustrial, 6, true, true, msprhMatBronze},
		{msprhStyleLawn, 6, false, false, msprhMatTurf},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sprinklerhead",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msprhResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Cage != tc.wantCage || doc.Pipe != tc.wantPipe || doc.Material != tc.wantMat {
				t.Fatalf("style %s unexpected defaults: cage=%v pipe=%v mat=%q", tc.name, doc.Cage, doc.Pipe, doc.Material)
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

			defW, defD, defH := msprhDefaultDimsForStyle(tc.name)
			built, _, err := msprhBuildScene(msprhOptions{
				Style:    tc.name,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Cage:     true,
				Pipe:     true,
				Material: tc.wantMat,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("msprhBuildScene(%s): %v", tc.name, err)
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

func TestMeshSprinklerHeadDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "sprinklerhead",
			"-style", "pendent",
			"-width", "0.30",
			"-depth", "0.26",
			"-height", "0.25",
			"-cage=true",
			"-pipe=true",
			"-material", "chrome",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("pendent run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=pendent") || !strings.Contains(stdout.String(), "material=chrome") {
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

	// -cage and -pipe toggles visibly change triangle counts for every style.
	for _, style := range []string{msprhStylePendent, msprhStyleIndustrial, msprhStyleLawn} {
		defW, defD, defH := msprhDefaultDimsForStyle(style)
		mat := msprhDefaultMaterialForStyle(style)
		_, repBase, err := msprhBuildScene(msprhOptions{
			Style: style, Width: defW, Depth: defD, Height: defH, Cage: false, Pipe: false, Material: mat, Seed: 3,
		})
		if err != nil {
			t.Fatalf("base %s: %v", style, err)
		}
		_, repCage, err := msprhBuildScene(msprhOptions{
			Style: style, Width: defW, Depth: defD, Height: defH, Cage: true, Pipe: false, Material: mat, Seed: 3,
		})
		if err != nil {
			t.Fatalf("cage %s: %v", style, err)
		}
		_, repPipe, err := msprhBuildScene(msprhOptions{
			Style: style, Width: defW, Depth: defD, Height: defH, Cage: false, Pipe: true, Material: mat, Seed: 3,
		})
		if err != nil {
			t.Fatalf("pipe %s: %v", style, err)
		}
		if repCage.Triangles <= repBase.Triangles {
			t.Fatalf("style %s: expected -cage=true to add triangles (base=%d cage=%d)", style, repBase.Triangles, repCage.Triangles)
		}
		if repPipe.Triangles <= repBase.Triangles {
			t.Fatalf("style %s: expected -pipe=true to add triangles (base=%d pipe=%d)", style, repBase.Triangles, repPipe.Triangles)
		}
	}

	// All material presets produce valid scenes with distinct body material names.
	seenBody := map[string]bool{}
	for _, mat := range []string{msprhMatBrass, msprhMatChrome, msprhMatBronze, msprhMatPainted, msprhMatTurf} {
		_, rep, err := msprhBuildScene(msprhOptions{
			Style: msprhStylePendent, Width: 0.24, Depth: 0.24, Height: 0.22, Cage: true, Pipe: true, Material: mat, Seed: 1,
		})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if len(rep.Materials) == 0 {
			t.Fatalf("material %s returned empty material list", mat)
		}
		if seenBody[rep.Materials[0]] {
			t.Fatalf("material %s reused body material name %q", mat, rep.Materials[0])
		}
		seenBody[rep.Materials[0]] = true
	}
}

func TestMeshSprinklerHeadUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sprinklerhead"},
		{"gen", "mesh", "sprinklerhead", "extra.glb", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-style", "unknown", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-material", "wood", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-width", "0.01", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-width", "10.0", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-depth", "-0.2", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-height", "0.01", "-out", out},
		{"gen", "mesh", "sprinklerhead", "-height", "9.5", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
