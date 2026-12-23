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

func TestMeshSolarPodAllStyles(t *testing.T) {
	styles := []struct {
		name          string
		minSubmeshes  int
		defaultPanels int
	}{
		{"outpost", 8, 4},
		{"orbital", 8, 4},
		{"tracker", 8, 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "solararray",
				"-style", mslpTestStyles[tc.name],
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh solararray %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Panels != tc.defaultPanels {
				t.Fatalf("style %s: got default panels %d, want %d", tc.name, doc.Panels, tc.defaultPanels)
			}
			if !doc.HasEmissive {
				t.Fatalf("style %s: expected emissive indicator LEDs", tc.name)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s: got %d submeshes, want >= %d", tc.name, doc.Submeshes, tc.minSubmeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 {
				t.Fatalf("style %s: expected maxY > 0, got %v", tc.name, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSolarPodMeshValidity(t *testing.T) {
	styles := []string{"outpost", "orbital", "tracker"}
	for _, style := range styles {
		for _, deploy := range []float64{0.0, 0.5, 1.0} {
			built, rep, err := mslpBuild(mslpOptions{
				Style:  style,
				Width:  3.6,
				Depth:  2.2,
				Height: 2.8,
				Panels: 4,
				Tilt:   28,
				Deploy: deploy,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mslpBuild(%s, deploy=%.1f): %v", style, deploy, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s deploy=%.1f: minY=%v, want 0", style, deploy, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths", style, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", style, p.Material.Name, i)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nPos || int(b) >= nPos || int(c) >= nPos {
							t.Fatalf("style %s part %s: index out of bounds", style, p.Material.Name)
						}
						if a == b || b == c || c == a {
							t.Fatalf("style %s part %s: degenerate index triple (%d,%d,%d)", style, p.Material.Name, a, b, c)
						}
					}
				}
			}
		}
	}
}

func TestMeshSolarPodFlagsAndDeterminism(t *testing.T) {
	// Increasing panel count increases triangle count monotonically.
	for _, style := range []string{"outpost", "orbital", "tracker"} {
		prevTris := 0
		for panels := 2; panels <= 8; panels += 2 {
			_, rep, err := mslpBuild(mslpOptions{
				Style:          style,
				Width:          4.0,
				Depth:          2.4,
				Height:         3.0,
				Panels:         panels,
				PanelsExplicit: true,
				Tilt:           25,
				Deploy:         1.0,
				Seed:           3,
			})
			if err != nil {
				t.Fatalf("style=%s panels=%d: %v", style, panels, err)
			}
			if rep.Panels != panels {
				t.Fatalf("style=%s panels=%d: report.Panels=%d", style, panels, rep.Panels)
			}
			if rep.Triangles <= prevTris {
				t.Fatalf("style=%s panels=%d: expected triangles > %d, got %d", style, panels, prevTris, rep.Triangles)
			}
			prevTris = rep.Triangles
		}
	}

	// Deployed wings span wider in X than stowed wings.
	_, stowed, err := mslpBuild(mslpOptions{
		Style:  "outpost",
		Width:  4.0,
		Depth:  2.2,
		Height: 2.8,
		Panels: 4,
		Tilt:   20,
		Deploy: 0.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("stowed build: %v", err)
	}
	_, deployed, err := mslpBuild(mslpOptions{
		Style:  "outpost",
		Width:  4.0,
		Depth:  2.2,
		Height: 2.8,
		Panels: 4,
		Tilt:   20,
		Deploy: 1.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("deployed build: %v", err)
	}
	stowedSpanX := stowed.BoundsMax[0] - stowed.BoundsMin[0]
	deployedSpanX := deployed.BoundsMax[0] - deployed.BoundsMin[0]
	if deployedSpanX <= stowedSpanX {
		t.Fatalf("expected deployed X span (%.3f) > stowed X span (%.3f)", deployedSpanX, stowedSpanX)
	}

	// Byte-for-byte deterministic GLB export.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "solararray",
			"-style", "dual-wing",
			"-width", "5.2",
			"-depth", "2.4",
			"-height", "3.2",
			"-panels", "5",
			"-tilt", "18",
			"-deploy", "0.85",
			"-seed", "42",
			"-o", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=orbital") {
			t.Fatalf("unexpected plain output: %s", stdout.String())
		}
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("non-deterministic GLB output (len %d vs %d)", len(bA), len(bB))
	}
}

func TestMeshSolarPodUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "solararray"}},
		{"positional_arg", []string{"gen", "mesh", "solararray", "-o", validOut, "extra"}},
		{"bad_style", []string{"gen", "mesh", "solararray", "-o", validOut, "-style", "nuclear"}},
		{"bad_width", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-height", "0"}},
		{"bad_panels_low", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-panels", "1"}},
		{"bad_panels_high", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-panels", "9"}},
		{"bad_tilt", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-tilt", "95"}},
		{"bad_deploy_high", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-deploy", "1.5"}},
		{"bad_deploy_low", []string{"gen", "mesh", "solararray", "-style", "outpost", "-o", validOut, "-deploy", "-0.1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

// mslpTestStyles are the solar array styles that build each solar pod style.
var mslpTestStyles = map[string]string{"outpost": "outpost", "orbital": "dual-wing", "tracker": "hex-petal"}

func TestMeshSolarMergedFlagsRejectedElsewhere(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "solararray", "-style", "outpost", "-material", "tactical-matte", "-o", out},
		{"gen", "mesh", "solararray", "-style", "hex-petal", "-yaw", "20", "-o", out},
		{"gen", "mesh", "solararray", "-style", "wing", "-width", "3", "-o", out},
		{"gen", "mesh", "solararray", "-style", "tracker", "-deploy", "0.5", "-o", out},
		{"gen", "mesh", "solararray", "-style", "ground", "-panels", "3", "-o", out},
		{"gen", "mesh", "solararray", "-deploy", "0.5", "-o", out},
		{"gen", "mesh", "solararray", "-style", "camp", "-cell-color", "#000000", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
