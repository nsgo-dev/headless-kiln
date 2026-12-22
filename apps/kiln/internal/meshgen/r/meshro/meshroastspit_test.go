package meshro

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

func TestMeshRoastSpitAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"tavern", "camp", "viking"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mrspOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mrspBuild(opts)
			if err != nil {
				t.Fatalf("mrspBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit", style)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("%s: expected at least 6 submeshes when lit, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.6 {
				t.Fatalf("%s: expected positive height, got maxY=%v", style, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", style, part.Material.Name, i)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", style, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mrspLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", style, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRoastSpitLitToggleAndDimensions(t *testing.T) {
	// Unlit omits emissive embers and flames, replacing them with dark_ash.
	_, unlitRep, err := mrspBuild(mrspOptions{
		Style: "tavern",
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mrspBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when unlit")
	}
	hasAsh := false
	for _, m := range unlitRep.Materials {
		if m == "dark_ash" {
			hasAsh = true
		}
		if m == "glowing_embers" || m == "fire_flames" {
			t.Fatalf("unlit mesh should not contain emissive material %q", m)
		}
	}
	if !hasAsh {
		t.Fatalf("unlit mesh should contain dark_ash material, got %v", unlitRep.Materials)
	}

	// Custom dimensions should scale overall bounding box cleanly.
	_, smallRep, err := mrspBuild(mrspOptions{
		Style:  "viking",
		Width:  1.8,
		Depth:  1.1,
		Height: 1.3,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mrspBuild small: %v", err)
	}
	_, largeRep, err := mrspBuild(mrspOptions{
		Style:  "viking",
		Width:  3.6,
		Depth:  2.2,
		Height: 2.6,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mrspBuild large: %v", err)
	}
	if math.Abs(largeRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("large viking not grounded: minY=%v", largeRep.BoundsMin[1])
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]*1.8 {
		t.Fatalf("expected taller bounds for doubled height: small=%v large=%v", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX*1.7 {
		t.Fatalf("expected wider bounds for doubled width: small=%v large=%v", smallSpanX, largeSpanX)
	}
}

func TestMeshRoastSpitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mrspOptions{Style: "camp", Lit: true, Seed: 99}
	opts2 := mrspOptions{Style: "camp", Lit: true, Seed: 100}

	if _, err := mrspWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mrspWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mrspWriteGLB(outC, opts2); err != nil {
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

func TestMeshRoastSpitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTavern := filepath.Join(dir, "tavern.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "roastspit",
		"-o", outTavern,
		"-style", "tavern",
		"-width", "2.4",
		"-depth", "1.5",
		"-height", "1.4",
		"-lit=true",
		"-seed", "11",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run tavern failed: code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrspResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "tavern" || !doc.HasEmissive {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}

	glbData, err := os.ReadFile(outTavern)
	if err != nil {
		t.Fatalf("read exported GLB: %v", err)
	}
	g, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Text output mode for viking style unlit.
	outViking := filepath.Join(dir, "viking.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "roastspit", "-o", outViking, "-style", "viking", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run viking unlit failed: code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=viking") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Validation error cases.
	for _, bad := range [][]string{
		{"gen", "mesh", "roastspit"},
		{"gen", "mesh", "roastspit", "-o", outTavern, "extra"},
		{"gen", "mesh", "roastspit", "-o", outTavern, "-style", "unknown"},
		{"gen", "mesh", "roastspit", "-o", outTavern, "-width", "-1"},
		{"gen", "mesh", "roastspit", "-o", outTavern, "-depth", "99"},
		{"gen", "mesh", "roastspit", "-o", outTavern, "-height", "0.1"},
	} {
		stdout.Reset()
		stderr.Reset()
		if got := Run(bad, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", bad, got, stderr.String())
		}
	}
}
