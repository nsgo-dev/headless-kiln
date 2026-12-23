package meshsu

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

func TestMeshSubwayTrainAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "metro", minMats: 12},
		{name: "commuter", minMats: 12},
		{name: "retro", minMats: 12},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "subwaytrain",
				"-style", tc.name,
				"-width", "2.95",
				"-depth", "18.0",
				"-height", "3.65",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh subwaytrain %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msbwtResult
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
			if doc.BoundsMax[1] < 3.3 || doc.BoundsMax[1] > 4.0 {
				t.Fatalf("style %s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}
			spanZ := doc.BoundsMax[2] - doc.BoundsMin[2]
			if spanZ < 17.5 || spanZ > 20.0 {
				t.Fatalf("style %s unexpected length spanZ=%.3f (min=%v max=%v)", tc.name, spanZ, doc.BoundsMin, doc.BoundsMax)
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

			built, _, err := msbwtBuild(msbwtOptions{
				Style:  tc.name,
				Width:  2.95,
				Depth:  18.0,
				Height: 3.65,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("msbwtBuild(%s): %v", tc.name, err)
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

func TestMeshSubwayTrainOpenAndLitVariations(t *testing.T) {
	closedBuilt, closedRep, err := msbwtBuild(msbwtOptions{
		Style:  "commuter",
		Width:  2.95,
		Depth:  18.0,
		Height: 3.65,
		Open:   false,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	openLitBuilt, openLitRep, err := msbwtBuild(msbwtOptions{
		Style:  "commuter",
		Width:  2.95,
		Depth:  18.0,
		Height: 3.65,
		Open:   true,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("open+lit build: %v", err)
	}

	if closedRep.Open || closedRep.Lit || !openLitRep.Open || !openLitRep.Lit {
		t.Fatalf("unexpected open/lit report flags: closed=%+v openLit=%+v", closedRep, openLitRep)
	}

	// Verify open doors actually displace vertices relative to closed doors.
	closedBody := closedBuilt.Drawables[0].Parts[0].Mesh.Positions
	openBody := openLitBuilt.Drawables[0].Parts[0].Mesh.Positions
	if len(closedBody) != len(openBody) {
		t.Fatalf("expected equal body vertex count for open vs closed, got %d vs %d", len(closedBody), len(openBody))
	}
	moved := 0
	for i := range closedBody {
		dx := math.Abs(float64(closedBody[i].X - openBody[i].X))
		dz := math.Abs(float64(closedBody[i].Z - openBody[i].Z))
		if dx > 1e-3 || dz > 1e-3 {
			moved++
		}
	}
	if moved == 0 {
		t.Fatalf("expected -open to displace sliding door vertices")
	}

	// Verify -lit activates emissive materials while unlit has zero emissive.
	emissiveClosed := 0
	for _, p := range closedBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			emissiveClosed++
		}
	}
	if emissiveClosed != 0 {
		t.Fatalf("expected 0 emissive materials when lit=false, got %d", emissiveClosed)
	}

	emissiveLit := 0
	for _, p := range openLitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			emissiveLit++
		}
	}
	if emissiveLit != 4 {
		t.Fatalf("expected 4 emissive materials (headlight, taillight, LED, cabin strip) when lit=true, got %d", emissiveLit)
	}
}

func TestMeshSubwayTrainDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "subwaytrain", "-style", "retro", "-open", "1", "-lit", "-seed", "42", "-o", outA,
	}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), "style=retro") || !strings.Contains(stdoutA.String(), "open=true") || !strings.Contains(stdoutA.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "subwaytrain", "-style", "retro", "-open", "1", "-lit", "-seed", "42", "-o", outB,
	}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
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
		t.Fatalf("expected byte-for-byte deterministic GLB for identical seed")
	}
}

func TestMeshSubwayTrainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "subwaytrain"},
		{"gen", "mesh", "subwaytrain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-style", "monorail", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-width", "1.5", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-depth", "35.0", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "subwaytrain", "-height", "6.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
