package meshsk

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

func TestMeshSkiRackAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		wantMat   string
		wantEquip string
	}{
		{name: "lodge", wantMat: "peeled_pine", wantEquip: "ski"},
		{name: "resort", wantMat: "powder_red_steel", wantEquip: "ski"},
		{name: "vintage", wantMat: "weathered_cedar", wantEquip: "snowshoe"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "skirack",
				"-style", tc.name,
				"-fill", "0.9",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh skirack %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mskrkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected multi-material rack for %s, got %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.SkiPairs <= 0 {
				t.Fatalf("style %s expected ski pairs > 0, got %+v", tc.name, doc)
			}
			if tc.wantEquip == "snowshoe" && doc.Snowshoes <= 0 {
				t.Fatalf("vintage style expected snowshoes > 0, got %+v", doc)
			}

			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.wantMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("style %s missing expected material %q in %v", tc.name, tc.wantMat, doc.Materials)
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
				t.Fatalf("style %s: gltf materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSkiRackFillAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare empty rack (-fill 0.0) vs full rack (-fill 1.0)
	_, repEmpty, err := mskrkBuild(mskrkOptions{Style: "lodge", Fill: 0.0, Seed: 11})
	if err != nil {
		t.Fatalf("mskrkBuild empty: %v", err)
	}
	_, repFull, err := mskrkBuild(mskrkOptions{Style: "lodge", Fill: 1.0, Seed: 11})
	if err != nil {
		t.Fatalf("mskrkBuild full: %v", err)
	}
	if repEmpty.SkiPairs != 0 || repEmpty.Snowboards != 0 || repEmpty.Poles != 0 {
		t.Fatalf("expected 0 equipment at fill=0, got %+v", repEmpty)
	}
	if repFull.SkiPairs == 0 || repFull.Snowboards == 0 || repFull.Triangles <= repEmpty.Triangles {
		t.Fatalf("expected populated rack at fill=1: empty=%d tris, full=%d tris, full=%+v", repEmpty.Triangles, repFull.Triangles, repFull)
	}

	// Verify custom width, depth, height via CLI
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "skirack",
		"-style", "resort",
		"-width", "4.2",
		"-depth", "1.4",
		"-height", "2.1",
		"-fill", "0.75",
		"-seed", "42",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims failed (%d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=resort") || !strings.Contains(stdout.String(), "width=4.20") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	_, repCustom, err := mskrkBuild(mskrkOptions{
		Style:  "resort",
		Width:  4.2,
		Depth:  1.4,
		Height: 2.1,
		Fill:   0.75,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("mskrkBuild custom: %v", err)
	}
	gotW := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	gotH := repCustom.BoundsMax[1] - repCustom.BoundsMin[1]
	gotD := repCustom.BoundsMax[2] - repCustom.BoundsMin[2]
	if math.Abs(gotW-4.2) > 1e-3 || math.Abs(gotH-2.1) > 1e-3 || math.Abs(gotD-1.4) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f), want (4.2, 2.1, 1.4)", gotW, gotH, gotD)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom rack not grounded at y=0: boundsMin=%v", repCustom.BoundsMin)
	}
}

func TestMeshSkiRackDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mskrkOptions{
		Style: "vintage",
		Fill:  0.85,
		Seed:  99,
	}
	if _, err := mskrkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mskrkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Validate finite positions, finite UVs, unit normals, valid indices, and grounding across all styles.
	for _, style := range []string{"lodge", "resort", "vintage"} {
		built, rep, err := mskrkBuild(mskrkOptions{
			Style: style,
			Fill:  0.8,
			Seed:  13,
		})
		if err != nil {
			t.Fatalf("mskrkBuild(%s): %v", style, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s not grounded: boundsMin=%v", style, rep.BoundsMin)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s attribute length mismatch", style, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s index %d out of range [0,%d)", style, p.Material.Name, idx, nPos)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d", style, p.Material.Name, i)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite UV at %d", style, p.Material.Name, i)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %s non-unit normal at %d: %v (len=%v)", style, p.Material.Name, i, n, l)
					}
				}
			}
		}
	}
}

func TestMeshSkiRackUsageErrors(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "rack.glb")
	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "skirack"}},
		{name: "positional_arg", args: []string{"gen", "mesh", "skirack", "-o", outPath, "extra"}},
		{name: "bad_style", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-style", "glacier"}},
		{name: "fill_too_high", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-fill", "1.5"}},
		{name: "fill_negative", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-fill", "-0.1"}},
		{name: "width_too_small", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-width", "0.1"}},
		{name: "depth_negative", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-depth", "-1"}},
		{name: "height_too_large", args: []string{"gen", "mesh", "skirack", "-o", outPath, "-height", "25"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
