package meshcof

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

func TestMeshCoffeeTableAllStyles(t *testing.T) {
	styles := []string{"modern", "rustic", "kotatsu"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mcfftBuild(mcfftOptions{
				Style:  style,
				Shelf:  true,
				Drawer: true,
				Props:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcfftBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.Width < 0.8 || rep.Depth < 0.5 || rep.Height < 0.35 {
				t.Fatalf("%s unexpectedly small dimensions: w=%.2f d=%.2f h=%.2f", style, rep.Width, rep.Depth, rep.Height)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s part %q has 0 vertices", style, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q non-finite pos[%d]=%v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %q non-unit normal[%d] len=%v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %q non-finite uv[%d]=%v", style, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", style, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}

			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mcfftWriteGLB(outPath, mcfftOptions{
				Style:  style,
				Shelf:  true,
				Drawer: true,
				Props:  true,
				Seed:   42,
			}); err != nil {
				t.Fatalf("mcfftWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb(%s): %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s GLB material count=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshCoffeeTableTogglesAndMaterials(t *testing.T) {
	// Toggle props off on modern table.
	_, repFull, err := mcfftBuild(mcfftOptions{
		Style:  "modern",
		Shelf:  true,
		Drawer: true,
		Props:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("modern full build: %v", err)
	}
	_, repBare, err := mcfftBuild(mcfftOptions{
		Style:  "modern",
		Shelf:  false,
		Drawer: false,
		Props:  false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("modern bare build: %v", err)
	}
	if repBare.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without shelf/drawer/props: bare=%d full=%d", repBare.Triangles, repFull.Triangles)
	}
	for _, mName := range repBare.Materials {
		if mName == "coffeetable_ceramic" || mName == "coffeetable_book" || mName == "coffeetable_pages" {
			t.Fatalf("did not expect prop material %q when -props=false", mName)
		}
	}

	// Toggle futon skirt off on kotatsu table.
	_, repKotatsuBare, err := mcfftBuild(mcfftOptions{
		Style:  "kotatsu",
		Shelf:  false,
		Drawer: false,
		Props:  false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("kotatsu bare build: %v", err)
	}
	for _, mName := range repKotatsuBare.Materials {
		if mName == "coffeetable_fabric" || mName == "coffeetable_metal" {
			t.Fatalf("did not expect %q on kotatsu with -shelf=false -drawer=false", mName)
		}
	}

	// Material presets alter wood BaseColor.
	builtWalnut, repWalnut, err := mcfftBuild(mcfftOptions{Style: "modern", Material: "walnut", Props: false, Seed: 1})
	if err != nil {
		t.Fatalf("walnut build: %v", err)
	}
	builtEbony, repEbony, err := mcfftBuild(mcfftOptions{Style: "modern", Material: "ebony", Props: false, Seed: 1})
	if err != nil {
		t.Fatalf("ebony build: %v", err)
	}
	if repWalnut.Material != "walnut" || repEbony.Material != "ebony" {
		t.Fatalf("unexpected material names: walnut=%q ebony=%q", repWalnut.Material, repEbony.Material)
	}
	if builtWalnut.Drawables[0].Parts[0].Material.BaseColor == builtEbony.Drawables[0].Parts[0].Material.BaseColor {
		t.Fatalf("expected different wood base colors for walnut vs ebony")
	}

	// Custom dimensions produce exact table bounds when props are off.
	_, repCustom, err := mcfftBuild(mcfftOptions{
		Style:    "modern",
		Material: "cherry",
		Width:    1.45,
		Depth:    0.72,
		Height:   0.46,
		Shelf:    true,
		Drawer:   true,
		Props:    false,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("custom dimensions build: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom table not grounded: boundsMin=%v", repCustom.BoundsMin)
	}
	if math.Abs(repCustom.Width-1.45) > 1e-3 || math.Abs(repCustom.Depth-0.72) > 1e-3 || math.Abs(repCustom.Height-0.46) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f), want (1.45, 0.72, 0.46)",
			repCustom.Width, repCustom.Depth, repCustom.Height)
	}
}

func TestMeshCoffeeTableDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcfftOptions{
		Style:  "rustic",
		Shelf:  true,
		Drawer: true,
		Props:  true,
		Seed:   99,
	}
	if _, err := mcfftWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcfftWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshCoffeeTableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "coffeetable",
		"-style", "modern",
		"-material", "walnut",
		"-width", "1.30",
		"-depth", "0.70",
		"-height", "0.44",
		"-shelf=true",
		"-drawer=true",
		"-props=true",
		"-seed", "12",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh coffeetable modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcfftResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Style != "modern" || doc.Material != "walnut" || !doc.Shelf || !doc.Drawer || !doc.Props ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outModern)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for kotatsu style.
	outKotatsu := filepath.Join(dir, "kotatsu.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "coffeetable",
		"-style", "kotatsu",
		"-shelf=true",
		"-props=false",
		"-o", outKotatsu,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh coffeetable kotatsu exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKotatsu) || !strings.Contains(stdout.String(), "style=kotatsu") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCoffeeTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "coffeetable"},
		{"gen", "mesh", "coffeetable", "extra.glb", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-material", "bamboo", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-width", "0", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-width", "-1.2", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-depth", "-0.6", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-height", "0", "-o", outPath},
		{"gen", "mesh", "coffeetable", "-height", "-0.4", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestMeshCoffeeTableTop checks that a modern table with a wooden top has no glass, and as large a top as with it.
func TestMeshCoffeeTableTop(t *testing.T) {
	size := map[string][2]float64{}
	for _, top := range []string{"glass", "wood"} {
		built, rep, err := mcfftBuild(mcfftOptions{Style: "modern", Top: top, Shelf: true, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		glass := false
		for _, p := range built.Drawables[0].Parts {
			glass = glass || strings.Contains(p.Material.Name, "glass")
		}
		if glass != (top == "glass") {
			t.Errorf("-top %s has glass: %v", top, glass)
		}
		size[top] = [2]float64{rep.Width, rep.Depth}
	}
	if size["glass"] != size["wood"] {
		t.Errorf("the tables differ in size: %v", size)
	}
}
