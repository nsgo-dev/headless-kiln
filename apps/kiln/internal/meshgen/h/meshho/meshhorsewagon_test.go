package meshho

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

func TestMeshHorseWagonAllStylesValidAndGrounded(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		wantMats     []string
	}{
		{
			name:         mhwgStyleHayWagon,
			minSubmeshes: 6,
			wantMats:     []string{"oak_wood", "dark_timber", "forged_iron", "burnished_brass", "golden_hay", "lantern_glow"},
		},
		{
			name:         mhwgStyleBuckboard,
			minSubmeshes: 7,
			wantMats:     []string{"oak_wood", "dark_timber", "leather_upholstery", "forged_iron", "burnished_brass", "crate_wood", "lantern_glow"},
		},
		{
			name:         mhwgStyleCarriage,
			minSubmeshes: 8,
			wantMats:     []string{"oak_wood", "dark_timber", "coach_lacquer", "leather_upholstery", "forged_iron", "burnished_brass", "carriage_glass", "lantern_glow"},
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mhwgBuildScene(mhwgOptions{
				Style: tc.name,
				Cargo: true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mhwgBuildScene(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: expected >= %d submeshes, got %d (%v)", tc.name, tc.minSubmeshes, rep.Submeshes, rep.Materials)
			}
			matSet := make(map[string]bool, len(rep.Materials))
			for _, m := range rep.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s: missing expected material %q in %v", tc.name, want, rep.Materials)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded wagon on y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.2 {
				t.Fatalf("%s: expected realistic wagon height > 1.2m, boundsMax=%v", tc.name, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", tc.name, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d",
							tc.name, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", tc.name, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mhwgIsFinite(float64(p.X)) || !mhwgIsFinite(float64(p.Y)) || !mhwgIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", tc.name, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mhwgIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", tc.name, part.Material.Name, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if !mhwgIsFinite(float64(uv.X)) || !mhwgIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite %v", tc.name, part.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", tc.name, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshHorseWagonFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options must produce byte-identical GLBs.
	outA := filepath.Join(dir, "hay_a.glb")
	outB := filepath.Join(dir, "hay_b.glb")
	opts := mhwgOptions{
		Style:  mhwgStyleHayWagon,
		Width:  1.80,
		Depth:  3.80,
		Height: 2.20,
		Spokes: 14,
		Steer:  15.0,
		Cargo:  true,
		Lit:    true,
		Seed:   777,
	}
	if _, err := mhwgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhwgWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Height scaling changes BoundsMax[1] proportionally while keeping grounded y=0.
	_, repDefault, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleCarriage, Cargo: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("default carriage: %v", err)
	}
	_, repTall, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleCarriage, Height: 3.57, Cargo: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("tall carriage: %v", err)
	}
	if math.Abs(repTall.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled carriage grounded at y=0, got %v", repTall.BoundsMin[1])
	}
	wantRatio := 3.57 / mhwgDefaultsForStyle(mhwgStyleCarriage).height
	gotRatio := repTall.BoundsMax[1] / repDefault.BoundsMax[1]
	if math.Abs(gotRatio-wantRatio) > 1e-2 {
		t.Fatalf("expected height scale ratio %.3f, got %.3f", wantRatio, gotRatio)
	}

	// Cargo toggle removes cargo submeshes and reduces triangles.
	_, repNoCargo, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleHayWagon, Cargo: false, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("no cargo: %v", err)
	}
	_, repWithCargo, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleHayWagon, Cargo: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("with cargo: %v", err)
	}
	if repNoCargo.Triangles >= repWithCargo.Triangles {
		t.Fatalf("expected fewer triangles without cargo: no=%d with=%d", repNoCargo.Triangles, repWithCargo.Triangles)
	}
	for _, m := range repNoCargo.Materials {
		if m == "golden_hay" {
			t.Fatalf("did not expect golden_hay when cargo=false")
		}
	}

	// Lit toggle omits lantern_glow when lit=false.
	_, repUnlit, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleBuckboard, Cargo: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit buckboard: %v", err)
	}
	for _, m := range repUnlit.Materials {
		if m == "lantern_glow" {
			t.Fatalf("did not expect lantern_glow when lit=false")
		}
	}

	// Steering rotates draft shafts laterally, expanding X bounds.
	_, repStraight, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleBuckboard, Steer: 0, Cargo: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("straight buckboard: %v", err)
	}
	_, repSteered, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleBuckboard, Steer: 30, Cargo: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("steered buckboard: %v", err)
	}
	if repSteered.BoundsMax[0] <= repStraight.BoundsMax[0]+0.2 {
		t.Fatalf("expected steer=30 to extend +X bounds: straight=%.3f steered=%.3f", repStraight.BoundsMax[0], repSteered.BoundsMax[0])
	}

	// Spokes count changes triangle count.
	_, repSpoke8, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleHayWagon, Spokes: 8, Cargo: false, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("spokes 8: %v", err)
	}
	_, repSpoke18, err := mhwgBuildScene(mhwgOptions{Style: mhwgStyleHayWagon, Spokes: 18, Cargo: false, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("spokes 18: %v", err)
	}
	if repSpoke18.Triangles <= repSpoke8.Triangles {
		t.Fatalf("expected more triangles with 18 spokes than 8: 8=%d 18=%d", repSpoke8.Triangles, repSpoke18.Triangles)
	}
}

func TestMeshHorseWagonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCarriage := filepath.Join(dir, "royal_carriage.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "horsewagon",
		"-style", "carriage",
		"-width", "1.80",
		"-depth", "3.90",
		"-height", "2.45",
		"-spokes", "16",
		"-steer", "-12.5",
		"-cargo=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outCarriage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh horsewagon carriage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhwgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCarriage ||
		doc.Style != "carriage" || doc.Spokes != 16 || !doc.Cargo || !doc.Lit ||
		doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded carriage, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCarriage)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 8 {
		t.Fatalf("expected >= 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for buckboard style.
	outBuckboard := filepath.Join(dir, "frontier_buckboard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "horsewagon",
		"-style", "buckboard",
		"-cargo=false",
		"-o", outBuckboard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh horsewagon buckboard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBuckboard) ||
		!strings.Contains(stdout.String(), "style=buckboard") ||
		!strings.Contains(stdout.String(), "cargo=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHorseWagonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "horsewagon"},
		{"gen", "mesh", "horsewagon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-height", "6.0", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-spokes", "4", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-spokes", "24", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-steer", "-40", "-o", outPath},
		{"gen", "mesh", "horsewagon", "-steer", "45", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
