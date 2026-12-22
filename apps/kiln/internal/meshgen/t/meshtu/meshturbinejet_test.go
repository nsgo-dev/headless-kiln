package meshtu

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

func TestMeshTurbineJetStylesAndValidity(t *testing.T) {
	cases := []struct {
		name           string
		style          string
		length         float64
		diameter       float64
		blades         int
		mount          string
		material       string
		lit            bool
		wantMinSubmesh int
	}{
		{"turbofan_default", "turbofan", 0, 0, 18, "pylon", "default", false, 8},
		{"fighter_default", "fighter", 0, 0, 22, "pylon", "default", true, 8},
		{"plasma_default", "plasma", 0, 0, 12, "stand", "default", true, 8},
		{"turbofan_custom", "turbofan", 6.0, 3.2, 24, "stand", "titanium", true, 8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mtrbjOptions{
				Style:    tc.style,
				Length:   tc.length,
				Diameter: tc.diameter,
				Blades:   tc.blades,
				Mount:    tc.mount,
				Material: tc.material,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mtrbjBuild(opts)
			if err != nil {
				t.Fatalf("mtrbjBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.HasEmissive != tc.lit {
				t.Fatalf("hasEmissive = %t, want %t", rep.HasEmissive, tc.lit)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("engine not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mtrbjIsFinite(float64(p.X)) || !mtrbjIsFinite(float64(p.Y)) || !mtrbjIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mtrbjIsFinite(float64(uv.X)) || !mtrbjIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}

			outPath := filepath.Join(t.TempDir(), tc.name+".glb")
			if _, err := mtrbjWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mtrbjWriteGLB failed: %v", err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) < tc.wantMinSubmesh {
				t.Fatalf("expected >= %d materials in GLB, got %d", tc.wantMinSubmesh, len(g.Materials))
			}
		})
	}
}

func TestMeshTurbineJetVariations(t *testing.T) {
	dir := t.TempDir()

	// Blade count variation increases geometry.
	repLow, err := mtrbjWriteGLB(filepath.Join(dir, "blades8.glb"), mtrbjOptions{
		Style: "turbofan", Blades: 8, Mount: "pylon", Material: "airline", Seed: 7,
	})
	if err != nil {
		t.Fatalf("blades=8 failed: %v", err)
	}
	repHigh, err := mtrbjWriteGLB(filepath.Join(dir, "blades32.glb"), mtrbjOptions{
		Style: "turbofan", Blades: 32, Mount: "pylon", Material: "airline", Seed: 7,
	})
	if err != nil {
		t.Fatalf("blades=32 failed: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles || repHigh.Vertices <= repLow.Vertices {
		t.Fatalf("expected 32 blades to have more geometry than 8: low=(%d,%d) high=(%d,%d)",
			repLow.Vertices, repLow.Triangles, repHigh.Vertices, repHigh.Triangles)
	}

	// Mount pylon vs stand produces distinct GLB bytes and grounded bounds.
	outPylon := filepath.Join(dir, "pylon.glb")
	outStand := filepath.Join(dir, "stand.glb")
	repPylon, err := mtrbjWriteGLB(outPylon, mtrbjOptions{Style: "fighter", Blades: 18, Mount: "pylon", Seed: 3})
	if err != nil {
		t.Fatalf("pylon build failed: %v", err)
	}
	repStand, err := mtrbjWriteGLB(outStand, mtrbjOptions{Style: "fighter", Blades: 18, Mount: "stand", Seed: 3})
	if err != nil {
		t.Fatalf("stand build failed: %v", err)
	}
	if math.Abs(repPylon.BoundsMin[1]) > 1e-4 || math.Abs(repStand.BoundsMin[1]) > 1e-4 {
		t.Fatalf("mount variants not grounded: pylon=%v stand=%v", repPylon.BoundsMin, repStand.BoundsMin)
	}
	bPylon, _ := os.ReadFile(outPylon)
	bStand, _ := os.ReadFile(outStand)
	if bytes.Equal(bPylon, bStand) {
		t.Fatalf("expected pylon and stand mounts to differ")
	}

	// Lit afterburner/plasma core toggles emissive and adds plume geometry.
	repUnlit, err := mtrbjWriteGLB(filepath.Join(dir, "unlit.glb"), mtrbjOptions{Style: "plasma", Blades: 16, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	repLit, err := mtrbjWriteGLB(filepath.Join(dir, "lit.glb"), mtrbjOptions{Style: "plasma", Blades: 16, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	if repUnlit.HasEmissive || !repLit.HasEmissive {
		t.Fatalf("unexpected emissive flags: unlit=%t lit=%t", repUnlit.HasEmissive, repLit.HasEmissive)
	}
	if repLit.Triangles <= repUnlit.Triangles {
		t.Fatalf("expected lit plasma thruster to add exhaust plume geometry: unlit=%d lit=%d", repUnlit.Triangles, repLit.Triangles)
	}

	// Material presets produce distinct GLB bytes.
	presets := []string{"airline", "stealth", "titanium", "weathered", "scifi"}
	seen := make(map[string][]byte, len(presets))
	for _, mat := range presets {
		p := filepath.Join(dir, "mat_"+mat+".glb")
		if _, err := mtrbjWriteGLB(p, mtrbjOptions{Style: "turbofan", Blades: 12, Material: mat, Seed: 1}); err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		for prevName, prevBytes := range seen {
			if bytes.Equal(prevBytes, b) {
				t.Fatalf("materials %s and %s produced identical GLB bytes", prevName, mat)
			}
		}
		seen[mat] = b
	}
}

func TestMeshTurbineJetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "turbinejet",
			"-style", "fighter",
			"-length", "5.5",
			"-diameter", "1.4",
			"-blades", "20",
			"-mount", "stand",
			"-material", "titanium",
			"-lit",
			"-seed", "99",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshTurbineJetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "plasma.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "turbinejet",
		"-style", "plasma",
		"-blades", "16",
		"-mount", "stand",
		"-material", "scifi",
		"-lit",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshturbinejet json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrbjResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "plasma" || doc.Blades != 16 || doc.Mount != "stand" ||
		doc.Material != "scifi" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds in JSON, got BoundsMin=%v", doc.BoundsMin)
	}

	// Plain text output.
	stdout.Reset()
	stderr.Reset()
	outText := filepath.Join(dir, "turbofan.glb")
	if code := Run([]string{"gen", "mesh", "turbinejet", "-out", outText}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshturbinejet plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=turbofan") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	// Error handling / usage validation.
	badCases := [][]string{
		{"gen", "mesh", "turbinejet"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-style", "propeller"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-length", "0.2"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-diameter", "20"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-blades", "2"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-mount", "ceiling"},
		{"gen", "mesh", "turbinejet", "-out", filepath.Join(dir, "x.glb"), "-material", "wood"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
