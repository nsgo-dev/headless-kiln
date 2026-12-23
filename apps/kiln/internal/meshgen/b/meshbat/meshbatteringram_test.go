package meshbat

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

func TestMeshBatteringRamAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style         string
		minSubmeshes  int
		wantMaterials []string
	}{
		{
			style:         "covered",
			minSubmeshes:  5,
			wantMaterials: []string{"batteringram_oak_timber", "batteringram_forged_iron", "batteringram_cast_bronze", "batteringram_weathered_hide", "batteringram_hemp_rope"},
		},
		{
			style:         "open",
			minSubmeshes:  4,
			wantMaterials: []string{"batteringram_oak_timber", "batteringram_forged_iron", "batteringram_weathered_hide", "batteringram_hemp_rope"},
		},
		{
			style:         "war",
			minSubmeshes:  5,
			wantMaterials: []string{"batteringram_oak_timber", "batteringram_forged_iron", "batteringram_cast_bronze", "batteringram_weathered_hide", "batteringram_ember_glow"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			built, rep, err := mbtrBuild(mbtrOptions{
				Style:  tc.style,
				Width:  mbtrDefaultWidth,
				Depth:  mbtrDefaultDepth,
				Height: mbtrDefaultHeight,
				Swing:  0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbtrBuild(%s): %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s produced empty mesh: verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s expected >= %d submeshes, got %d (%v)", tc.style, tc.minSubmeshes, rep.Submeshes, rep.Materials)
			}
			matSet := make(map[string]bool, len(rep.Materials))
			for _, name := range rep.Materials {
				matSet[name] = true
			}
			for _, want := range tc.wantMaterials {
				if !matSet[want] {
					t.Fatalf("style %s missing expected material %q in %v", tc.style, want, rep.Materials)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < mbtrDefaultHeight*0.75 {
				t.Fatalf("style %s unexpectedly short: boundsMax=%v", tc.style, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s attribute mismatch", tc.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", tc.style, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %s non-unit normal at %d: len=%v", tc.style, part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", tc.style, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d >= %d", tc.style, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshBatteringRamSwingAndDeterminism(t *testing.T) {
	// Verify swing shifts the ram head forward along +Z.
	_, backRep, err := mbtrBuild(mbtrOptions{
		Style: "covered", Width: 2.4, Depth: 5.6, Height: 3.2, Swing: -20, Seed: 7,
	})
	if err != nil {
		t.Fatalf("swing -20 build: %v", err)
	}
	_, fwdRep, err := mbtrBuild(mbtrOptions{
		Style: "covered", Width: 2.4, Depth: 5.6, Height: 3.2, Swing: 20, Seed: 7,
	})
	if err != nil {
		t.Fatalf("swing +20 build: %v", err)
	}
	if fwdRep.BoundsMax[2] <= backRep.BoundsMax[2]+0.3 {
		t.Fatalf("expected forward swing to extend boundsMax.Z: back=%v fwd=%v", backRep.BoundsMax[2], fwdRep.BoundsMax[2])
	}

	// Verify byte-for-byte determinism for identical parameters.
	dir := t.TempDir()
	outA := filepath.Join(dir, "war_a.glb")
	outB := filepath.Join(dir, "war_b.glb")
	opts := mbtrOptions{Style: "war", Width: 3.2, Depth: 7.4, Height: 4.0, Swing: 8, Seed: 99}
	if _, err := mbtrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbtrWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected identical deterministic GLB bytes, got len %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshBatteringRamCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCovered := filepath.Join(dir, "covered.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "batteringram",
		"-style", "covered",
		"-width", "2.6",
		"-depth", "6.0",
		"-height", "3.4",
		"-swing", "10",
		"-seed", "12",
		"-json",
		"-o", outCovered,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh batteringram covered exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCovered ||
		doc.Style != "covered" || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCovered)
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

	// Plain text output for war style.
	outWar := filepath.Join(dir, "war.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "batteringram",
		"-style", "war",
		"-o", outWar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh batteringram war exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWar) || !strings.Contains(stdout.String(), "style=war") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBatteringRamCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "batteringram"},
		{"gen", "mesh", "batteringram", "extra.glb", "-o", outPath},
		{"gen", "mesh", "batteringram", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "batteringram", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "batteringram", "-width", "20", "-o", outPath},
		{"gen", "mesh", "batteringram", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "batteringram", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "batteringram", "-swing", "45", "-o", outPath},
		{"gen", "mesh", "batteringram", "-swing", "-30", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
