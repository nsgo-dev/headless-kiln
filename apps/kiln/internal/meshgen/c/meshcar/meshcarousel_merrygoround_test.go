package meshcar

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

func TestMeshMerryGoRoundAllStyles(t *testing.T) {
	cases := []struct {
		style        string
		minSubmeshes int
		reqMaterials []string
	}{
		{
			style:        "classic",
			minSubmeshes: 7,
			reqMaterials: []string{"merrygoround_iron", "merrygoround_chrome", "merrygoround_rubber", "merrygoround_steel_red", "merrygoround_steel_blue"},
		},
		{
			style:        "seated",
			minSubmeshes: 5,
			reqMaterials: []string{"merrygoround_iron", "merrygoround_chrome", "merrygoround_rubber", "merrygoround_hdpe", "merrygoround_steel_yellow"},
		},
		{
			style:        "fairground",
			minSubmeshes: 6,
			reqMaterials: []string{"merrygoround_iron", "merrygoround_timber", "merrygoround_brass", "merrygoround_canvas_cream", "merrygoround_canvas_crimson"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mmrgdDefaultOptions()
			opts.Style = tc.style
			built, rep, err := mmrgdBuild(opts)
			if err != nil {
				t.Fatalf("mmrgdBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected report for %s: %+v", tc.style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", tc.style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("%s height too small: BoundsMax=%v", tc.style, rep.BoundsMax)
			}
			for _, reqMat := range tc.reqMaterials {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", tc.style, reqMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", tc.style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", tc.style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", tc.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", tc.style, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", tc.style, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", tc.style, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", tc.style, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshMerryGoRoundOptions(t *testing.T) {
	// Target radius and height scaling while staying grounded on y=0.
	opts := mmrgdDefaultOptions()
	opts.Style = "classic"
	opts.Radius = 2.0
	opts.Height = 1.4
	_, rep, err := mmrgdBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled merry-go-round not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Radius-2.0) > 1e-3 || math.Abs(rep.Height-1.4) > 1e-3 {
		t.Fatalf("expected radius=2.0 height=1.4, got radius=%.4f height=%.4f", rep.Radius, rep.Height)
	}

	// Varying -bars increases geometry count cleanly.
	bars3 := mmrgdDefaultOptions()
	bars3.Style = "classic"
	bars3.Bars = 3
	_, rep3, err := mmrgdBuild(bars3)
	if err != nil {
		t.Fatalf("bars=3 failed: %v", err)
	}

	bars8 := mmrgdDefaultOptions()
	bars8.Style = "classic"
	bars8.Bars = 8
	_, rep8, err := mmrgdBuild(bars8)
	if err != nil {
		t.Fatalf("bars=8 failed: %v", err)
	}
	if rep8.Triangles <= rep3.Triangles {
		t.Fatalf("expected bars=8 (%d tris) > bars=3 (%d tris)", rep8.Triangles, rep3.Triangles)
	}

	// Varying -spin rotates the spinning deck cleanly while keeping grounded Y=0.
	spin0 := mmrgdDefaultOptions()
	spin0.Style = "seated"
	spin0.Spin = 0
	built0, _, err := mmrgdBuild(spin0)
	if err != nil {
		t.Fatalf("spin=0 failed: %v", err)
	}

	spin45 := mmrgdDefaultOptions()
	spin45.Style = "seated"
	spin45.Spin = 45
	built45, rep45, err := mmrgdBuild(spin45)
	if err != nil {
		t.Fatalf("spin=45 failed: %v", err)
	}
	if rep45.Spin != 45 || math.Abs(rep45.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected spun report: %+v", rep45)
	}

	// Verify vertex positions actually changed between spin=0 and spin=45.
	moved := false
	for pi := range built0.Drawables[0].Parts {
		p0 := built0.Drawables[0].Parts[pi].Mesh.Positions
		p45 := built45.Drawables[0].Parts[pi].Mesh.Positions
		for vi := range p0 {
			if math.Abs(float64(p0[vi].X-p45[vi].X)) > 1e-3 || math.Abs(float64(p0[vi].Z-p45[vi].Z)) > 1e-3 {
				moved = true
				break
			}
		}
		if moved {
			break
		}
	}
	if !moved {
		t.Fatalf("expected spin=45 to rotate upper deck vertices relative to spin=0")
	}
}

func TestMeshMerryGoRoundDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmrgdDefaultOptions()
	opts.Style = "fairground"
	opts.Bars = 6
	opts.Spin = 27.5
	opts.Seed = 42

	if _, err := mmrgdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmrgdWriteGLB(outB, opts); err != nil {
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

func TestMeshMerryGoRoundCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFair := filepath.Join(dir, "fairground.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mmrgdCommand}, []string{
		"gen", "mesh", "carousel",
		"-style", "fairground",
		"-radius", "2.1",
		"-bars", "6",
		"-spin-angle", "30",
		"-seed", "7",
		"-json",
		"-o", outFair,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carousel fairground exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmrgdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFair ||
		doc.Style != "fairground" || doc.Bars != 6 || doc.Spin != 30 ||
		math.Abs(doc.Radius-2.1) > 1e-3 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outFair)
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

	// Plain text run for seated style.
	outSeated := filepath.Join(dir, "seated.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mmrgdCommand}, []string{
		"gen", "mesh", "carousel",
		"-style", "seated",
		"-bars", "5",
		"-o", outSeated,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carousel seated exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSeated) || !strings.Contains(stdout.String(), "style=seated") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMerryGoRoundCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "carousel"},
		{"gen", "mesh", "carousel", "extra.glb", "-o", outPath},
		{"gen", "mesh", "carousel", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "carousel", "-radius", "0.2", "-o", outPath},
		{"gen", "mesh", "carousel", "-radius", "6.0", "-o", outPath},
		{"gen", "mesh", "carousel", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "carousel", "-height", "7.0", "-o", outPath},
		{"gen", "mesh", "carousel", "-bars", "2", "-o", outPath},
		{"gen", "mesh", "carousel", "-bars", "9", "-o", outPath},
		{"gen", "mesh", "carousel", "-spin-angle", "400", "-o", outPath},
		{"gen", "mesh", "carousel", "-spin-angle", "-400", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mmrgdCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
