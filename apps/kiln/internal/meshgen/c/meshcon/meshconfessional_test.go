package meshcon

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

func TestMeshConfessionalStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
		minHeight    float64
	}{
		{name: "gothic", minMaterials: 8, minHeight: 2.9},
		{name: "baroque", minMaterials: 8, minHeight: 2.7},
		{name: "abbey", minMaterials: 8, minHeight: 2.6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "confessional",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh confessional %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnfsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || math.Abs(doc.Open-mcnfsDefaultOpen) > 1e-6 ||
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

			built, _, err := mcnfsBuildScene(mcnfsOptions{
				Style: tc.name,
				Open:  mcnfsDefaultOpen,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcnfsBuildScene %s: %v", tc.name, err)
			}
			mcnfsAssertMeshIntegrity(t, tc.name, built)
		})
	}
}

func mcnfsAssertMeshIntegrity(t *testing.T, label string, built *scenemodel.Built) {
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

func TestMeshConfessionalFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "confessional",
			"-style", "baroque",
			"-open", "0.4",
			"-lit=true",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=baroque") {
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

	// Custom dimensions (-width, -depth, -height) match bounds and preserve unit normals.
	built, sizedRep, err := mcnfsBuildScene(mcnfsOptions{
		Style:  "gothic",
		Width:  3.00,
		Depth:  1.40,
		Height: 3.60,
		Open:   0.0,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("sized build: %v", err)
	}
	if math.Abs(sizedRep.Width-3.00) > 1e-3 || math.Abs(sizedRep.Depth-1.40) > 1e-3 || math.Abs(sizedRep.Height-3.60) > 1e-3 {
		t.Fatalf("unexpected sized dimensions: got %.4fx%.4fx%.4f, want 3.00x1.40x3.60", sizedRep.Width, sizedRep.Depth, sizedRep.Height)
	}
	if math.Abs(sizedRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("sized build not grounded at y=0: bounds_min=%v", sizedRep.BoundsMin)
	}
	mcnfsAssertMeshIntegrity(t, "sized_gothic", built)

	// Opening the central door (-open 0.85 vs 0.0) swings outward and increases overall depth.
	_, closedRep, err := mcnfsBuildScene(mcnfsOptions{Style: "abbey", Open: 0.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("abbey open=0: %v", err)
	}
	openBuilt, openRep, err := mcnfsBuildScene(mcnfsOptions{Style: "abbey", Open: 0.85, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("abbey open=0.85: %v", err)
	}
	if openRep.Depth <= closedRep.Depth+0.2 {
		t.Fatalf("expected -open=0.85 to swing door outward and increase depth: closed=%.3f open=%.3f", closedRep.Depth, openRep.Depth)
	}
	mcnfsAssertMeshIntegrity(t, "open_abbey", openBuilt)

	// -lit=false disables sanctuary lamp emissive and omits inner flame core vertices.
	litBuilt, litRep, err := mcnfsBuildScene(mcnfsOptions{Style: "gothic", Open: 0.25, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("gothic lit=true: %v", err)
	}
	unlitBuilt, unlitRep, err := mcnfsBuildScene(mcnfsOptions{Style: "gothic", Open: 0.25, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("gothic lit=false: %v", err)
	}
	if unlitRep.Vertices >= litRep.Vertices {
		t.Fatalf("expected -lit=false to omit lamp flame core: lit=%d unlit=%d", litRep.Vertices, unlitRep.Vertices)
	}
	var litEmit, unlitEmit float32
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "gothic_sanctuary_lamp" {
			litEmit = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "gothic_sanctuary_lamp" {
			unlitEmit = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEmit <= 0 || unlitEmit != 0 {
		t.Fatalf("expected sanctuary lamp emissive lit>0 and unlit==0, got lit=%v unlit=%v", litEmit, unlitEmit)
	}
}

func TestMeshConfessionalUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "confessional"},
		{"gen", "mesh", "confessional", "extra.glb", "-o", outPath},
		{"gen", "mesh", "confessional", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "confessional", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "confessional", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "confessional", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "confessional", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "confessional", "-open", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
