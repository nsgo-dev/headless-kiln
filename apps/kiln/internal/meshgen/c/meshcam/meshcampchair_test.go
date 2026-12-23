package meshcam

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCampChairAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		requiredMats []string
	}{
		{
			name:         "folding",
			requiredMats: []string{"campchair_fabric", "campchair_steel", "campchair_plastic", "campchair_mesh_net", "campchair_enamel"},
		},
		{
			name:         "director",
			requiredMats: []string{"campchair_fabric", "campchair_wood", "campchair_brass", "campchair_enamel"},
		},
		{
			name:         "adirondack",
			requiredMats: []string{"campchair_wood", "campchair_wood_dark", "campchair_brass", "campchair_enamel"},
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mcpchDefaultOptions()
			opts.Style = tc.name
			built, rep, err := mcpchBuild(opts)
			if err != nil {
				t.Fatalf("mcpchBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.7 {
				t.Fatalf("%s height too small: BoundsMax=%v", tc.name, rep.BoundsMax)
			}
			for _, reqMat := range tc.requiredMats {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", tc.name, reqMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", tc.name)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", tc.name, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", tc.name, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", tc.name, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", tc.name, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", tc.name, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshCampChairOptions(t *testing.T) {
	// Target width, depth, height scaling while staying grounded on y=0.
	opts := mcpchDefaultOptions()
	opts.Style = "folding"
	opts.Width = 0.90
	opts.Depth = 0.70
	opts.Height = 1.05
	_, rep, err := mcpchBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled chair not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-0.90) > 1e-3 || math.Abs(rep.Depth-0.70) > 1e-3 || math.Abs(rep.Height-1.05) > 1e-3 {
		t.Fatalf("expected 0.90x0.70x1.05m, got %.4fx%.4fx%.4fm", rep.Width, rep.Depth, rep.Height)
	}

	// Folded state reduces footprint for all 3 styles and stays grounded.
	for _, style := range []string{"folding", "director", "adirondack"} {
		dep := mcpchDefaultOptions()
		dep.Style = style
		dep.Folded = false
		_, depRep, err := mcpchBuild(dep)
		if err != nil {
			t.Fatalf("deployed %s failed: %v", style, err)
		}

		fld := mcpchDefaultOptions()
		fld.Style = style
		fld.Folded = true
		_, fldRep, err := mcpchBuild(fld)
		if err != nil {
			t.Fatalf("folded %s failed: %v", style, err)
		}
		if math.Abs(fldRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("folded %s not grounded: %v", style, fldRep.BoundsMin)
		}
		depArea := depRep.Width * depRep.Depth
		fldArea := fldRep.Width * fldRep.Depth
		if fldArea >= depArea {
			t.Fatalf("expected folded %s footprint (%.4f) < deployed (%.4f)", style, fldArea, depArea)
		}
	}

	// Disabling mug removes enamel mug materials and reduces triangle count.
	withMug := mcpchDefaultOptions()
	withMug.Style = "folding"
	withMug.Mug = true
	_, wmRep, _ := mcpchBuild(withMug)

	noMug := mcpchDefaultOptions()
	noMug.Style = "folding"
	noMug.Mug = false
	_, nmRep, err := mcpchBuild(noMug)
	if err != nil {
		t.Fatalf("mug=false failed: %v", err)
	}
	if nmRep.Triangles >= wmRep.Triangles {
		t.Fatalf("expected mug=false (%d tris) < mug=true (%d tris)", nmRep.Triangles, wmRep.Triangles)
	}
	if slices.Contains(nmRep.Materials, "campchair_enamel") || slices.Contains(nmRep.Materials, "campchair_coffee") {
		t.Fatalf("expected no mug materials when mug=false, got %v", nmRep.Materials)
	}
}

func TestMeshCampChairDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcpchDefaultOptions()
	opts.Style = "director"
	opts.Folded = false
	opts.Mug = true
	opts.Seed = 42

	if _, err := mcpchWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcpchWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB output, got differing bytes (%d vs %d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCampChairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "adirondack.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "campchair",
		"-style", "adirondack",
		"-mug=true",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh campchair adirondack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcpchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "adirondack" || doc.Folded || !doc.Mug ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 4 {
		t.Fatalf("unexpected parsed glTF meshes=%d materials=%d", len(g.Meshes), len(g.Materials))
	}

	// Plain text output path.
	stdout.Reset()
	stderr.Reset()
	outFolded := filepath.Join(dir, "folding_stowed.glb")
	if code := Run([]string{
		"gen", "mesh", "campchair",
		"-style", "folding",
		"-folded",
		"-o", outFolded,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh campchair folding folded exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=folding") || !strings.Contains(stdout.String(), "folded=true") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestMeshCampChairCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "campchair"}},
		{"positional arg", []string{"gen", "mesh", "campchair", "-o", outPath, "extra"}},
		{"bad style", []string{"gen", "mesh", "campchair", "-style", "beanbag", "-o", outPath}},
		{"width out of range", []string{"gen", "mesh", "campchair", "-width", "0.05", "-o", outPath}},
		{"depth out of range", []string{"gen", "mesh", "campchair", "-depth", "9.0", "-o", outPath}},
		{"height out of range", []string{"gen", "mesh", "campchair", "-height", "0.1", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %v", tc.args)
			}
		})
	}
}
