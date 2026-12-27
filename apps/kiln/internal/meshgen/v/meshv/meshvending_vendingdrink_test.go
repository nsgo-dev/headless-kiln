package meshv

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshVendingDrinkStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
		maxHeight    float64
	}{
		{"japanese", 10, 1.75, 1.92},
		{"american", 10, 1.78, 1.95},
		{"cyber", 10, 1.90, 2.08},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mvnddBuild(mvnddOptions{
				style:    tc.name,
				material: "auto",
				lit:      true,
				seed:     7,
			})
			if err != nil {
				t.Fatalf("mvnddBuild(%s) failed: %v", tc.name, err)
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

			foundGlass := false
			lampCount := 0
			drinkCount := 0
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
					if strings.Contains(p.Material.Name, "glass") {
						foundGlass = true
						if p.Material.AlphaMode != render3d.AlphaBlend {
							t.Fatalf("%s glass material expected AlphaBlend, got %v", tc.name, p.Material.AlphaMode)
						}
					}
					if strings.Contains(p.Material.Name, "lamp") {
						lampCount++
						if p.Material.Emissive.X <= 0 && p.Material.Emissive.Y <= 0 && p.Material.Emissive.Z <= 0 {
							t.Fatalf("%s lamp material %s expected non-zero emissive when lit=true", tc.name, p.Material.Name)
						}
					}
					if strings.Contains(p.Material.Name, "drink") {
						drinkCount++
					}
				}
			}
			if !foundGlass {
				t.Fatalf("%s: missing glass material part", tc.name)
			}
			if lampCount < 2 {
				t.Fatalf("%s: expected >= 2 lamp material parts, got %d", tc.name, lampCount)
			}
			if drinkCount < 4 {
				t.Fatalf("%s: expected 4 drink color submeshes, got %d", tc.name, drinkCount)
			}
		})
	}
}

func TestMeshVendingDrinkLitAndMaterialPresets(t *testing.T) {
	for _, style := range []string{"japanese", "american", "cyber"} {
		t.Run(style+"_unlit", func(t *testing.T) {
			builtUnlit, _, err := mvnddBuild(mvnddOptions{
				style:    style,
				material: "auto",
				lit:      false,
				seed:     5,
			})
			if err != nil {
				t.Fatalf("build unlit %s: %v", style, err)
			}
			for _, d := range builtUnlit.Drawables {
				for _, p := range d.Parts {
					if strings.Contains(p.Material.Name, "lamp") {
						if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
							t.Fatalf("%s: expected zero emissive when lit=false on %s, got %v", style, p.Material.Name, p.Material.Emissive)
						}
					}
				}
			}
		})
	}

	presets := []string{"enamel", "retro", "stainless", "weathered", "neon"}
	seenBodyNames := make(map[string]bool)
	for _, mat := range presets {
		_, rep, err := mvnddBuild(mvnddOptions{
			style:    "japanese",
			material: mat,
			lit:      true,
			seed:     3,
		})
		if err != nil {
			t.Fatalf("material preset %s failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("expected resolved material %q, got %q", mat, rep.Material)
		}
		if len(rep.Materials) == 0 {
			t.Fatalf("material preset %s returned empty materials", mat)
		}
		seenBodyNames[rep.Materials[0]] = true
	}
	if len(seenBodyNames) != len(presets) {
		t.Fatalf("expected %d distinct body material names across presets, got %d", len(presets), len(seenBodyNames))
	}
}

func TestMeshVendingDrinkDimensionsAndNormals(t *testing.T) {
	built, rep, err := mvnddBuild(mvnddOptions{
		style:    "cyber",
		material: "stainless",
		width:    1.30,
		depth:    0.92,
		height:   2.15,
		lit:      false,
		seed:     3,
	})
	if err != nil {
		t.Fatalf("mvnddBuild anisotropic failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-1.30) > 1e-3 || math.Abs(rep.Depth-0.92) > 1e-3 || math.Abs(rep.Height-2.15) > 1e-3 {
		t.Fatalf("dimension mismatch: got %.4fx%.4fx%.4f, want 1.30x0.92x2.15", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after anisotropic scale at %d: len=%v", i, l)
				}
			}
		}
	}
}

func TestMeshVendingDrinkDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mvnddOptions{
		style:    "japanese",
		material: "auto",
		height:   1.85,
		lit:      true,
		seed:     42,
	}
	if _, err := mvnddWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mvnddWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.seed = 99
	if _, err := mvnddWriteGLB(outC, optsDiff); err != nil {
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

func TestMeshVendingDrinkCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "american.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mvnddCommand}, []string{
		"gen", "mesh", "vending",
		"-style", "american",
		"-material", "retro",
		"-height", "1.90",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vending exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvnddResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "american" || doc.Material != "retro" || !doc.Lit ||
		doc.Submeshes != 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}
	if math.Abs(doc.Height-1.90) > 1e-3 {
		t.Fatalf("expected height 1.90, got %v", doc.Height)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 10 {
		t.Fatalf("expected 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for japanese style.
	outJP := filepath.Join(dir, "japanese.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mvnddCommand}, []string{
		"gen", "mesh", "vending",
		"-style", "japanese",
		"-o", outJP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vending japanese exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outJP) || !strings.Contains(stdout.String(), "style=japanese") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshVendingDrinkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "vending"},
		{"gen", "mesh", "vending", "extra.glb", "-o", outPath},
		{"gen", "mesh", "vending", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "vending", "-material", "unknown", "-o", outPath},
		{"gen", "mesh", "vending", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "vending", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "vending", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mvnddCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
