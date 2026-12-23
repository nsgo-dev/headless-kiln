package meshtr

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

// mtrcfTestPresets are the tractor presets that build each farm tractor style.
var mtrcfTestPresets = map[string]string{"modern": "modern", "vintage": "open-station", "articulated": "prairie"}

func TestMeshTractorFarmAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"modern", "vintage", "articulated"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mtrcfBuild(mtrcfOptions{
				Style:  style,
				Width:  2.55,
				Depth:  4.60,
				Height: 3.10,
				Steer:  12.5,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mtrcfBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("expected 7 submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %s has invalid buffer sizes: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %s attribute count mismatch: pos=%d norm=%d uv=%d", part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mtrcfIsFinite(float64(p.X)) || !mtrcfIsFinite(float64(p.Y)) || !mtrcfIsFinite(float64(p.Z)) {
						t.Fatalf("part %s vertex %d non-finite: %v", part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %s normal %d not unit length: len=%v", part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if !mtrcfIsFinite(float64(uv.X)) || !mtrcfIsFinite(float64(uv.Y)) {
						t.Fatalf("part %s uv %d non-finite: %v", part.Material.Name, i, uv)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %s index %d out of range: %d >= %d", part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshTractorFarmSteerAndLitVariations(t *testing.T) {
	// Articulated steering should shift bounding X asymmetrically.
	_, straightRep, err := mtrcfBuild(mtrcfOptions{
		Style:  "articulated",
		Width:  3.2,
		Depth:  5.8,
		Height: 3.5,
		Steer:  0,
		Lit:    false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("straight build: %v", err)
	}
	_, steeredRep, err := mtrcfBuild(mtrcfOptions{
		Style:  "articulated",
		Width:  3.2,
		Depth:  5.8,
		Height: 3.5,
		Steer:  25,
		Lit:    false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("steered build: %v", err)
	}
	if steeredRep.BoundsMax[0] <= straightRep.BoundsMax[0]+0.05 {
		t.Fatalf("expected +25 deg articulated steer to expand +X bound: straight=%.3f steered=%.3f",
			straightRep.BoundsMax[0], steeredRep.BoundsMax[0])
	}

	// Lit flag should add emissive radiance to headlight and beacon materials.
	unlitBuilt, _, err := mtrcfBuild(mtrcfOptions{Style: "modern", Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	litBuilt, _, err := mtrcfBuild(mtrcfOptions{Style: "modern", Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitEmissive := 0
	for _, part := range unlitBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			unlitEmissive++
		}
	}
	litEmissive := 0
	for _, part := range litBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissive++
		}
	}
	if unlitEmissive != 0 {
		t.Fatalf("expected 0 emissive parts when -lit=false, got %d", unlitEmissive)
	}
	if litEmissive != 2 {
		t.Fatalf("expected 2 emissive parts (headlight + beacon) when -lit=true, got %d", litEmissive)
	}
}

func TestMeshTractorFarmDimensions(t *testing.T) {
	_, smallRep, err := mtrcfBuild(mtrcfOptions{
		Style:  "vintage",
		Width:  1.9,
		Depth:  3.2,
		Height: 2.1,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("small build: %v", err)
	}
	_, largeRep, err := mtrcfBuild(mtrcfOptions{
		Style:  "vintage",
		Width:  3.2,
		Depth:  5.6,
		Height: 3.6,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX {
		t.Fatalf("expected larger width to increase X span: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1] {
		t.Fatalf("expected larger height to increase Y max: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshTractorFarmDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrcfOptions{
		Style:  "modern",
		Width:  2.65,
		Depth:  4.80,
		Height: 3.20,
		Steer:  -18.0,
		Lit:    true,
		Seed:   98765,
	}
	if _, err := mtrcfWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrcfWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output across runs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshTractorFarmCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tractor", "-preset", "modern",
		"-width", "2.6",
		"-length", "4.7",
		"-height", "3.15",
		"-steer", "15",
		"-lit",
		"-seed", "9",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tractor modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrcfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Style != "modern" || !doc.Lit || doc.Steer != 15 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outModern)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for vintage and articulated.
	for _, st := range []string{"vintage", "articulated"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "tractor",
			"-preset", mtrcfTestPresets[st],
			"-steer", "-20",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh tractor %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset="+mtrcfTestPresets[st]) {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshTractorFarmCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tractor", "-preset", "modern"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "extra"},
		{"gen", "mesh", "tractor", "-o", outPath, "-preset", "unknown"},
		{"gen", "mesh", "tractor", "-preset", "prairie", "-o", outPath, "-cab=false"},
		{"gen", "mesh", "tractor", "-preset", "farm", "-o", outPath, "-steer", "10"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "-width", "0"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "-length", "-2"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "-height", "0"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "-steer", "45"},
		{"gen", "mesh", "tractor", "-preset", "modern", "-o", outPath, "-steer", "-35"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
