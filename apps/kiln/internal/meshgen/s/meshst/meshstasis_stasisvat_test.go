package meshst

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

func TestMeshStasisVatAllStyles(t *testing.T) {
	styles := []string{"biopod", "cloning", "hazmat"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mstsvBuild(mstsvOptions{
				Style:    style,
				Material: "clinical",
				Width:    1.5,
				Depth:    1.4,
				Height:   2.6,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mstsvBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s expected HasEmissive=true when Lit=true", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 2.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", style, rep.BoundsMax)
			}

			sawGlassBlend := false
			sawFluidBlend := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "stasisvat_glass" && p.Material.AlphaMode == render3d.AlphaBlend {
						sawGlassBlend = true
					}
					if p.Material.Name == "stasisvat_fluid" && p.Material.AlphaMode == render3d.AlphaBlend {
						sawFluidBlend = true
					}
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
						if math.Abs(l-1.0) > 1e-3 {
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
			if !sawGlassBlend || !sawFluidBlend {
				t.Fatalf("%s expected translucent AlphaBlend glass (%t) and fluid (%t)", style, sawGlassBlend, sawFluidBlend)
			}

			// Verify GLB round-trip for every style.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mstsvWriteGLB(outPath, mstsvOptions{
				Style:    style,
				Material: "clinical",
				Width:    1.5,
				Depth:    1.4,
				Height:   2.6,
				Lit:      true,
				Seed:     42,
			}); err != nil {
				t.Fatalf("mstsvWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s glb materials=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshStasisVatMaterialsAndLitToggle(t *testing.T) {
	materials := []string{"clinical", "biohazard", "xenotech", "weathered"}
	for _, mat := range materials {
		_, repLit, err := mstsvBuild(mstsvOptions{
			Style:    "cloning",
			Material: mat,
			Width:    1.4,
			Depth:    1.4,
			Height:   2.6,
			Lit:      true,
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("material %s lit: %v", mat, err)
		}
		if !repLit.HasEmissive {
			t.Fatalf("material %s expected HasEmissive=true", mat)
		}

		_, repDark, err := mstsvBuild(mstsvOptions{
			Style:    "cloning",
			Material: mat,
			Width:    1.4,
			Depth:    1.4,
			Height:   2.6,
			Lit:      false,
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("material %s unlit: %v", mat, err)
		}
		if repDark.HasEmissive {
			t.Fatalf("material %s expected HasEmissive=false when Lit=false", mat)
		}
	}
}

func TestMeshStasisVatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mstsvOptions{
		Style:    "biopod",
		Material: "xenotech",
		Width:    1.6,
		Depth:    1.6,
		Height:   2.8,
		Lit:      true,
		Seed:     123,
	}
	if _, err := mstsvWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstsvWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 999
	if _, err := mstsvWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshStasisVatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHazmat := filepath.Join(dir, "hazmat.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mstsvCommand}, []string{
		"gen", "mesh", "stasis",
		"-style", "hazmat",
		"-material", "biohazard",
		"-width", "1.8",
		"-depth", "1.6",
		"-height", "2.9",
		"-lit",
		"-seed", "19",
		"-json",
		"-o", outHazmat,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis hazmat exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstsvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHazmat ||
		doc.Style != "hazmat" || doc.Material != "biohazard" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Plain text run for biopod with -lit=false.
	outPod := filepath.Join(dir, "biopod.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mstsvCommand}, []string{
		"gen", "mesh", "stasis",
		"-style", "biopod",
		"-material", "weathered",
		"-lit=false",
		"-o", outPod,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis biopod exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPod) || !strings.Contains(stdout.String(), "style=biopod") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// -h must print help and exit OK.
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mstsvCommand}, []string{"gen", "mesh", "stasis", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis -h exit %d, stderr=%s", code, stderr.String())
	}
}

func TestMeshStasisVatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stasis"},
		{"gen", "mesh", "stasis", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stasis", "-material", "unknown", "-o", outPath},
		{"gen", "mesh", "stasis", "-width", "0", "-o", outPath},
		{"gen", "mesh", "stasis", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "stasis", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mstsvCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
