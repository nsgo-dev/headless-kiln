package meshmi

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

func mmslpPartByName(built *scenemodel.Built, name string) *scenemodel.Part {
	for _, d := range built.Drawables {
		for i := range d.Parts {
			if d.Parts[i].Material.Name == name {
				return &d.Parts[i]
			}
		}
	}
	return nil
}

func mmslpMeanY(p *scenemodel.Part) float64 {
	if p == nil || len(p.Mesh.Positions) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range p.Mesh.Positions {
		sum += float64(v.Y)
	}
	return sum / float64(len(p.Mesh.Positions))
}

func TestMeshMissilePodStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mmslpStyleSAM,
		mmslpStyleRocket,
		mmslpStyleVLS,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			opts := mmslpOptions{
				Style:    style,
				Width:    2.4,
				Depth:    2.8,
				Height:   2.5,
				Elev:     36.0,
				Rows:     2,
				Cols:     4,
				Material: mmslpMatOlive,
				Lit:      true,
				Seed:     19,
			}

			built, rep, err := mmslpBuild(opts)
			if err != nil {
				t.Fatalf("mmslpBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Tubes != 8 {
				t.Fatalf("expected 8 tubes for 2x4 grid, got %d", rep.Tubes)
			}
			if len(rep.Materials) != 8 || !rep.HasEmissive {
				t.Fatalf("expected 8 PBR materials with emissive for lit %s, got %d (%v)", style, len(rep.Materials), rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", style, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanX-opts.Width) > 1e-2 || math.Abs(spanY-opts.Height) > 1e-2 || math.Abs(spanZ-opts.Depth) > 1e-2 {
				t.Fatalf("bounds span (%.3f, %.3f, %.3f) != requested (%.3f, %.3f, %.3f)",
					spanX, spanY, spanZ, opts.Width, opts.Height, opts.Depth)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, style, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, style, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", style, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
						l := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s/%s: %+v (len=%v)", style, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s/%s: %+v", style, p.Material.Name, uv)
						}
					}
				}
			}

			// Verify exported GLB loads cleanly via gltf.Load.
			if _, err := mmslpWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mmslpWriteGLB(%s): %v", style, err)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 8 {
				t.Fatalf("expected 8 GLB materials for %s, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshMissilePodMaterialPresets(t *testing.T) {
	presets := []string{
		mmslpMatOlive,
		mmslpMatDesert,
		mmslpMatGunmetal,
		mmslpMatArctic,
		mmslpMatSciFi,
	}
	seenArmor := make(map[[3]int]string)

	for _, mat := range presets {
		opts := mmslpOptions{
			Style:    mmslpStyleSAM,
			Width:    2.2,
			Depth:    2.6,
			Height:   2.4,
			Elev:     30.0,
			Rows:     2,
			Cols:     4,
			Material: mat,
			Lit:      true,
			Seed:     3,
		}
		built, _, err := mmslpBuild(opts)
		if err != nil {
			t.Fatalf("mmslpBuild(mat=%s): %v", mat, err)
		}
		armorPart := mmslpPartByName(built, "missilepod_armor")
		if armorPart == nil {
			t.Fatalf("missing missilepod_armor for %s", mat)
		}
		col := armorPart.Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seenArmor[key]; dup {
			t.Fatalf("material preset %s duplicated armor color of %s", mat, prev)
		}
		seenArmor[key] = mat
	}
}

