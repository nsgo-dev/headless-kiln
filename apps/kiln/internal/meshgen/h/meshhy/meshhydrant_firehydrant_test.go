package meshhy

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

func TestMeshFireHydrantStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantHeight   float64
		wantMat      string
		minSubmeshes int
	}{
		{"chained-american", 0.88, mfrhdMatRed, 7},
		{"chained-european", 1.05, mfrhdMatRed, 7},
		{"chained-industrial", 0.94, mfrhdMatYellow, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hydrant",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfrhdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.wantMat {
				t.Fatalf("style %s: material=%q, want %q", tc.name, doc.Material, tc.wantMat)
			}
			if !doc.Chains || doc.Bollards {
				t.Fatalf("style %s: unexpected defaults chains=%t bollards=%t", tc.name, doc.Chains, doc.Bollards)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-tc.wantHeight) > 1e-3 {
				t.Fatalf("style %s height=%f, want %f", tc.name, doc.BoundsMax[1], tc.wantHeight)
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

			defH, defR, defMat := mfrhdStyleDefaults(tc.name)
			built, _, err := mfrhdBuildScene(mfrhdOptions{
				Style:    map[string]string{"chained-american": "american", "chained-european": "european", "chained-industrial": "industrial"}[tc.name], // the builder has its own names
				Height:   defH,
				Radius:   defR,
				Material: defMat,
				Bollards: true,
				Chains:   true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mfrhdBuildScene(%s): %v", tc.name, err)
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

func TestMeshFireHydrantDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hydrant",
			"-style", "chained-american",
			"-height", "0.95",
			"-radius", "0.12",
			"-material", "weathered",
			"-bollards",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("american run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=chained-american") {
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

	// Bollards toggle adds bollard guard submeshes and expands horizontal footprint.
	_, repNoBol, err := mfrhdBuildScene(mfrhdOptions{
		Style: mfrhdStyleAmerican, Height: 0.88, Radius: 0.11, Material: mfrhdMatRed, Bollards: false, Chains: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mfrhdBuildScene no bollards: %v", err)
	}
	_, repBol, err := mfrhdBuildScene(mfrhdOptions{
		Style: mfrhdStyleAmerican, Height: 0.88, Radius: 0.11, Material: mfrhdMatRed, Bollards: true, Chains: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mfrhdBuildScene with bollards: %v", err)
	}
	if repBol.Submeshes != repNoBol.Submeshes+2 {
		t.Fatalf("expected +2 submeshes for bollards, got %d vs %d", repBol.Submeshes, repNoBol.Submeshes)
	}
	if repBol.BoundsMax[0] <= repNoBol.BoundsMax[0] {
		t.Fatalf("expected bollards to widen X bounds: %f <= %f", repBol.BoundsMax[0], repNoBol.BoundsMax[0])
	}

	// Chains toggle changes triangle count cleanly.
	_, repNoChains, err := mfrhdBuildScene(mfrhdOptions{
		Style: mfrhdStyleEuropean, Height: 1.05, Radius: 0.095, Material: mfrhdMatRed, Bollards: false, Chains: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mfrhdBuildScene no chains: %v", err)
	}
	_, repChains, err := mfrhdBuildScene(mfrhdOptions{
		Style: mfrhdStyleEuropean, Height: 1.05, Radius: 0.095, Material: mfrhdMatRed, Bollards: false, Chains: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mfrhdBuildScene with chains: %v", err)
	}
	if repChains.Triangles <= repNoChains.Triangles {
		t.Fatalf("expected -chains=true to add chain geometry: %d <= %d", repChains.Triangles, repNoChains.Triangles)
	}

	// All material presets build cleanly and produce distinct body material names.
	for _, mat := range []string{mfrhdMatRed, mfrhdMatYellow, mfrhdMatGreen, mfrhdMatBlue, mfrhdMatCastIron, mfrhdMatWeathered} {
		_, rep, err := mfrhdBuildScene(mfrhdOptions{
			Style: mfrhdStyleIndustrial, Height: 0.94, Radius: 0.125, Material: mat, Bollards: true, Chains: true, Seed: 11,
		})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if len(rep.Materials) == 0 || rep.Materials[0] != "hydrant_body_"+mat {
			t.Fatalf("material %s: unexpected first material %v", mat, rep.Materials)
		}
	}
}

func TestMeshFireHydrantUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "hydrant", "-style", "chained-american"}},
		{"positional_arg", []string{"gen", "mesh", "hydrant", "-style", "chained-american", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "hydrant", "-o", out, "-style", "roman"}},
		{"bad_material", []string{"gen", "mesh", "hydrant", "-style", "chained-american", "-o", out, "-material", "neon"}},
		{"height_too_low", []string{"gen", "mesh", "hydrant", "-style", "chained-american", "-o", out, "-height", "0.10"}},
		{"radius_too_high", []string{"gen", "mesh", "hydrant", "-style", "chained-american", "-o", out, "-radius", "1.50"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit=%d want=%d stdout=%s stderr=%s", tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
			var env clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("case %s: invalid json error envelope: %v\n%s", tc.name, err, stdout.String())
			}
			if env.OK || env.Error == "" {
				t.Fatalf("case %s: expected error envelope, got %+v", tc.name, env)
			}
		})
	}
}
