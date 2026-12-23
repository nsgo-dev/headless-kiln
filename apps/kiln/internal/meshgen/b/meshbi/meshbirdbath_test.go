package meshbi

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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshBirdbathAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantSubmesh  int
		wantMaterial string
	}{
		{name: "classical", wantSubmesh: 5, wantMaterial: "weathered_limestone"},
		{name: "bronze", wantSubmesh: 4, wantMaterial: "verdigris_bronze"},
		{name: "tiered", wantSubmesh: 5, wantMaterial: "rustic_granite"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "birdbath",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh birdbath %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbdbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Water || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != tc.wantSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !slices.Contains(doc.Materials, tc.wantMaterial) {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.wantMaterial, doc.Materials)
			}
			if !slices.Contains(doc.Materials, "water_surface") {
				t.Fatalf("%s missing water_surface material when -water=true: %v", tc.name, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.70 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mbdbBuild(mbdbOptions{
				Style:  tc.name,
				Width:  mbdbDefaultWidth,
				Depth:  mbdbDefaultDepth,
				Height: mbdbDefaultHeight,
				Water:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbdbBuild %s: %v", tc.name, err)
			}
			mbdbAssertValidBuilt(t, tc.name, built)
		})
	}
}

func TestMeshBirdbathWaterToggle(t *testing.T) {
	for _, style := range []string{"classical", "bronze", "tiered"} {
		t.Run(style, func(t *testing.T) {
			_, wetRep, err := mbdbBuild(mbdbOptions{
				Style:  style,
				Width:  mbdbDefaultWidth,
				Depth:  mbdbDefaultDepth,
				Height: mbdbDefaultHeight,
				Water:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbdbBuild(%s, water=true): %v", style, err)
			}
			_, dryRep, err := mbdbBuild(mbdbOptions{
				Style:  style,
				Width:  mbdbDefaultWidth,
				Depth:  mbdbDefaultDepth,
				Height: mbdbDefaultHeight,
				Water:  false,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbdbBuild(%s, water=false): %v", style, err)
			}
			if dryRep.Submeshes != wetRep.Submeshes-1 {
				t.Fatalf("%s: expected dry submeshes %d, got %d", style, wetRep.Submeshes-1, dryRep.Submeshes)
			}
			if slices.Contains(dryRep.Materials, "water_surface") {
				t.Fatalf("%s: dry birdbath should not include water_surface, got %v", style, dryRep.Materials)
			}
			if dryRep.Triangles >= wetRep.Triangles {
				t.Fatalf("%s: expected fewer triangles without water (%d >= %d)", style, dryRep.Triangles, wetRep.Triangles)
			}
		})
	}
}

func TestMeshBirdbathDimensionsAndEllipticalNormals(t *testing.T) {
	built, rep, err := mbdbBuild(mbdbOptions{
		Style:  "classical",
		Width:  0.90,
		Depth:  0.60,
		Height: 1.25,
		Water:  true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("mbdbBuild elliptical: %v", err)
	}
	mbdbAssertValidBuilt(t, "classical_elliptical", built)

	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded minY=0, got %v", rep.BoundsMin[1])
	}
	spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
	spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
	if spanX <= spanZ*1.25 {
		t.Fatalf("expected elliptical width > depth: spanX=%.4f spanZ=%.4f", spanX, spanZ)
	}
	if rep.BoundsMax[1] < 1.15 {
		t.Fatalf("expected height >= 1.15 for -height 1.25, got %.4f", rep.BoundsMax[1])
	}
}

func TestMeshBirdbathDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "99"},
		{outB, "99"},
		{outC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "birdbath", "-style", "tiered", "-seed", tc.seed, "-o", tc.out}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed %s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("same seed produced non-deterministic GLB output")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("different seeds unexpectedly produced identical GLB output")
	}
}

func TestMeshBirdbathUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{
			name:    "missing output",
			args:    []string{"gen", "mesh", "birdbath", "-style", "classical"},
			wantSub: "needs -o",
		},
		{
			name:    "invalid style",
			args:    []string{"gen", "mesh", "birdbath", "-style", "marble", "-o", outPath},
			wantSub: "-style must be",
		},
		{
			name:    "invalid width",
			args:    []string{"gen", "mesh", "birdbath", "-width", "0.05", "-o", outPath},
			wantSub: "-width must be",
		},
		{
			name:    "invalid depth",
			args:    []string{"gen", "mesh", "birdbath", "-depth", "9.0", "-o", outPath},
			wantSub: "-depth must be",
		},
		{
			name:    "invalid height",
			args:    []string{"gen", "mesh", "birdbath", "-height", "0.1", "-o", outPath},
			wantSub: "-height must be",
		},
		{
			name:    "positional arg",
			args:    []string{"gen", "mesh", "birdbath", "-o", outPath, "extra"},
			wantSub: "takes no positional arguments",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantSub) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.wantSub, stderr.String())
			}
		})
	}
}

func mbdbAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 {
				t.Fatalf("%s part %s: empty mesh", label, part.Material.Name)
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s part %s: attribute length mismatch", label, part.Material.Name)
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("%s part %s: indices not multiple of 3", label, part.Material.Name)
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s: non-finite position at %d", label, part.Material.Name, i)
				}
			}
			for i, uv := range m.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s: non-finite UV at %d", label, part.Material.Name, i)
				}
			}
			for i, n := range m.Normals {
				l := mbdbLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", label, part.Material.Name, i, l)
				}
			}
			nVerts := uint32(len(m.Positions))
			for i, idx := range m.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", label, part.Material.Name, idx, i, nVerts)
				}
			}
		}
	}
}
