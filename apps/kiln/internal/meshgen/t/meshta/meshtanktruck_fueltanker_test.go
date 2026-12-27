package meshta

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

func TestMeshFuelTankerAllStyles(t *testing.T) {
	cases := []struct {
		style    string
		material string
		wantMat  string
		lit      bool
		wantSM   int
	}{
		{"highway", "auto", "stainless", false, 11},
		{"airfield", "auto", "olive", true, 11},
		{"cryo", "auto", "cryo", true, 11},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			args := []string{
				"gen", "mesh", "tanktruck",
				"-style", tc.style,
				"-material", tc.material,
				"-json",
				"-o", outPath,
			}
			if tc.lit {
				args = append(args, "-lit")
			}
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mfltkCommand}, args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh tanktruck %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mfltkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.wantMat {
				t.Fatalf("style %s: got material=%q, want %q", tc.style, doc.Material, tc.wantMat)
			}
			if doc.Lit != tc.lit || doc.HasEmissive != tc.lit {
				t.Fatalf("style %s: got lit=%t hasEmissive=%t, want %t", tc.style, doc.Lit, doc.HasEmissive, tc.lit)
			}
			if doc.Submeshes != tc.wantSM {
				t.Fatalf("style %s: got submeshes=%d, want %d", tc.style, doc.Submeshes, tc.wantSM)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.style, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.style, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 || doc.Length <= 0 || doc.Width <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s: invalid dimensions %+v", tc.style, doc)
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
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshFuelTankerMeshValidity(t *testing.T) {
	styles := []string{"highway", "airfield", "cryo"}
	for _, style := range styles {
		built, rep, err := mfltkBuild(mfltkOptions{
			Style:    style,
			Material: "auto",
			Lit:      true,
			Seed:     42,
		})
		if err != nil {
			t.Fatalf("mfltkBuild(%s): %v", style, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s: minY=%v, want 0", style, rep.BoundsMin[1])
		}
		if math.Abs((rep.BoundsMin[0]+rep.BoundsMax[0])*0.5) > 1e-3 ||
			math.Abs((rep.BoundsMin[2]+rep.BoundsMax[2])*0.5) > 1e-3 {
			t.Fatalf("style %s: not centered on XZ: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
		}

		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
				}
				if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
						style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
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
				for i, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s: index %d out of range [0,%d) at %d", style, p.Material.Name, idx, nPos, i)
					}
				}
			}
		}
	}
}

func TestMeshFuelTankerCustomDimensionsAndMaterials(t *testing.T) {
	built, rep, err := mfltkBuild(mfltkOptions{
		Style:    "highway",
		Length:   14.0,
		Width:    2.8,
		Height:   3.9,
		Material: "weathered",
		Lit:      false,
		Seed:     7,
	})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if math.Abs(rep.Length-14.0) > 1e-3 || math.Abs(rep.Width-2.8) > 1e-3 || math.Abs(rep.Height-3.9) > 1e-3 {
		t.Fatalf("expected scaled dims 14.0x2.8x3.9, got %.4fx%.4fx%.4f", rep.Length, rep.Width, rep.Height)
	}
	if rep.Material != "weathered" || rep.HasEmissive {
		t.Fatalf("unexpected material/emissive: material=%q hasEmissive=%t", rep.Material, rep.HasEmissive)
	}

	stainlessBuilt, _, err := mfltkBuild(mfltkOptions{
		Style:    "highway",
		Material: "stainless",
		Seed:     7,
	})
	if err != nil {
		t.Fatalf("stainless build: %v", err)
	}
	weatheredShell := built.Drawables[0].Parts[0].Material
	stainlessShell := stainlessBuilt.Drawables[0].Parts[0].Material
	if weatheredShell.Roughness <= stainlessShell.Roughness || weatheredShell.Metallic >= stainlessShell.Metallic {
		t.Fatalf("expected weathered shell rougher/less metallic than stainless: weathered=(r=%.2f,m=%.2f) stainless=(r=%.2f,m=%.2f)",
			weatheredShell.Roughness, weatheredShell.Metallic, stainlessShell.Roughness, stainlessShell.Metallic)
	}
}

func TestMeshFuelTankerDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mfltkOptions{
		Style:    "cryo",
		Length:   13.8,
		Width:    3.2,
		Height:   4.2,
		Material: "painted",
		Lit:      true,
		Seed:     2026,
	}
	repA, err := mfltkWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mfltkWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("write B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
}

func TestMeshFuelTankerPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "airfield.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfltkCommand}, []string{
		"gen", "mesh", "tanktruck",
		"-style", "airfield",
		"-material", "olive",
		"-lit",
		"-seed", "9",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tanktruck plain exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=airfield") ||
		!strings.Contains(out, "material=olive") || !strings.Contains(out, "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshFuelTankerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tanktruck"},
		{"gen", "mesh", "tanktruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-material", "titanium", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "tanktruck", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mfltkCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfltkCommand}, []string{"gen", "mesh", "tanktruck", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("-h: got exit %d, want ExitOK; stderr=%s", code, stderr.String())
	}
}
