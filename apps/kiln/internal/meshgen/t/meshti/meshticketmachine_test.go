package meshti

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

func TestMeshTicketMachineStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
		minHeight    float64
	}{
		{name: "metro", minMaterials: 8, minHeight: 1.8},
		{name: "japanese", minMaterials: 8, minHeight: 2.0},
		{name: "vintage", minMaterials: 8, minHeight: 1.4},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "ticketmachine",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh ticketmachine %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtkmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Canopy || doc.Segments != mtkmDefaultSegments ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh integrity directly from builder.
			built, _, err := mtkmBuildScene(mtkmOptions{
				Style:    tc.name,
				Canopy:   true,
				Segments: 24,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mtkmBuildScene %s: %v", tc.name, err)
			}
			mtkmAssertMeshIntegrity(t, tc.name, built)
		})
	}
}

func mtkmAssertMeshIntegrity(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute length mismatch", label, p.Material.Name)
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, p.Material.Name)
			}
			for _, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %s has non-finite position %v", label, p.Material.Name, pos)
				}
			}
			for _, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, p.Material.Name, uv)
				}
			}
			for _, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("%s part %s has non-unit normal %v (len=%v)", label, p.Material.Name, n, l)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of range [0,%d)", label, p.Material.Name, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshTicketMachineFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "ticketmachine",
			"-style", "japanese",
			"-canopy=true",
			"-segments", "20",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=japanese") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Explicit dimension overrides (-width, -depth, -height) match bounds and preserve unit normals.
	built, sizedRep, err := mtkmBuildScene(mtkmOptions{
		Style:    "metro",
		Width:    1.15,
		Depth:    0.75,
		Height:   2.30,
		Canopy:   true,
		Segments: 16,
		Seed:     7,
	})
	if err != nil {
		t.Fatalf("sized build: %v", err)
	}
	if math.Abs(sizedRep.Width-1.15) > 1e-3 || math.Abs(sizedRep.Depth-0.75) > 1e-3 || math.Abs(sizedRep.Height-2.30) > 1e-3 {
		t.Fatalf("unexpected sized dimensions: got %.4fx%.4fx%.4f, want 1.15x0.75x2.30", sizedRep.Width, sizedRep.Depth, sizedRep.Height)
	}
	mtkmAssertMeshIntegrity(t, "sized_metro", built)

	// -canopy=false reduces geometry complexity on vintage style.
	_, withCanopy, err := mtkmBuildScene(mtkmOptions{Style: "vintage", Canopy: true, Segments: 16, Seed: 1})
	if err != nil {
		t.Fatalf("vintage canopy=true: %v", err)
	}
	_, withoutCanopy, err := mtkmBuildScene(mtkmOptions{Style: "vintage", Canopy: false, Segments: 16, Seed: 1})
	if err != nil {
		t.Fatalf("vintage canopy=false: %v", err)
	}
	if withoutCanopy.Vertices >= withCanopy.Vertices || withoutCanopy.Height >= withCanopy.Height-0.1 {
		t.Fatalf("expected -canopy=false to reduce vintage vertices/height: with=(%d, %.3f) without=(%d, %.3f)",
			withCanopy.Vertices, withCanopy.Height, withoutCanopy.Vertices, withoutCanopy.Height)
	}
}

func TestMeshTicketMachineUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ticketmachine"},
		{"gen", "mesh", "ticketmachine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "ticketmachine", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
