package meshcr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshCraneTowerStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mcrntwStyleHammerhead, 9},
		{mcrntwStyleLuffing, 9},
		{mcrntwStyleGantry, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mcrntwCommand}, []string{
				"gen", "mesh", "crane",
				"-style", tc.name,
				"-yaw", "25",
				"-trolley", "0.6",
				"-material", "yellow",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrntwResult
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

			built, _, err := mcrntwBuildCraneTower(mcrntwOptions{
				Style:    tc.name,
				Yaw:      25,
				Trolley:  0.6,
				Material: mcrntwMatPresetYellow,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcrntwBuildCraneTower(%s): %v", tc.name, err)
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

func TestMeshCraneTowerDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mcrntwCommand}, []string{
			"gen", "mesh", "crane",
			"-style", "hammerhead",
			"-height", "44",
			"-jib", "48",
			"-width", "2.6",
			"-yaw", "-35",
			"-trolley", "0.75",
			"-material", "red",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("hammerhead run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=hammerhead") {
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

	// -yaw and -trolley variations produce distinct GLBs across all styles.
	for _, style := range []string{mcrntwStyleHammerhead, mcrntwStyleLuffing, mcrntwStyleGantry} {
		outBase := filepath.Join(dir, style+"_base.glb")
		outYaw := filepath.Join(dir, style+"_yaw.glb")
		outTrolley := filepath.Join(dir, style+"_trolley.glb")
		if _, err := mcrntwWriteGLB(outBase, mcrntwOptions{
			Style: style, Yaw: 0, Trolley: 0.2, Material: mcrntwMatPresetBlue, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mcrntwWriteGLB(%s base): %v", style, err)
		}
		if _, err := mcrntwWriteGLB(outYaw, mcrntwOptions{
			Style: style, Yaw: 60, Trolley: 0.2, Material: mcrntwMatPresetBlue, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mcrntwWriteGLB(%s yaw): %v", style, err)
		}
		if _, err := mcrntwWriteGLB(outTrolley, mcrntwOptions{
			Style: style, Yaw: 0, Trolley: 0.9, Material: mcrntwMatPresetBlue, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mcrntwWriteGLB(%s trolley): %v", style, err)
		}
		bBase, _ := os.ReadFile(outBase)
		bYaw, _ := os.ReadFile(outYaw)
		bTrolley, _ := os.ReadFile(outTrolley)
		if bytes.Equal(bBase, bYaw) {
			t.Fatalf("style %s: expected -yaw=0 and -yaw=60 to produce distinct geometry", style)
		}
		if bytes.Equal(bBase, bTrolley) {
			t.Fatalf("style %s: expected -trolley=0.2 and -trolley=0.9 to produce distinct geometry", style)
		}
	}

	// Material presets produce distinct primary material colors.
	seenColors := make(map[[3]float32]string)
	for _, preset := range []string{mcrntwMatPresetYellow, mcrntwMatPresetRed, mcrntwMatPresetBlue, mcrntwMatPresetOrange, mcrntwMatPresetWeathered} {
		mats := mcrntwBuildMaterials(preset, true)
		c := mats[mcrntwMatPrimary].BaseColor
		key := [3]float32{c.X, c.Y, c.Z}
		if prev, dup := seenColors[key]; dup {
			t.Fatalf("material presets %q and %q share identical primary color %v", prev, preset, key)
		}
		seenColors[key] = preset
	}

	// -lit=false removes emissive materials cleanly.
	_, repLit, err := mcrntwBuildCraneTower(mcrntwOptions{
		Style: mcrntwStyleGantry, Trolley: 0.5, Material: mcrntwMatPresetOrange, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrntwBuildCraneTower lit: %v", err)
	}
	_, repUnlit, err := mcrntwBuildCraneTower(mcrntwOptions{
		Style: mcrntwStyleGantry, Trolley: 0.5, Material: mcrntwMatPresetOrange, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrntwBuildCraneTower unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshCraneTowerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crane"},
		{"gen", "mesh", "crane", "extra.glb", "-o", out},
		{"gen", "mesh", "crane", "-style", "unknown", "-o", out},
		{"gen", "mesh", "crane", "-material", "neon", "-o", out},
		{"gen", "mesh", "crane", "-height", "4", "-o", out},
		{"gen", "mesh", "crane", "-height", "200", "-o", out},
		{"gen", "mesh", "crane", "-jib", "5", "-o", out},
		{"gen", "mesh", "crane", "-jib", "150", "-o", out},
		{"gen", "mesh", "crane", "-width", "0.5", "-o", out},
		{"gen", "mesh", "crane", "-width", "80", "-o", out},
		{"gen", "mesh", "crane", "-yaw", "-200", "-o", out},
		{"gen", "mesh", "crane", "-yaw", "200", "-o", out},
		{"gen", "mesh", "crane", "-trolley", "-0.1", "-o", out},
		{"gen", "mesh", "crane", "-trolley", "1.2", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mcrntwCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
