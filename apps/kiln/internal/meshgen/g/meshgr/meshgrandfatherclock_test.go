package meshgr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshGrandfatherClockAllStyles(t *testing.T) {
	styles := []string{"colonial", "gothic", "modern"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "grandfatherclock",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgfckResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != style {
				t.Fatalf("expected style %q, got %q", style, doc.Style)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
				t.Fatalf("insufficient geometry for %s: verts=%d tris=%d submeshes=%d", style, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-mgfckDefaultHeight) > 0.15 {
				t.Fatalf("style %s height mismatch: expected near %.2f, got %.4f", style, mgfckDefaultHeight, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) < 7 {
				t.Fatalf("style %s expected >= 7 materials, got %d", style, len(g.Materials))
			}

			built, _, err := mgfckBuild(mgfckOptions{
				style:  style,
				width:  mgfckDefaultWidth,
				depth:  mgfckDefaultDepth,
				height: mgfckDefaultHeight,
				hour:   mgfckDefaultHour,
				minute: mgfckDefaultMinute,
				swing:  mgfckDefaultSwing,
				lit:    true,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mgfckBuild(%s) failed: %v", style, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nPos := len(part.Mesh.Positions)
					if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s attribute length mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", style, part.Material.Name, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if !mgfckIsFinite3(float64(p.X), float64(p.Y), float64(p.Z)) {
							t.Fatalf("style %s part %s has non-finite vertex %v", style, part.Material.Name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						if !mgfckIsFinite3(float64(n.X), float64(n.Y), float64(n.Z)) {
							t.Fatalf("style %s part %s has non-finite normal %v", style, part.Material.Name, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal %v (len=%.5f)", style, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s has non-finite uv %v", style, part.Material.Name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s index %d out of range %d", style, part.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshGrandfatherClockTimeSwingAndLit(t *testing.T) {
	// 1. Hour & minute hand variation.
	bTimeA, _, err := mgfckBuild(mgfckOptions{
		style: "colonial", width: 0.56, depth: 0.34, height: 2.15,
		hour: 3, minute: 0, swing: 0, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("timeA build failed: %v", err)
	}
	bTimeB, _, err := mgfckBuild(mgfckOptions{
		style: "colonial", width: 0.56, depth: 0.34, height: 2.15,
		hour: 9, minute: 30, swing: 0, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("timeB build failed: %v", err)
	}
	if mgfckPartCentroidX(bTimeA, "grandfatherclock_hands_and_chains") <= mgfckPartCentroidX(bTimeB, "grandfatherclock_hands_and_chains") {
		t.Fatalf("expected 03:00 hands to shift +X relative to 09:30 hands")
	}

	// 2. Pendulum swing deflection (-1 vs +1).
	bSwingNeg, _, err := mgfckBuild(mgfckOptions{
		style: "gothic", width: 0.56, depth: 0.34, height: 2.15,
		hour: 10, minute: 10, swing: -1.0, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("swing -1 build failed: %v", err)
	}
	bSwingPos, _, err := mgfckBuild(mgfckOptions{
		style: "gothic", width: 0.56, depth: 0.34, height: 2.15,
		hour: 10, minute: 10, swing: 1.0, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("swing +1 build failed: %v", err)
	}
	cxNeg := mgfckPartCentroidX(bSwingNeg, "grandfatherclock_metal_hardware")
	cxPos := mgfckPartCentroidX(bSwingPos, "grandfatherclock_metal_hardware")
	if cxPos <= cxNeg+0.005 {
		t.Fatalf("expected positive pendulum swing to shift metal centroid in +X (neg=%.5f, pos=%.5f)", cxNeg, cxPos)
	}

	// 3. Lit vs unlit emissive materials.
	bLit, _, err := mgfckBuild(mgfckOptions{
		style: "modern", width: 0.56, depth: 0.34, height: 2.15,
		hour: 10, minute: 10, swing: 0, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=true build failed: %v", err)
	}
	bUnlit, _, err := mgfckBuild(mgfckOptions{
		style: "modern", width: 0.56, depth: 0.34, height: 2.15,
		hour: 10, minute: 10, swing: 0, lit: false, seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=false build failed: %v", err)
	}
	if mgfckPartEmissiveSum(bLit, "grandfatherclock_dial_face") <= 0 || mgfckPartEmissiveSum(bLit, "grandfatherclock_interior_glow") <= 0 {
		t.Fatalf("expected lit=true dial and interior glow to have positive emissive")
	}
	if mgfckPartEmissiveSum(bUnlit, "grandfatherclock_dial_face") != 0 || mgfckPartEmissiveSum(bUnlit, "grandfatherclock_interior_glow") != 0 {
		t.Fatalf("expected lit=false dial and interior glow to have zero emissive")
	}

	// 4. Custom dimensions & plain text CLI output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "grandfatherclock",
		"-style", "colonial",
		"-width", "0.80",
		"-depth", "0.45",
		"-height", "2.80",
		"-hour", "6",
		"-minute", "15",
		"-swing", "-0.5",
		"-lit=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom CLI exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=colonial") || !strings.Contains(stdout.String(), "06:15") {
		t.Fatalf("unexpected plain text output: %s", stdout.String())
	}
}

func TestMeshGrandfatherClockDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mgfckOptions{
		style:  "colonial",
		width:  0.56,
		depth:  0.34,
		height: 2.15,
		hour:   10,
		minute: 10,
		swing:  0.25,
		lit:    true,
		seed:   777,
	}
	if _, err := mgfckWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgfckWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.seed = 888
	if _, err := mgfckWriteGLB(outC, optsDiff); err != nil {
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
		t.Fatalf("identical seed produced different GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds unexpectedly produced identical GLB bytes")
	}
}

func TestMeshGrandfatherClockValidation(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "grandfatherclock"}},
		{name: "positional_arg", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "extra"}},
		{name: "bad_style", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-style", "baroque"}},
		{name: "width_too_small", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-width", "0.05"}},
		{name: "depth_too_large", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-depth", "5.0"}},
		{name: "height_too_small", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-height", "0.2"}},
		{name: "hour_out_of_range", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-hour", "13"}},
		{name: "minute_negative", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-minute", "-1"}},
		{name: "swing_out_of_range", args: []string{"gen", "mesh", "grandfatherclock", "-o", validOut, "-swing", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
		})
	}
}

func mgfckIsFinite3(x, y, z float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0) &&
		!math.IsNaN(y) && !math.IsInf(y, 0) &&
		!math.IsNaN(z) && !math.IsInf(z, 0)
}

func mgfckPartCentroidX(built *scenemodel.Built, partName string) float64 {
	var sum float64
	var count int
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			if p.Material.Name != partName {
				continue
			}
			for _, v := range p.Mesh.Positions {
				sum += float64(v.X)
				count++
			}
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func mgfckPartEmissiveSum(built *scenemodel.Built, partName string) float32 {
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			if p.Material.Name == partName {
				return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
			}
		}
	}
	return -1
}
