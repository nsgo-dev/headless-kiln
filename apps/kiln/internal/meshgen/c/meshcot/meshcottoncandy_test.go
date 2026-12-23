package meshcot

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
)

func TestMeshCottonCandyAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "cart", minMats: 9},
		{name: "stall", minMats: 10},
		{name: "tabletop", minMats: 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cottoncandy",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh cottoncandy %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mccdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
			}
			if doc.Width <= 0.2 || doc.Depth <= 0.2 || doc.Height <= 0.3 {
				t.Fatalf("expected positive dimensions, got %.3fx%.3fx%.3f", doc.Width, doc.Depth, doc.Height)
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
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := mccdBuildScene(mccdOptions{
				Style:  tc.name,
				Canopy: true,
				Cones:  6,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mccdBuildScene(%s): %v", tc.name, err)
			}
			sawAcrylic := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "acrylic_dome" {
						sawAcrylic = true
						if p.Material.AlphaMode != render3d.AlphaBlend || !p.Material.DoubleSided {
							t.Fatalf("acrylic_dome must be AlphaBlend + DoubleSided, got %+v", p.Material)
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
						n := p.Mesh.Normals[i]
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s non-unit normal at %d: %v (len=%v)", tc.name, p.Material.Name, i, n, l)
						}
					}
				}
			}
			if !sawAcrylic {
				t.Fatalf("style %s missing acrylic_dome material", tc.name)
			}
		})
	}
}

func TestMeshCottonCandyFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Canopy toggle reduces height and triangle count and omits canopy_pink.
	_, repWithCanopy, err := mccdBuildScene(mccdOptions{Style: "cart", Canopy: true, Cones: 6, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("with canopy: %v", err)
	}
	_, repNoCanopy, err := mccdBuildScene(mccdOptions{Style: "cart", Canopy: false, Cones: 6, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("without canopy: %v", err)
	}
	if repNoCanopy.Height >= repWithCanopy.Height {
		t.Fatalf("expected -canopy=false to reduce height: noCanopy=%.3f withCanopy=%.3f", repNoCanopy.Height, repWithCanopy.Height)
	}
	if repNoCanopy.Triangles >= repWithCanopy.Triangles {
		t.Fatalf("expected -canopy=false to reduce triangles: noCanopy=%d withCanopy=%d", repNoCanopy.Triangles, repWithCanopy.Triangles)
	}
	for _, m := range repNoCanopy.Materials {
		if m == "canopy_pink" {
			t.Fatalf("expected canopy_pink omitted when -canopy=false, got %v", repNoCanopy.Materials)
		}
	}

	// Cone count increases triangle count.
	_, repZeroCones, err := mccdBuildScene(mccdOptions{Style: "stall", Canopy: true, Cones: 0, Lit: true, Seed: 2})
	if err != nil {
		t.Fatalf("zero cones: %v", err)
	}
	_, repManyCones, err := mccdBuildScene(mccdOptions{Style: "stall", Canopy: true, Cones: 10, Lit: true, Seed: 2})
	if err != nil {
		t.Fatalf("many cones: %v", err)
	}
	if repManyCones.Triangles <= repZeroCones.Triangles {
		t.Fatalf("expected more cones to add triangles: zero=%d many=%d", repZeroCones.Triangles, repManyCones.Triangles)
	}

	// Lit=false clears emissive on marquee_bulb.
	builtUnlit, _, err := mccdBuildScene(mccdOptions{Style: "stall", Canopy: true, Cones: 4, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Name == "marquee_bulb" {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("expected zero emissive when -lit=false, got %+v", p.Material.Emissive)
			}
		}
	}

	// Explicit width, depth, height overrides produce exact target bounds and valid unit normals.
	builtSized, repSized, err := mccdBuildScene(mccdOptions{
		Style:  "tabletop",
		Width:  0.85,
		Depth:  0.55,
		Height: 0.72,
		Canopy: false,
		Cones:  2,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("sized: %v", err)
	}
	if math.Abs(repSized.BoundsMin[1]) > 1e-4 {
		t.Fatalf("sized not grounded: %v", repSized.BoundsMin)
	}
	if math.Abs(repSized.Width-0.85) > 1e-3 || math.Abs(repSized.Depth-0.55) > 1e-3 || math.Abs(repSized.Height-0.72) > 1e-3 {
		t.Fatalf("expected 0.85x0.55x0.72, got %.4fx%.4fx%.4f", repSized.Width, repSized.Depth, repSized.Height)
	}
	for _, p := range builtSized.Drawables[0].Parts {
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("non-unit normal after non-uniform scale at %d: %v", i, n)
			}
		}
	}

	// Determinism: two writes with identical options produce identical bytes.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := mccdOptions{Style: "cart", Canopy: true, Cones: 6, Lit: true, Seed: 42}
	if _, err := mccdWriteGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := mccdWriteGLB(p2, opts); err != nil {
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

func TestMeshCottonCandyValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_out", args: []string{"gen", "mesh", "cottoncandy"}},
		{name: "bad_style", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-style", "truck"}},
		{name: "bad_cones_neg", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-cones", "-1"}},
		{name: "bad_cones_high", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-cones", "13"}},
		{name: "bad_width", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-width", "0"}},
		{name: "bad_depth", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-depth", "-1"}},
		{name: "bad_height", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "-height", "99"}},
		{name: "extra_arg", args: []string{"gen", "mesh", "cottoncandy", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Non-JSON text output check.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "cottoncandy", "-o", outPath, "-style", "cart"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=cart") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}
