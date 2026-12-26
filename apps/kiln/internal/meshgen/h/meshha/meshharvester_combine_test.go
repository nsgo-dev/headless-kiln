package meshha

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

func TestMeshCombineAllStyles(t *testing.T) {
	styles := []string{"grain", "corn", "tracked"}
	seenPaint := make(map[[3]float32]string)

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mcmbnOptions{
				Style: style,
				Seed:  42,
			}
			built, rep, err := mcmbnBuildScene(opts)
			if err != nil {
				t.Fatalf("mcmbnBuildScene(%s) error: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 8 {
				t.Fatalf("style %s: unexpected counts verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("style %s: degenerate bounds min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("style %s: expected 1 drawable, got %d", style, len(built.Drawables))
			}

			bc := built.Drawables[0].Parts[0].Material.BaseColor
			key := [3]float32{bc.X, bc.Y, bc.Z}
			if prev, dup := seenPaint[key]; dup {
				t.Fatalf("style %s shares identical paint color with %s", style, prev)
			}
			seenPaint[key] = style

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s: invalid mesh sizes pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s: mismatched attribute lengths", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mcmbnFinite32(p.X) || !mcmbnFinite32(p.Y) || !mcmbnFinite32(p.Z) {
						t.Fatalf("style %s part %s: non-finite position at %d: %v", style, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					if !mcmbnFinite32(n.X) || !mcmbnFinite32(n.Y) || !mcmbnFinite32(n.Z) {
						t.Fatalf("style %s part %s: non-finite normal at %d: %v", style, part.Material.Name, i, n)
					}
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, nLen)
					}
					uv := m.UVs[i]
					if !mcmbnFinite32(uv.X) || !mcmbnFinite32(uv.Y) {
						t.Fatalf("style %s part %s: non-finite UV at %d: %v", style, part.Material.Name, i, uv)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("style %s part %s: index %d out of range (%d >= %d)", style, part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshCombineOptionsAndVariations(t *testing.T) {
	baseOpts := mcmbnOptions{
		Style: "grain",
		Seed:  7,
	}
	builtBase, baseRep, err := mcmbnBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Custom dimensions should scale each axis precisely while keeping normals unit-length and minY grounded.
	customOpts := baseOpts
	customOpts.Width = 9.0
	customOpts.Height = 4.6
	customOpts.Depth = 10.5
	builtCustom, customRep, err := mcmbnBuildScene(customOpts)
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	if math.Abs(customRep.Width-9.0) > 1e-3 || math.Abs(customRep.Height-4.6) > 1e-3 || math.Abs(customRep.Depth-10.5) > 1e-3 {
		t.Fatalf("custom dims got %.4fx%.4fx%.4f, want 9.0x4.6x10.5", customRep.Width, customRep.Height, customRep.Depth)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dims expected grounded minY=0, got %v", customRep.BoundsMin[1])
	}
	for _, part := range builtCustom.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-2 {
				t.Fatalf("custom dims part %s normal %d non-unit: %v", part.Material.Name, i, nLen)
			}
		}
	}

	// Swinging the unloading auger outward should expand width noticeably and stay grounded.
	augerOpts := baseOpts
	augerOpts.Auger = true
	_, augerRep, err := mcmbnBuildScene(augerOpts)
	if err != nil {
		t.Fatalf("auger build: %v", err)
	}
	if augerRep.Width <= baseRep.Width+1.0 {
		t.Fatalf("expected -auger to extend width beyond stowed (auger=%.3f vs base=%.3f)", augerRep.Width, baseRep.Width)
	}
	if math.Abs(augerRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("auger should be grounded at y=0, got %v", augerRep.BoundsMin[1])
	}

	// -lit should turn on emissive glow on combine_light and combine_beacon.
	litOpts := baseOpts
	litOpts.Lit = true
	builtLit, _, err := mcmbnBuildScene(litOpts)
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	for _, matName := range []string{"combine_light", "combine_beacon"} {
		baseEmit := mcmbnFindEmissive(builtBase.Drawables[0].Parts, matName)
		litEmit := mcmbnFindEmissive(builtLit.Drawables[0].Parts, matName)
		if baseEmit != 0 {
			t.Fatalf("unlit %s expected 0 emissive, got %v", matName, baseEmit)
		}
		if litEmit <= 1.0 {
			t.Fatalf("lit %s expected strong emissive, got %v", matName, litEmit)
		}
	}
}

func TestMeshCombineDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mcmbnOptions{
		Style:  "tracked",
		Width:  8.8,
		Depth:  10.2,
		Height: 4.4,
		Auger:  true,
		Lit:    true,
		Seed:   123,
	}
	if _, err := mcmbnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcmbnWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 456
	if _, err := mcmbnWriteGLB(outC, optsDiff); err != nil {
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
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}
}

func TestMeshCombineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCorn := filepath.Join(dir, "corn.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "harvester",
		"-style", "corn-head",
		"-width", "7.0",
		"-depth", "9.6",
		"-height", "4.2",
		"-auger",
		"-lit",
		"-seed", "19",
		"-json",
		"-o", outCorn,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harvester corn exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcmbnCombineResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCorn ||
		doc.Style != "corn-head" || !doc.Auger || !doc.Lit ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCorn)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for tracked hillside combine.
	outTracked := filepath.Join(dir, "tracked.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "harvester",
		"-style", "tracked",
		"-o", outTracked,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harvester tracked exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTracked) ||
		!strings.Contains(stdout.String(), "style=tracked") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCombineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "harvester", "-style", "grain"},
		{"gen", "mesh", "harvester", "-style", "grain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "harvester", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "harvester", "-style", "grain", "-width", "0", "-o", outPath},
		{"gen", "mesh", "harvester", "-style", "grain", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "harvester", "-style", "grain", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "harvester", "-style", "grain", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mcmbnFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func mcmbnFindEmissive(parts []scenemodel.Part, name string) float64 {
	for _, p := range parts {
		if p.Material.Name == name {
			e := p.Material.Emissive
			return float64(e.X + e.Y + e.Z)
		}
	}
	return -1
}
