package meshbi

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

func TestMeshBirdcageAllStylesValidAndGrounded(t *testing.T) {
	styles := []struct {
		name      string
		wantMats  []string
		minHeight float64
	}{
		{
			name:      mbdcgStyleVictorian,
			wantMats:  []string{"birdcage_brass", "birdcage_iron", "birdcage_wood", "birdcage_ceramic", "birdcage_sand"},
			minHeight: 1.2,
		},
		{
			name:      mbdcgStyleBamboo,
			wantMats:  []string{"birdcage_bamboo", "birdcage_ivory", "birdcage_wood", "birdcage_ceramic", "birdcage_ceramic_cobalt", "birdcage_sand"},
			minHeight: 0.5,
		},
		{
			name:      mbdcgStyleAviary,
			wantMats:  []string{"birdcage_iron", "birdcage_brass", "birdcage_wood", "birdcage_ceramic", "birdcage_sand"},
			minHeight: 1.8,
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mbdcgBuild(mbdcgOptions{
				Style: tc.name,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mbdcgBuild(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("style %s: unexpected geometry counts: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s: expected height >= %.2f, got %v", tc.name, tc.minHeight, rep.BoundsMax)
			}

			matSet := make(map[string]bool, len(rep.Materials))
			for _, m := range rep.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("style %s: missing expected material %q (got %v)", tc.name, want, rep.Materials)
				}
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal %d (len=%v): %+v", tc.name, p.Material.Name, i, l, n)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %d: %+v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			if _, err := mbdcgWriteGLB(outPath, mbdcgOptions{Style: tc.name, Seed: 1}); err != nil {
				t.Fatalf("mbdcgWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.name, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshBirdcageBarsOpenAndDimensionFlags(t *testing.T) {
	// Increasing -bars increases triangle count across all styles.
	for _, style := range []string{mbdcgStyleVictorian, mbdcgStyleBamboo, mbdcgStyleAviary} {
		_, lowRep, err := mbdcgBuild(mbdcgOptions{Style: style, Bars: 12, Seed: 1})
		if err != nil {
			t.Fatalf("%s low bars: %v", style, err)
		}
		_, highRep, err := mbdcgBuild(mbdcgOptions{Style: style, Bars: 48, Seed: 1})
		if err != nil {
			t.Fatalf("%s high bars: %v", style, err)
		}
		if highRep.Triangles <= lowRep.Triangles {
			t.Fatalf("%s: expected 48 bars (%d tris) > 12 bars (%d tris)", style, highRep.Triangles, lowRep.Triangles)
		}
	}

	// Opening hinged doors on victorian & aviary extends forward (+Z) bounds.
	for _, style := range []string{mbdcgStyleVictorian, mbdcgStyleAviary} {
		_, closedRep, err := mbdcgBuild(mbdcgOptions{Style: style, Open: false, Seed: 5})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, openRep, err := mbdcgBuild(mbdcgOptions{Style: style, Open: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if openRep.BoundsMax[2] <= closedRep.BoundsMax[2] {
			t.Fatalf("%s: expected open door to extend +Z bound (open=%.4f <= closed=%.4f)", style, openRep.BoundsMax[2], closedRep.BoundsMax[2])
		}
	}

	// Opening sliding gate on bamboo produces distinct GLB bytes while staying grounded.
	dir := t.TempDir()
	closedPath := filepath.Join(dir, "bamboo_closed.glb")
	openPath := filepath.Join(dir, "bamboo_open.glb")
	if _, err := mbdcgWriteGLB(closedPath, mbdcgOptions{Style: mbdcgStyleBamboo, Open: false, Seed: 5}); err != nil {
		t.Fatalf("bamboo closed: %v", err)
	}
	openRep, err := mbdcgWriteGLB(openPath, mbdcgOptions{Style: mbdcgStyleBamboo, Open: true, Seed: 5})
	if err != nil {
		t.Fatalf("bamboo open: %v", err)
	}
	if math.Abs(openRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("bamboo open not grounded: %v", openRep.BoundsMin)
	}
	bClosed, _ := os.ReadFile(closedPath)
	bOpen, _ := os.ReadFile(openPath)
	if bytes.Equal(bClosed, bOpen) {
		t.Fatalf("expected bamboo -open=true to differ from -open=false")
	}

	// Custom radius and height scale bounds while staying grounded.
	_, tallRep, err := mbdcgBuild(mbdcgOptions{Style: mbdcgStyleAviary, Radius: 0.90, Height: 3.20, Bars: 36, Seed: 2})
	if err != nil {
		t.Fatalf("tall aviary: %v", err)
	}
	if math.Abs(tallRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tall aviary not grounded: %v", tallRep.BoundsMin)
	}
	if tallRep.BoundsMax[1] < 3.0 {
		t.Fatalf("expected tall aviary height near 3.20m, got %.4f", tallRep.BoundsMax[1])
	}
}

func TestMeshBirdcageDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "aviary_a.glb")
	outB := filepath.Join(dir, "aviary_b.glb")

	opts := mbdcgOptions{
		Style:  mbdcgStyleAviary,
		Radius: 0.65,
		Height: 2.40,
		Bars:   30,
		Open:   true,
		Seed:   42,
	}
	if _, err := mbdcgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbdcgWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output for same seed and options (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshBirdcageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVic := filepath.Join(dir, "victorian.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "birdcage",
		"-style", "victorian",
		"-radius", "0.28",
		"-height", "1.80",
		"-bars", "28",
		"-open", "1",
		"-seed", "9",
		"-json",
		"-o", outVic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh birdcage victorian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbdcgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVic ||
		doc.Style != "victorian" || doc.Bars != 28 || !doc.Open || doc.Seed != 9 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outVic)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text output for bamboo style.
	outBamboo := filepath.Join(dir, "bamboo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "birdcage",
		"-style", "bamboo",
		"-o", outBamboo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh birdcage bamboo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBamboo) || !strings.Contains(stdout.String(), "style=bamboo") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBirdcageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "birdcage"},
		{"gen", "mesh", "birdcage", "extra.glb", "-o", outPath},
		{"gen", "mesh", "birdcage", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "birdcage", "-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "birdcage", "-radius", "0.01", "-o", outPath},
		{"gen", "mesh", "birdcage", "-height", "-1.0", "-o", outPath},
		{"gen", "mesh", "birdcage", "-height", "0.05", "-o", outPath},
		{"gen", "mesh", "birdcage", "-bars", "-4", "-o", outPath},
		{"gen", "mesh", "birdcage", "-bars", "3", "-o", outPath},
		{"gen", "mesh", "birdcage", "-bars", "200", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
