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
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshCrystalLampStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
		maxHeight    float64
	}{
		{"elven", 5, 3.0, 3.8},
		{"dwarven", 5, 1.3, 1.8},
		{"lantern", 5, 0.4, 0.6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mclmpBuild(mclmpOptions{
				style: tc.name,
				lit:   true,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("mclmpBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded on Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.Height < tc.minHeight || rep.Height > tc.maxHeight {
				t.Fatalf("%s: height=%v outside [%v, %v]", tc.name, rep.Height, tc.minHeight, tc.maxHeight)
			}

			foundCrystal := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite uv at %d: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nPos)
						}
					}
					if strings.Contains(p.Material.Name, "crystal") {
						foundCrystal = true
						if p.Material.AlphaMode != render3d.AlphaBlend {
							t.Fatalf("%s crystal material expected AlphaBlend, got %v", tc.name, p.Material.AlphaMode)
						}
						if p.Material.Emissive.X <= 0 && p.Material.Emissive.Y <= 0 && p.Material.Emissive.Z <= 0 {
							t.Fatalf("%s crystal material expected non-zero emissive when lit=true", tc.name)
						}
					}
				}
			}
			if !foundCrystal {
				t.Fatalf("%s: missing crystal material part", tc.name)
			}
		})
	}
}

func TestMeshCrystalLampDimensionsAndLit(t *testing.T) {
	// Anisotropic dimension overrides maintain exact requested dimensions, Y=0 grounding, and unit normals.
	built, rep, err := mclmpBuild(mclmpOptions{
		style:  "dwarven",
		width:  0.80,
		depth:  0.65,
		height: 2.20,
		lit:    false,
		seed:   3,
	})
	if err != nil {
		t.Fatalf("mclmpBuild anisotropic failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-0.80) > 1e-3 || math.Abs(rep.Depth-0.65) > 1e-3 || math.Abs(rep.Height-2.20) > 1e-3 {
		t.Fatalf("dimension mismatch: got %.4fx%.4fx%.4f, want 0.80x0.65x2.20", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after anisotropic scale at %d: len=%v", i, l)
				}
			}
			if strings.Contains(p.Material.Name, "crystal") {
				if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
					t.Fatalf("expected zero emissive when lit=false, got %v", p.Material.Emissive)
				}
			}
		}
	}
}

func TestMeshCrystalLampDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mclmpOptions{
		style:  "elven",
		height: 3.2,
		lit:    true,
		seed:   42,
	}
	if _, err := mclmpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mclmpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.seed = 99
	if _, err := mclmpWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB output for identical seed/options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshCrystalLampCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "lantern.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "crystallamp",
		"-style", "lantern",
		"-height", "0.52",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crystallamp exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "lantern" || !doc.Lit || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}
	if math.Abs(doc.Height-0.52) > 1e-3 {
		t.Fatalf("expected height 0.52, got %v", doc.Height)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for elven style.
	outElven := filepath.Join(dir, "elven.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "crystallamp",
		"-style", "elven",
		"-o", outElven,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crystallamp elven exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outElven) || !strings.Contains(stdout.String(), "style=elven") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCrystalLampCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crystallamp"},
		{"gen", "mesh", "crystallamp", "extra.glb", "-o", outPath},
		{"gen", "mesh", "crystallamp", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "crystallamp", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "crystallamp", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "crystallamp", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
