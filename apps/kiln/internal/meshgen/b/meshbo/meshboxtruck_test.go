package meshbo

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

func TestMeshBoxTruckAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "moving", minMats: 10},
		{name: "reefer", minMats: 10},
		{name: "armored", minMats: 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "boxtruck",
				"-style", tc.name,
				"-width", "2.5",
				"-depth", "8.2",
				"-height", "3.45",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh boxtruck %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbxtkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < 3.2 || doc.BoundsMax[1] > 3.9 {
				t.Fatalf("style %s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d glb materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			built, _, err := mbxtkBuild(mbxtkOptions{
				Style:  tc.name,
				Width:  2.5,
				Depth:  8.2,
				Height: 3.45,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbxtkBuild(%s): %v", tc.name, err)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", tc.name, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal at %d (mag=%v): %v", tc.name, part.Material.Name, i, mag, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", tc.name, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d >= %d", tc.name, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshBoxTruckOpenAndLitVariations(t *testing.T) {
	for _, style := range []string{"moving", "reefer", "armored"} {
		t.Run(style, func(t *testing.T) {
			closedBuilt, closedRep, err := mbxtkBuild(mbxtkOptions{
				Style:  style,
				Width:  2.5,
				Depth:  8.2,
				Height: 3.45,
				Open:   false,
				Lit:    false,
				Seed:   11,
			})
			if err != nil {
				t.Fatalf("closed %s: %v", style, err)
			}

			openLitBuilt, openLitRep, err := mbxtkBuild(mbxtkOptions{
				Style:  style,
				Width:  2.5,
				Depth:  8.2,
				Height: 3.45,
				Open:   true,
				Lit:    true,
				Seed:   11,
			})
			if err != nil {
				t.Fatalf("open+lit %s: %v", style, err)
			}

			// Open adds interior cargo pallets & cartons, increasing vertex/triangle/submesh counts.
			if openLitRep.Triangles <= closedRep.Triangles {
				t.Fatalf("style %s: expected open truck to have more triangles than closed (%d <= %d)",
					style, openLitRep.Triangles, closedRep.Triangles)
			}
			if openLitRep.Submeshes <= closedRep.Submeshes {
				t.Fatalf("style %s: expected open truck to include cargo box material (%d <= %d)",
					style, openLitRep.Submeshes, closedRep.Submeshes)
			}
			if math.Abs(openLitRep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s open not grounded: boundsMin=%v", style, openLitRep.BoundsMin)
			}

			// Moving style deployed ramp extends rear Z further negative.
			if style == "moving" && openLitRep.BoundsMin[2] >= closedRep.BoundsMin[2]-0.5 {
				t.Fatalf("moving open liftgate should extend rear Z bounds: closed=%v open=%v",
					closedRep.BoundsMin[2], openLitRep.BoundsMin[2])
			}

			// Verify -lit activates emissive materials while unlit has zero emissive.
			closedEmissive := 0
			for _, part := range closedBuilt.Drawables[0].Parts {
				e := part.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					closedEmissive++
				}
			}
			if closedEmissive != 0 {
				t.Fatalf("style %s unlit should have 0 emissive materials, got %d", style, closedEmissive)
			}

			litEmissive := 0
			for _, part := range openLitBuilt.Drawables[0].Parts {
				e := part.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					litEmissive++
				}
			}
			if litEmissive < 3 {
				t.Fatalf("style %s lit should have >= 3 emissive light materials, got %d", style, litEmissive)
			}
		})
	}
}

func TestMeshBoxTruckDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mbxtkOptions{
		Style:  "moving",
		Width:  2.55,
		Depth:  8.4,
		Height: 3.5,
		Open:   true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mbxtkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbxtkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mbxtkWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes for open truck cargo")
	}
}

func TestMeshBoxTruckCLIPlainOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "reefer.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "boxtruck",
		"-style", "reefer",
		"-open", "1",
		"-lit",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style=reefer") ||
		!strings.Contains(stdout.String(), "open=true") || !strings.Contains(stdout.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	badCases := [][]string{
		{"gen", "mesh", "boxtruck"},
		{"gen", "mesh", "boxtruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-style", "flatbed", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-depth", "3.0", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-depth", "15.0", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-height", "1.5", "-o", outPath},
		{"gen", "mesh", "boxtruck", "-height", "6.0", "-o", outPath},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if c := Run(args, nil, &stdout, &stderr); c != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, c, ExitUsage, stderr.String())
		}
	}
}