func TestMeshMissilePodVariations(t *testing.T) {
	base := mmslpOptions{
		Style:    mmslpStyleSAM,
		Width:    2.2,
		Depth:    2.6,
		Height:   2.4,
		Elev:     5.0,
		Rows:     2,
		Cols:     4,
		Material: mmslpMatGunmetal,
		Lit:      true,
		Seed:     7,
	}

	// Higher -elev raises warhead mean Y relative to low -elev.
	lowBuilt, _, err := mmslpBuild(base)
	if err != nil {
		t.Fatalf("low elev build: %v", err)
	}
	highOpts := base
	highOpts.Elev = 75.0
	highBuilt, _, err := mmslpBuild(highOpts)
	if err != nil {
		t.Fatalf("high elev build: %v", err)
	}
	lowY := mmslpMeanY(mmslpPartByName(lowBuilt, "missilepod_warhead"))
	highY := mmslpMeanY(mmslpPartByName(highBuilt, "missilepod_warhead"))
	if highY <= lowY+0.25 {
		t.Fatalf("expected -elev=75 to raise warhead mean Y over -elev=5: low=%.3f high=%.3f", lowY, highY)
	}

	// Increasing tube grid rows/cols increases warhead triangle count.
	smallOpts := base
	smallOpts.Rows = 1
	smallOpts.Cols = 2
	smallBuilt, smallRep, err := mmslpBuild(smallOpts)
	if err != nil {
		t.Fatalf("small grid build: %v", err)
	}
	largeOpts := base
	largeOpts.Rows = 3
	largeOpts.Cols = 5
	largeBuilt, largeRep, err := mmslpBuild(largeOpts)
	if err != nil {
		t.Fatalf("large grid build: %v", err)
	}
	if smallRep.Tubes != 2 || largeRep.Tubes != 15 {
		t.Fatalf("unexpected tube counts: small=%d large=%d", smallRep.Tubes, largeRep.Tubes)
	}
	smallWarheadTris := len(mmslpPartByName(smallBuilt, "missilepod_warhead").Mesh.Indices) / 3
	largeWarheadTris := len(mmslpPartByName(largeBuilt, "missilepod_warhead").Mesh.Indices) / 3
	if largeWarheadTris <= smallWarheadTris*4 {
		t.Fatalf("expected 3x5 grid to produce significantly more warhead tris than 1x2: small=%d large=%d",
			smallWarheadTris, largeWarheadTris)
	}

	// -lit=false removes missilepod_optic emissive material.
	unlitOpts := base
	unlitOpts.Lit = false
	unlitBuilt, unlitRep, err := mmslpBuild(unlitOpts)
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if mmslpPartByName(unlitBuilt, "missilepod_optic") != nil {
		t.Fatalf("expected no missilepod_optic part when -lit=false")
	}
	if unlitRep.HasEmissive || len(unlitRep.Materials) != 7 {
		t.Fatalf("expected 7 non-emissive materials when -lit=false, got %d (emissive=%t)", len(unlitRep.Materials), unlitRep.HasEmissive)
	}
}

func TestMeshMissilePodDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmslpOptions{
		Style:    mmslpStyleVLS,
		Width:    2.5,
		Depth:    2.5,
		Height:   2.6,
		Elev:     45.0,
		Rows:     3,
		Cols:     4,
		Material: mmslpMatSciFi,
		Lit:      true,
		Seed:     42,
	}
	if _, err := mmslpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmslpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshMissilePodCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "vls.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "missilepod",
		"-style", "vls",
		"-width", "2.6",
		"-depth", "2.8",
		"-height", "2.4",
		"-elev", "50",
		"-rows", "3",
		"-cols", "4",
		"-material", "scifi",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmissilepod vls exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmslpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "vls" || doc.Rows != 3 || doc.Cols != 4 || doc.Tubes != 12 ||
		doc.Material != "scifi" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 8 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Plain text run for rocket pod.
	outPlain := filepath.Join(dir, "rocket.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "missilepod",
		"-style", "rocket",
		"-material", "gunmetal",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmissilepod rocket exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=rocket") || !strings.Contains(stdout.String(), "mat=gunmetal") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMissilePodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "missilepod"},
		{"gen", "mesh", "missilepod", "extra.glb", "-out", outPath},
		{"gen", "mesh", "missilepod", "-style", "torpedo", "-out", outPath},
		{"gen", "mesh", "missilepod", "-width", "0", "-out", outPath},
		{"gen", "mesh", "missilepod", "-depth", "-1.5", "-out", outPath},
		{"gen", "mesh", "missilepod", "-height", "0", "-out", outPath},
		{"gen", "mesh", "missilepod", "-elev", "-5", "-out", outPath},
		{"gen", "mesh", "missilepod", "-elev", "90", "-out", outPath},
		{"gen", "mesh", "missilepod", "-rows", "0", "-out", outPath},
		{"gen", "mesh", "missilepod", "-rows", "7", "-out", outPath},
		{"gen", "mesh", "missilepod", "-cols", "0", "-out", outPath},
		{"gen", "mesh", "missilepod", "-cols", "7", "-out", outPath},
		{"gen", "mesh", "missilepod", "-material", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
