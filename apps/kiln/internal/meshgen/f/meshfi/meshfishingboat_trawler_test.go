package meshfi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshTrawlerAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{mtrwlStyleStern, mtrwlStyleShrimp, mtrwlStyleWooden}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mtrwlBuildModel(mtrwlOptions{
				Style:  style,
				Width:  5.6,
				Depth:  15.0,
				Height: 6.4,
				Booms:  0.7,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mtrwlBuildModel(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 9 {
				t.Fatalf("expected at least 9 material submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if !slices.Contains(rep.Materials, "trawler_emissive") {
				t.Fatalf("expected trawler_emissive material when lit=true for %s, got %v", style, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("expected full height >= %.2f for %s, got max=%v", rep.Height*0.95, style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv %d non-finite: %v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("part %s index %d out of range: %d >= %d", p.Material.Name, i, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshTrawlerDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	opts := mtrwlOptions{
		Style:  mtrwlStyleStern,
		Width:  5.4,
		Depth:  14.5,
		Height: 6.2,
		Booms:  0.7,
		Lit:    true,
		Seed:   123,
	}
	if _, err := mtrwlWriteGLB(out1, opts); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := mtrwlWriteGLB(out2, opts); err != nil {
		t.Fatalf("write det2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d differing bytes", len(b1), len(b2))
	}

	// Verify lit=false swaps emissive to glass.
	_, repUnlit, err := mtrwlBuildModel(mtrwlOptions{
		Style:  mtrwlStyleWooden,
		Width:  4.8,
		Depth:  12.0,
		Height: 5.5,
		Booms:  0.5,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if slices.Contains(repUnlit.Materials, "trawler_emissive") {
		t.Fatalf("expected no trawler_emissive when lit=false, got %v", repUnlit.Materials)
	}
	if !slices.Contains(repUnlit.Materials, "trawler_glass") {
		t.Fatalf("expected trawler_glass when lit=false, got %v", repUnlit.Materials)
	}

	// Verify -booms deploys shrimp outriggers much wider when booms=1.0 vs booms=0.0.
	_, repStowed, err := mtrwlBuildModel(mtrwlOptions{
		Style:  mtrwlStyleShrimp,
		Width:  5.4,
		Depth:  14.5,
		Height: 6.2,
		Booms:  0.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("shrimp stowed: %v", err)
	}
	_, repDeployed, err := mtrwlBuildModel(mtrwlOptions{
		Style:  mtrwlStyleShrimp,
		Width:  5.4,
		Depth:  14.5,
		Height: 6.2,
		Booms:  1.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("shrimp deployed: %v", err)
	}
	stowedSpanX := repStowed.BoundsMax[0] - repStowed.BoundsMin[0]
	deployedSpanX := repDeployed.BoundsMax[0] - repDeployed.BoundsMin[0]
	if deployedSpanX <= stowedSpanX+3.0 {
		t.Fatalf("expected deployed shrimp outriggers wider than stowed: deployed=%.2f stowed=%.2f", deployedSpanX, stowedSpanX)
	}

	// Verify custom dimensions affect bounds.
	_, repSmall, err := mtrwlBuildModel(mtrwlOptions{Style: mtrwlStyleStern, Width: 3.5, Depth: 9.0, Height: 4.5, Booms: 0.6, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("small stern: %v", err)
	}
	_, repLarge, err := mtrwlBuildModel(mtrwlOptions{Style: mtrwlStyleStern, Width: 8.5, Depth: 24.0, Height: 9.5, Booms: 0.6, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("large stern: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]+3.5 {
		t.Fatalf("expected large stern taller than small: %.2f vs %.2f", repLarge.BoundsMax[1], repSmall.BoundsMax[1])
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2]-repSmall.BoundsMin[2])+10.0 {
		t.Fatalf("expected large stern longer than small")
	}
}

func TestMeshTrawlerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outShrimp := filepath.Join(dir, "shrimp.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mtrwlCommand}, []string{
		"gen", "mesh", "fishingboat",
		"-style", "shrimp",
		"-width", "5.8",
		"-depth", "15.5",
		"-height", "6.6",
		"-booms", "0.85",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outShrimp,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fishingboat shrimp exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrwlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outShrimp ||
		doc.Style != "shrimp" || !doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Verify GLB decodes cleanly with pkg/gltf.
	glbData, err := os.ReadFile(outShrimp)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(parsed.Materials) < 9 {
		t.Fatalf("expected at least 9 materials in exported GLB, got %d", len(parsed.Materials))
	}

	// Plain text mode check for wooden trawler.
	outWooden := filepath.Join(dir, "wooden.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mtrwlCommand}, []string{
		"gen", "mesh", "fishingboat",
		"-style", "wooden",
		"-booms", "0.4",
		"-lit=false",
		"-o", outWooden,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fishingboat wooden exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWooden) ||
		!strings.Contains(stdout.String(), "style=wooden") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrawlerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fishingboat"},
		{"gen", "mesh", "fishingboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-width", "2.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-width", "15.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-depth", "40.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-height", "20.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-booms", "-0.1", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-booms", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mtrwlCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
