package meshsu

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
)

func TestMeshSupplyDropAllStylesAndMeshValidity(t *testing.T) {
	reqMats := []string{
		"supplydrop_hull",
		"supplydrop_frame",
		"supplydrop_accent",
		"supplydrop_skid",
		"supplydrop_canopy",
		"supplydrop_loot",
		"supplydrop_hardware",
		"supplydrop_beacon",
		"supplydrop_flare",
	}

	for _, style := range []string{"military", "carepackage", "orbital"} {
		t.Run(style, func(t *testing.T) {
			opts := mspldDefaultOptions()
			opts.Style = style
			opts.Seed = 42

			built, rep, err := mspldBuild(opts)
			if err != nil {
				t.Fatalf("mspldBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != len(reqMats) {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", style)
			}
			for _, mat := range reqMats {
				if !slices.Contains(rep.Materials, mat) {
					t.Fatalf("%s: missing expected material %s (got %v)", style, mat, rep.Materials)
				}
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s/%s: invalid mesh part", style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s/%s: attribute length mismatch", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d", style, part.Material.Name, i)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v", style, part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d", style, part.Material.Name, i)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, idx, vCount)
					}
				}
			}
		})
	}
}

func TestMeshSupplyDropFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mspldOptions{
		Style:    "carepackage",
		Material: "crimson",
		Width:    1.45,
		Depth:    1.45,
		Height:   1.50,
		Open:     0.65,
		Lit:      true,
		Seed:     99,
	}
	if _, err := mspldWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mspldWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit disables emissive flag and removes flare smoke plume geometry.
	_, litRep, err := mspldBuild(mspldOptions{Style: "military", Material: "default", Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	_, unlitRep, err := mspldBuild(mspldOptions{Style: "military", Material: "default", Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if !litRep.HasEmissive || unlitRep.HasEmissive {
		t.Fatalf("expected lit HasEmissive=true and unlit HasEmissive=false, got lit=%t unlit=%t", litRep.HasEmissive, unlitRep.HasEmissive)
	}
	if unlitRep.Triangles >= litRep.Triangles {
		t.Fatalf("expected unlit to omit smoke plume triangles: unlit=%d lit=%d", unlitRep.Triangles, litRep.Triangles)
	}

	// Articulated doors/petals expand footprint when -open increases from 0 to 1.
	for _, style := range []string{"military", "carepackage", "orbital"} {
		_, closedRep, err := mspldBuild(mspldOptions{Style: style, Material: "default", Open: 0.0, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, openRep, err := mspldBuild(mspldOptions{Style: style, Material: "default", Open: 1.0, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		closedSpan := (closedRep.BoundsMax[0] - closedRep.BoundsMin[0]) + (closedRep.BoundsMax[2] - closedRep.BoundsMin[2])
		openSpan := (openRep.BoundsMax[0] - openRep.BoundsMin[0]) + (openRep.BoundsMax[2] - openRep.BoundsMin[2])
		if openSpan <= closedSpan {
			t.Fatalf("%s: expected open footprint > closed footprint: closed=%.4f open=%.4f", style, closedSpan, openSpan)
		}
	}

	// Explicit target dimensions are honored while keeping grounded BoundsMin[1]=0.
	_, sizedRep, err := mspldBuild(mspldOptions{
		Style:    "orbital",
		Material: "titanium",
		Width:    2.2,
		Depth:    1.8,
		Height:   3.0,
		Open:     0.0,
		Lit:      true,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("sized orbital: %v", err)
	}
	if math.Abs(sizedRep.Width-2.2) > 1e-2 || math.Abs(sizedRep.Depth-1.8) > 1e-2 || math.Abs(sizedRep.Height-3.0) > 1e-2 {
		t.Fatalf("expected target size 2.2x1.8x3.0, got %.3fx%.3fx%.3f", sizedRep.Width, sizedRep.Depth, sizedRep.Height)
	}
	if math.Abs(sizedRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded sized orbital, got BoundsMin=%v", sizedRep.BoundsMin)
	}

	// All material presets build cleanly.
	for _, mat := range []string{"default", "olive", "desert", "arctic", "crimson", "cobalt", "titanium"} {
		if _, _, err := mspldBuild(mspldOptions{Style: "military", Material: mat, Open: 0.4, Lit: true, Seed: 11}); err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
	}
}

func TestMeshSupplyDropCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "orbital_drop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "supplydrop",
		"-style", "orbital",
		"-material", "titanium",
		"-width", "1.6",
		"-depth", "1.6",
		"-height", "2.4",
		"-open", "0.75",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-out", outGLB,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsupplydrop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mspldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGLB ||
		doc.Style != "orbital" || doc.Material != "titanium" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON result: %+v", doc)
	}

	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Materials) != 9 {
		t.Fatalf("unexpected decoded glTF: meshes=%d materials=%d", len(loaded.Meshes), len(loaded.Materials))
	}

	// Plain-text mode
	stdout.Reset()
	stderr.Reset()
	outPlain := filepath.Join(dir, "carepkg.glb")
	if code := Run([]string{
		"gen", "mesh", "supplydrop",
		"-style", "carepackage",
		"-open", "0.5",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=carepackage") {
		t.Fatalf("unexpected plain output: %s", stdout.String())
	}

	// Help flag (-h) works and is not shadowed
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "supplydrop", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("help exit %d, stderr=%s", code, stderr.String())
	}

	// Usage errors
	badCases := [][]string{
		{"gen", "mesh", "supplydrop"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "extra"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-style", "unknown"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-material", "neon"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-open", "1.5"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-open", "-0.1"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-width", "0.1"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-depth", "9.0"},
		{"gen", "mesh", "supplydrop", "-out", outPlain, "-height", "10.0"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
