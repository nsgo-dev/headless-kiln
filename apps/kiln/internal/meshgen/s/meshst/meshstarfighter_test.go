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
)

func TestMeshStarfighterAllStyles(t *testing.T) {
	styles := []string{"interceptor", "bomber", "recon"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mstfOptions{
				Style:  style,
				Livery: "vanguard",
				Seed:   42,
			}
			built, rep, err := mstfBuildScene(opts)
			if err != nil {
				t.Fatalf("mstfBuildScene(%s) error: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 5 {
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
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s: invalid mesh sizes pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s: mismatched attribute lengths", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mstfFinite32(p.X) || !mstfFinite32(p.Y) || !mstfFinite32(p.Z) {
						t.Fatalf("style %s part %s: non-finite position at %d: %v", style, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					if !mstfFinite32(n.X) || !mstfFinite32(n.Y) || !mstfFinite32(n.Z) {
						t.Fatalf("style %s part %s: non-finite normal at %d: %v", style, part.Material.Name, i, n)
					}
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, nLen)
					}
					uv := m.UVs[i]
					if !mstfFinite32(uv.X) || !mstfFinite32(uv.Y) {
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

func TestMeshStarfighterOptionsAndLiveries(t *testing.T) {
	baseOpts := mstfOptions{
		Style:  "interceptor",
		Livery: "vanguard",
		Seed:   7,
	}
	_, baseRep, err := mstfBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Custom dimensions should scale each axis precisely while keeping normals unit-length.
	customOpts := baseOpts
	customOpts.Width = 16.0
	customOpts.Height = 5.0
	customOpts.Depth = 20.0
	builtCustom, customRep, err := mstfBuildScene(customOpts)
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	if math.Abs(customRep.Width-16.0) > 1e-3 || math.Abs(customRep.Height-5.0) > 1e-3 || math.Abs(customRep.Depth-20.0) > 1e-3 {
		t.Fatalf("custom dims got %.4fx%.4fx%.4f, want 16x5x20", customRep.Width, customRep.Height, customRep.Depth)
	}
	for _, part := range builtCustom.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-2 {
				t.Fatalf("custom dims part %s normal %d non-unit: %v", part.Material.Name, i, nLen)
			}
		}
	}

	// Skids should add triangles and remain grounded at y = 0.
	skidsOpts := baseOpts
	skidsOpts.Skids = true
	_, skidsRep, err := mstfBuildScene(skidsOpts)
	if err != nil {
		t.Fatalf("skids build: %v", err)
	}
	if skidsRep.Triangles <= baseRep.Triangles {
		t.Fatalf("skids should add triangles: got %d vs base %d", skidsRep.Triangles, baseRep.Triangles)
	}
	if math.Abs(skidsRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("skids should be grounded at y=0, got %v", skidsRep.BoundsMin[1])
	}

	// All liveries should produce distinct hull colors.
	liveries := []string{"vanguard", "obsidian", "cobalt", "desert"}
	seenHull := make(map[[3]float32]string)
	for _, liv := range liveries {
		opts := baseOpts
		opts.Style = "recon"
		opts.Livery = liv
		built, _, err := mstfBuildScene(opts)
		if err != nil {
			t.Fatalf("livery %s build: %v", liv, err)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{bc.X, bc.Y, bc.Z}
		if prev, dup := seenHull[key]; dup {
			t.Fatalf("livery %s shares identical hull color with %s", liv, prev)
		}
		seenHull[key] = liv
	}
}

func TestMeshStarfighterDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mstfOptions{
		Style:  "bomber",
		Livery: "obsidian",
		Width:  15.0,
		Depth:  16.5,
		Height: 4.5,
		Skids:  true,
		Seed:   99,
	}
	if _, err := mstfWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstfWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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

func TestMeshStarfighterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBomber := filepath.Join(dir, "bomber.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "starfighter",
		"-style", "bomber",
		"-livery", "cobalt",
		"-width", "14.4",
		"-depth", "15.6",
		"-height", "4.2",
		"-skids",
		"-seed", "17",
		"-json",
		"-o", outBomber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh starfighter bomber exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstfStarfighterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBomber ||
		doc.Style != "bomber" || doc.Livery != "cobalt" || !doc.Skids ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outBomber)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for recon stealth craft.
	outRecon := filepath.Join(dir, "recon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "starfighter",
		"-style", "recon",
		"-livery", "obsidian",
		"-o", outRecon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh starfighter recon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRecon) ||
		!strings.Contains(stdout.String(), "style=recon") ||
		!strings.Contains(stdout.String(), "livery=obsidian") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStarfighterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "starfighter"},
		{"gen", "mesh", "starfighter", "extra.glb", "-o", outPath},
		{"gen", "mesh", "starfighter", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "starfighter", "-livery", "neon", "-o", outPath},
		{"gen", "mesh", "starfighter", "-width", "0", "-o", outPath},
		{"gen", "mesh", "starfighter", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "starfighter", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "starfighter", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mstfFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
