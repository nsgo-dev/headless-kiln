package meshpi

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

func TestMeshGrandPianoAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name          string
		wantPrimary   string
		wantLeather   string
		wantGilded    bool
		wantMinSubmsh int
	}{
		{"concert", "EbonyLacquer", "BlackLeather", false, 11},
		{"salon", "PearlLacquer", "CreamLeather", false, 11},
		{"antique", "MahoganyWood", "BurgundyLeather", true, 12},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mgrdpCommand}, []string{
				"gen", "mesh", "piano",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh piano %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgrdpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Seed != 42 || math.Abs(doc.Lid-0.75) > 1e-6 || !doc.Bench {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.wantMinSubmsh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !mgrdpHasString(doc.Materials, tc.wantPrimary) ||
				!mgrdpHasString(doc.Materials, "CastGoldHarp") ||
				!mgrdpHasString(doc.Materials, "IvoryKeys") ||
				!mgrdpHasString(doc.Materials, "EbonyKeys") ||
				!mgrdpHasString(doc.Materials, "SteelStrings") ||
				!mgrdpHasString(doc.Materials, "CopperStrings") ||
				!mgrdpHasString(doc.Materials, tc.wantLeather) {
				t.Fatalf("%s missing expected materials in %v", tc.name, doc.Materials)
			}
			if tc.wantGilded && !mgrdpHasString(doc.Materials, "GildedTrim") {
				t.Fatalf("%s expected GildedTrim material in %v", tc.name, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.35 {
				t.Fatalf("%s open lid height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := mgrdpBuild(mgrdpOptions{
				Style: tc.name,
				Lid:   0.75,
				Bench: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mgrdpBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mgrdpIsFinite(float64(v.X)) || !mgrdpIsFinite(float64(v.Y)) || !mgrdpIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !mgrdpIsFinite(float64(uv.X)) || !mgrdpIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s has non-finite uv %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshGrandPianoLidBenchAndCustomDims(t *testing.T) {
	dir := t.TempDir()

	// Lid=1.0 (45 deg full stick) raises +Y bounds substantially over lid=0.0 (closed).
	_, closedRep, err := mgrdpBuild(mgrdpOptions{Style: "concert", Lid: 0.0, Bench: true, Seed: 7})
	if err != nil {
		t.Fatalf("concert closed build: %v", err)
	}
	_, openRep, err := mgrdpBuild(mgrdpOptions{Style: "concert", Lid: 1.0, Bench: true, Seed: 7})
	if err != nil {
		t.Fatalf("concert open build: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.65 {
		t.Fatalf("expected full-stick lid to raise +Y bounds (closed=%.3f, open=%.3f)", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}
	if math.Abs(closedRep.BoundsMin[1]) > 1e-5 || math.Abs(openRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded piano for closed (%v) and open (%v)", closedRep.BoundsMin, openRep.BoundsMin)
	}

	// Bench=false removes leather submesh, reduces triangles, and pulls +Z bounds inward.
	_, noBenchRep, err := mgrdpBuild(mgrdpOptions{Style: "salon", Lid: 0.5, Bench: false, Seed: 7})
	if err != nil {
		t.Fatalf("salon no-bench build: %v", err)
	}
	_, withBenchRep, err := mgrdpBuild(mgrdpOptions{Style: "salon", Lid: 0.5, Bench: true, Seed: 7})
	if err != nil {
		t.Fatalf("salon with-bench build: %v", err)
	}
	if withBenchRep.Triangles <= noBenchRep.Triangles {
		t.Fatalf("expected bench to add triangles (with=%d, without=%d)", withBenchRep.Triangles, noBenchRep.Triangles)
	}
	if withBenchRep.BoundsMax[2] <= noBenchRep.BoundsMax[2]+0.50 {
		t.Fatalf("expected bench to extend +Z bounds (with=%.3f, without=%.3f)", withBenchRep.BoundsMax[2], noBenchRep.BoundsMax[2])
	}
	if mgrdpHasString(noBenchRep.Materials, "CreamLeather") {
		t.Fatalf("expected no leather material when -bench=false, got %v", noBenchRep.Materials)
	}
	if math.Abs(noBenchRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("no-bench piano not grounded at y=0: %v", noBenchRep.BoundsMin)
	}

	// Custom dimensions and flags via CLI plain output.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mgrdpCommand}, []string{
		"gen", "mesh", "piano",
		"-style", "antique",
		"-width", "1.65",
		"-depth", "2.40",
		"-height", "1.08",
		"-lid-angle", "22.5",
		"-bench=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=antique") ||
		!strings.Contains(outText, "1.65x2.40x1.08m") || !strings.Contains(outText, "lid=0.50") ||
		!strings.Contains(outText, "bench=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshGrandPianoDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mgrdpCommand}, []string{
			"gen", "mesh", "piano",
			"-style", "antique",
			"-lid-angle", "29.25",
			"-bench=true",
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

func TestMeshGrandPianoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "piano"},
		{"gen", "mesh", "piano", "extra.glb", "-o", outPath},
		{"gen", "mesh", "piano", "-style", "upright", "-o", outPath},
		{"gen", "mesh", "piano", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "piano", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "piano", "-depth", "20", "-o", outPath},
		{"gen", "mesh", "piano", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "piano", "-lid-angle", "-0.1", "-o", outPath},
		{"gen", "mesh", "piano", "-lid-angle", "46", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mgrdpCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mgrdpHasString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
