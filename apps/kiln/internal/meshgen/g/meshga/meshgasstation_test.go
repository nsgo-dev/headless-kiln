package meshga

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGasStationStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantMaterial string
		minSubmeshes int
	}{
		{mgsstStyleModern, mgsstMatCorporate, 11},
		{mgsstStyleRetro, mgsstMatDesert, 11},
		{mgsstStyleOutpost, mgsstMatWeathered, 11},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gasstation",
				"-style", tc.name,
				"-length", "20",
				"-width", "11",
				"-height", "5.8",
				"-islands", "2",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgsstResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.wantMaterial {
				t.Fatalf("style %s: material=%q, want %q", tc.name, doc.Material, tc.wantMaterial)
			}
			if doc.Islands != 2 || doc.Pumps < 2 {
				t.Fatalf("style %s: unexpected islands=%d pumps=%d", tc.name, doc.Islands, doc.Pumps)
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

			// Verify mesh buffers directly via mgsstBuildScene.
			built, _, err := mgsstBuildScene(mgsstOptions{
				Style:   tc.name,
				Length:  20,
				Width:   11,
				Height:  5.8,
				Islands: 2,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mgsstBuildScene(%s): %v", tc.name, err)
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

func TestMeshGasStationDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gasstation",
			"-style", "retro",
			"-length", "22",
			"-width", "12",
			"-height", "6.0",
			"-islands", "2",
			"-material", "desert",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("retro run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=retro") {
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
		t.Fatalf("identical parameters produced non-deterministic GLB output")
	}

	// Island count variation: 1 vs 3 islands scales pump count and triangle count.
	_, rep1, err := mgsstBuildScene(mgsstOptions{
		Style:   mgsstStyleModern,
		Length:  24,
		Width:   10,
		Height:  5.6,
		Islands: 1,
		Lit:     true,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("1 island build failed: %v", err)
	}
	_, rep3, err := mgsstBuildScene(mgsstOptions{
		Style:   mgsstStyleModern,
		Length:  24,
		Width:   10,
		Height:  5.6,
		Islands: 3,
		Lit:     true,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("3 island build failed: %v", err)
	}
	if rep3.Pumps <= rep1.Pumps || rep3.Triangles <= rep1.Triangles {
		t.Fatalf("expected 3 islands to have more pumps/triangles than 1 island: 1=%+v 3=%+v", rep1, rep3)
	}

	// Unlit mode clears HasEmissive.
	outUnlit := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gasstation",
		"-style", "outpost",
		"-lit=false",
		"-material", "standard",
		"-json",
		"-o", outUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var unlitDoc mgsstResult
	if err := json.Unmarshal(stdout.Bytes(), &unlitDoc); err != nil {
		t.Fatalf("unmarshal unlit json: %v", err)
	}
	if unlitDoc.Lit || unlitDoc.HasEmissive || unlitDoc.Material != mgsstMatStandard {
		t.Fatalf("unexpected unlit doc: %+v", unlitDoc)
	}

	// Different material preset produces different GLB bytes.
	outMatAlt := filepath.Join(dir, "mat_alt.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gasstation",
		"-style", "retro",
		"-length", "22",
		"-width", "12",
		"-height", "6.0",
		"-islands", "2",
		"-material", "weathered",
		"-seed", "42",
		"-o", outMatAlt,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("weathered run failed: exit=%d stderr=%s", code, stderr.String())
	}
	bytesAlt, err := os.ReadFile(outMatAlt)
	if err != nil {
		t.Fatalf("read mat_alt: %v", err)
	}
	if bytes.Equal(bytesA, bytesAlt) {
		t.Fatalf("expected different material presets to produce distinct GLB output")
	}
}

func TestMeshGasStationFlagValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "gasstation", "-json"}},
		{"bad style", []string{"gen", "mesh", "gasstation", "-style", "futuristic", "-o", out, "-json"}},
		{"length too small", []string{"gen", "mesh", "gasstation", "-length", "2.0", "-o", out, "-json"}},
		{"width too large", []string{"gen", "mesh", "gasstation", "-width", "50.0", "-o", out, "-json"}},
		{"height too small", []string{"gen", "mesh", "gasstation", "-height", "1.5", "-o", out, "-json"}},
		{"islands out of range", []string{"gen", "mesh", "gasstation", "-islands", "4", "-o", out, "-json"}},
		{"bad material", []string{"gen", "mesh", "gasstation", "-material", "marble", "-o", out, "-json"}},
		{"extra positional", []string{"gen", "mesh", "gasstation", "-o", out, "extra", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
			var env clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("%s: invalid json failure envelope: %v\n%s", tc.name, err, stdout.String())
			}
			if env.OK || env.Error == "" {
				t.Fatalf("%s: expected ok=false and non-empty error, got %+v", tc.name, env)
			}
		})
	}
}

// TestMeshGasStationStaysUnderItsCanopy holds the lights, trusses and pumps of every style inside the canopy's footprint and the little its fascia and signs stand out.
func TestMeshGasStationStaysUnderItsCanopy(t *testing.T) {
	const overhang = 0.7
	for _, style := range []string{mgsstStyleModern, mgsstStyleRetro, mgsstStyleOutpost} {
		for _, size := range [][2]string{{"9", "6"}, {"18", "10"}, {"40", "24"}} {
			out := filepath.Join(t.TempDir(), "g.glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "gasstation", "-style", style, "-length", size[0], "-width", size[1], "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("%s: exit %d: %s", style, code, stderr.String())
			}
			var doc mgsstResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			for axis, half := range map[int]float64{0: doc.Length / 2, 2: doc.Width / 2} {
				if doc.BoundsMin[axis] < -half-overhang || doc.BoundsMax[axis] > half+overhang {
					t.Errorf("%s %sx%s: axis %d runs from %.2f to %.2f, past the canopy's %.2f", style, size[0], size[1], axis, doc.BoundsMin[axis], doc.BoundsMax[axis], half)
				}
			}
		}
	}
}
