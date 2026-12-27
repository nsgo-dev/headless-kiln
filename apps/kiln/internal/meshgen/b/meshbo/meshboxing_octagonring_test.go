package meshbo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshOctagonRingAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		minMats   int
		wantBlend bool
	}{
		{name: "mma", minMats: 11, wantBlend: false},
		{name: "underground", minMats: 11, wantBlend: false},
		{name: "cyber", minMats: 11, wantBlend: true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{moctgCommand}, []string{
				"gen", "mesh", "boxing",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh boxing %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc moctgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.Width <= 4.0 || doc.Depth <= 4.0 || doc.Height <= 2.0 {
				t.Fatalf("style %s unexpected dimensions: %.3fx%.3fx%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			built, _, err := moctgBuildScene(moctgOptions{
				Style: tc.name,
				Open:  0.0,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("moctgBuildScene(%s): %v", tc.name, err)
			}
			sawFence := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "fence_mesh" {
						sawFence = true
						if tc.wantBlend {
							if p.Material.AlphaMode != render3d.AlphaBlend || !p.Material.DoubleSided {
								t.Fatalf("cyber fence_mesh must be AlphaBlend + DoubleSided, got %+v", p.Material)
							}
						}
					}
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nPos)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite UV at %d: %v", tc.name, p.Material.Name, i, uv)
						}
						n := p.Mesh.Normals[i]
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s non-unit normal at %d: %v (len=%v)", tc.name, p.Material.Name, i, n, l)
						}
					}
				}
			}
			if !sawFence {
				t.Fatalf("style %s missing fence_mesh part", tc.name)
			}
		})
	}
}

func TestMeshOctagonRingFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// -open swings the entry gate outward, changing fence_mesh max X.
	builtClosed, _, err := moctgBuildScene(moctgOptions{Style: "mma", Open: 0.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	builtOpen, repOpen, err := moctgBuildScene(moctgOptions{Style: "mma", Open: 0.85, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if repOpen.Open != 0.85 {
		t.Fatalf("expected Open=0.85 in report, got %v", repOpen.Open)
	}
	closedFenceMaxX := moctgPartMaxX(builtClosed, "fence_mesh")
	openFenceMaxX := moctgPartMaxX(builtOpen, "fence_mesh")
	if openFenceMaxX <= closedFenceMaxX+0.5 {
		t.Fatalf("expected -open=0.85 to swing gate outward (+X): closedMaxX=%.3f openMaxX=%.3f", closedFenceMaxX, openFenceMaxX)
	}

	// -lit=false clears emissive on led_primary, led_secondary, and cyber fence_mesh.
	builtUnlit, _, err := moctgBuildScene(moctgOptions{Style: "cyber", Open: 0.25, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("unlit cyber: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Name == "led_primary" || p.Material.Name == "led_secondary" || p.Material.Name == "fence_mesh" {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("expected zero emissive on %s when -lit=false, got %+v", p.Material.Name, p.Material.Emissive)
			}
		}
	}

	// -lit=true sets positive emissive on led_primary and led_secondary.
	builtLit, _, err := moctgBuildScene(moctgOptions{Style: "underground", Open: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit underground: %v", err)
	}
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "led_primary" || p.Material.Name == "led_secondary" {
			if p.Material.Emissive.X <= 0 && p.Material.Emissive.Y <= 0 && p.Material.Emissive.Z <= 0 {
				t.Fatalf("expected positive emissive on %s when -lit=true, got %+v", p.Material.Name, p.Material.Emissive)
			}
		}
	}

	// Custom width, depth, height overrides produce exact target bounds and valid unit normals.
	builtSized, repSized, err := moctgBuildScene(moctgOptions{
		Style:  "mma",
		Width:  14.0,
		Depth:  11.5,
		Height: 3.4,
		Open:   0.5,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("sized build: %v", err)
	}
	if math.Abs(repSized.BoundsMin[1]) > 1e-4 {
		t.Fatalf("sized not grounded at y=0: %v", repSized.BoundsMin)
	}
	if math.Abs(repSized.Width-14.0) > 1e-3 || math.Abs(repSized.Depth-11.5) > 1e-3 || math.Abs(repSized.Height-3.4) > 1e-3 {
		t.Fatalf("expected 14.0x11.5x3.4, got %.4fx%.4fx%.4f", repSized.Width, repSized.Depth, repSized.Height)
	}
	for _, p := range builtSized.Drawables[0].Parts {
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("non-unit normal after non-uniform scale at %d: %v", i, n)
			}
		}
	}

	// Byte-for-byte determinism for identical options and seed.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := moctgOptions{Style: "cyber", Open: 0.4, Lit: true, Seed: 42}
	if _, err := moctgWriteGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := moctgWriteGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output, byte slices differ (%d vs %d)", len(b1), len(b2))
	}
}

func moctgPartMaxX(built *scenemodel.Built, partName string) float64 {
	maxX := math.Inf(-1)
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name != partName {
				continue
			}
			for _, pos := range p.Mesh.Positions {
				if float64(pos.X) > maxX {
					maxX = float64(pos.X)
				}
			}
		}
	}
	return maxX
}

func TestMeshOctagonRingUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_out", args: []string{"gen", "mesh", "boxing"}},
		{name: "bad_style", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-style", "boxing"}},
		{name: "bad_open_neg", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-open", "-0.1"}},
		{name: "bad_open_high", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-open", "1.2"}},
		{name: "bad_width_zero", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-width", "0"}},
		{name: "bad_depth_neg", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-depth", "-2"}},
		{name: "bad_height_high", args: []string{"gen", "mesh", "boxing", "-o", outPath, "-height", "120"}},
		{name: "extra_arg", args: []string{"gen", "mesh", "boxing", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{moctgCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Non-JSON text output check.
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{moctgCommand}, []string{"gen", "mesh", "boxing", "-o", outPath, "-style", "mma", "-open", "0.25"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=mma") || !strings.Contains(stdout.String(), "open=0.25") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}
