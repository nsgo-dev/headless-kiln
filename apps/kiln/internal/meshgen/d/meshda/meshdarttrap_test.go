package meshda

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

func TestMeshDartTrapAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []string{"temple", "arrow", "saw"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "darttrap",
				"-style", st,
				"-width", "1.8",
				"-depth", "1.4",
				"-height", "2.2",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh darttrap %s exit %d, stderr=%s stdout=%s", st, code, stderr.String(), stdout.String())
			}

			var doc mdrtpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", st, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != st || !doc.Trigger || !doc.Armed || !doc.Glow || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", st, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 5 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					st, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", st, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 2.0 {
				t.Fatalf("%s height too small: boundsMax=%v", st, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", st, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", st, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", st, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mdrtpBuild(mdrtpOptions{
				Style:   st,
				Width:   1.8,
				Depth:   1.4,
				Height:  2.2,
				Trigger: true,
				Armed:   true,
				Glow:    true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdrtpBuild %s: %v", st, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", st, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", st, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", st, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", st, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", st, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshDartTrapFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare armed+trigger temple trap vs bare wall (-trigger=false -armed=false).
	_, fullRep, err := mdrtpBuild(mdrtpOptions{
		Style:   "temple",
		Width:   1.6,
		Depth:   1.4,
		Height:  2.0,
		Trigger: true,
		Armed:   true,
		Glow:    true,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("full temple build: %v", err)
	}
	_, bareRep, err := mdrtpBuild(mdrtpOptions{
		Style:   "temple",
		Width:   1.6,
		Depth:   1.4,
		Height:  2.0,
		Trigger: false,
		Armed:   false,
		Glow:    false,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("bare temple build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if bareRep.BoundsMax[2] >= fullRep.BoundsMax[2] {
		t.Fatalf("expected bare forward Z (%.3f) < full forward Z (%.3f)", bareRep.BoundsMax[2], fullRep.BoundsMax[2])
	}

	// Verify -glow=false disables emissive factor on accent material.
	noGlowBuilt, _, err := mdrtpBuild(mdrtpOptions{
		Style:   "saw",
		Width:   1.6,
		Depth:   1.2,
		Height:  2.0,
		Trigger: true,
		Armed:   true,
		Glow:    false,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("noGlow saw build: %v", err)
	}
	for _, d := range noGlowBuilt.Drawables {
		for _, part := range d.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when -glow=false, got %v on %s", e, part.Material.Name)
			}
		}
	}

	// Verify plain CLI output with custom dimensions and flags.
	outPath := filepath.Join(dir, "arrow_custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "darttrap",
		"-style", "arrow",
		"-width", "2.4",
		"-depth", "1.8",
		"-height", "2.8",
		"-trigger=false",
		"-armed=false",
		"-glow=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("arrow custom exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=arrow") ||
		!strings.Contains(outText, "trigger=false") || !strings.Contains(outText, "armed=false") ||
		!strings.Contains(outText, "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshDartTrapDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "darttrap",
			"-style", "saw",
			"-width", "2.0",
			"-depth", "1.6",
			"-height", "2.4",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshDartTrapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "darttrap"},
		{"gen", "mesh", "darttrap", "extra.glb", "-o", outPath},
		{"gen", "mesh", "darttrap", "-style", "spike", "-o", outPath},
		{"gen", "mesh", "darttrap", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "darttrap", "-width", "10", "-o", outPath},
		{"gen", "mesh", "darttrap", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "darttrap", "-depth", "9", "-o", outPath},
		{"gen", "mesh", "darttrap", "-height", "0.3", "-o", outPath},
		{"gen", "mesh", "darttrap", "-height", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
