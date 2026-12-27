package mesham

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshAmmoCrateAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		wantMats     int
		wantEmissive bool
	}{
		{name: "wood", wantMats: 8, wantEmissive: false},
		{name: "tactical", wantMats: 8, wantEmissive: false},
		{name: "scifi", wantMats: 8, wantEmissive: true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mammcOptions{
				Style: tc.name,
				Open:  mammcDefaultOpen,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mammcBuild(opts)
			if err != nil {
				t.Fatalf("mammcBuild(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, tc.name)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("%s: HasEmissive=%t want %t", tc.name, rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Submeshes != tc.wantMats {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", tc.name, tc.wantMats, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", tc.name, rep.BoundsMin[1])
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", tc.name, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", tc.name, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", tc.name, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mammcLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", tc.name, part.Material.Name, i, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", tc.name, part.Material.Name, i)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", tc.name, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshAmmoCrateOpenLitAndCustomDimensions(t *testing.T) {
	// Opening the lid increases max Y while remaining grounded at y = 0.
	_, closedRep, err := mammcBuild(mammcOptions{Style: "wood", Open: 0.0, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("wood closed: %v", err)
	}
	_, openRep, err := mammcBuild(mammcOptions{Style: "wood", Open: 0.85, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("wood open: %v", err)
	}
	if math.Abs(closedRep.BoundsMin[1]) > 1e-5 || math.Abs(openRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded crates: closed=%v open=%v", closedRep.BoundsMin[1], openRep.BoundsMin[1])
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.10 {
		t.Fatalf("expected opened lid to raise maxY: closed=%.4f open=%.4f", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}

	// Unlit scifi disables emissive materials while keeping all 8 submeshes.
	_, unlitScifi, err := mammcBuild(mammcOptions{Style: "scifi", Open: 0.5, Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("scifi unlit: %v", err)
	}
	if unlitScifi.HasEmissive {
		t.Fatalf("expected HasEmissive=false for unlit scifi")
	}
	if unlitScifi.Submeshes != 8 {
		t.Fatalf("expected 8 submeshes for unlit scifi, got %d", unlitScifi.Submeshes)
	}

	// Custom dimensions scale the crate bounds and preserve grounding and unit normals.
	built, customRep, err := mammcBuild(mammcOptions{
		Style:  "tactical",
		Width:  1.40,
		Depth:  0.72,
		Height: 0.50,
		Open:   0.0,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("tactical custom dims: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom crate not grounded: minY=%v", customRep.BoundsMin[1])
	}
	gotW := customRep.BoundsMax[0] - customRep.BoundsMin[0]
	gotH := customRep.BoundsMax[1] - customRep.BoundsMin[1]
	gotD := customRep.BoundsMax[2] - customRep.BoundsMin[2]
	if gotW < 1.35 || gotH < 0.48 || gotD < 0.68 {
		t.Fatalf("custom dims did not expand bounds as expected: got (%.3f, %.3f, %.3f)", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := mammcLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("custom part %s non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshAmmoCrateDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mammcOptions{Style: "wood", Open: 0.65, Lit: true, Seed: 99}
	opts2 := mammcOptions{Style: "wood", Open: 0.65, Lit: true, Seed: 100}

	if _, err := mammcWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mammcWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mammcWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshAmmoCrateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mammcCommand}, []string{
		"gen", "mesh", "ammobox",
		"-style", "scifi",
		"-width", "1.05",
		"-depth", "0.60",
		"-height", "0.48",
		"-open", "0.75",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ammobox scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mammcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || !doc.Lit || !doc.HasEmissive ||
		math.Abs(doc.Open-0.75) > 1e-6 || doc.Submeshes != 8 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outSciFi)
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

	// Plain text run for tactical style.
	outTac := filepath.Join(dir, "tactical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mammcCommand}, []string{
		"gen", "mesh", "ammobox",
		"-style", "tactical",
		"-open", "0.40",
		"-lit=false",
		"-o", outTac,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ammobox tactical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTac) ||
		!strings.Contains(stdout.String(), "style=tactical") ||
		!strings.Contains(stdout.String(), "open=0.40") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAmmoCrateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ammobox"},
		{"gen", "mesh", "ammobox", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ammobox", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ammobox", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "ammobox", "-depth", "0.01", "-o", outPath},
		{"gen", "mesh", "ammobox", "-height", "999", "-o", outPath},
		{"gen", "mesh", "ammobox", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "ammobox", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mammcCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
