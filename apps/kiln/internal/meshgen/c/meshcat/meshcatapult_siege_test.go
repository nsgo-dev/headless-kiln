package meshcat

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

// mctpsTestStyles are the catapult styles that build each siege catapult style.
var mctpsTestStyles = map[string]string{"onager": "torsion-onager", "mangonel": "iron-mangonel", "firepot": "firepot"}

func TestMeshCatapultSiegeAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"onager", 7},
		{"mangonel", 6},
		{"firepot", 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mctpsBuildScene(mctpsOptions{
				Style: tc.name,
				Arm:   0.35,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mctpsBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || !rep.HasEmissive {
				t.Fatalf("unexpected report style/emissive: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", tc.name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", tc.name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV at %d: %v", tc.name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", tc.name, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "catapult",
				"-style", mctpsTestStyles[tc.name],
				"-arm-angle", "43",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mctpsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes < tc.minSubmeshes || doc.Style != mctpsTestStyles[tc.name] || doc.Arm != 0.35 {
				t.Fatalf("unexpected CLI JSON result: %+v", doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minSubmeshes {
				t.Fatalf("style %s expected >= %d materials in GLB, got %d", tc.name, tc.minSubmeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshCatapultSiegeFlagsArmLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	args := []string{
		"gen", "mesh", "catapult",
		"-style", "firepot",
		"-width", "2.8",
		"-length", "4.2",
		"-height", "3.0",
		"-arm-angle", "61",
		"-lit=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=firepot") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: %d stderr=%s", code, stderrB.String())
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output for identical flags and seed")
	}

	// Verify -arm elevates the throwing arm from cocked (0.0) to fired (1.0).
	_, cockedRep, err := mctpsBuildScene(mctpsOptions{
		Style: "mangonel",
		Arm:   0.0,
		Lit:   false,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("cocked mangonel: %v", err)
	}
	_, firedRep, err := mctpsBuildScene(mctpsOptions{
		Style: "mangonel",
		Arm:   1.0,
		Lit:   false,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("fired mangonel: %v", err)
	}
	if firedRep.BoundsMax[1] <= cockedRep.BoundsMax[1]+0.4 {
		t.Fatalf("expected fired arm (1.0) to raise max Y noticeably over cocked (0.0): cocked=%v fired=%v", cockedRep.BoundsMax[1], firedRep.BoundsMax[1])
	}
	if math.Abs(cockedRep.BoundsMin[1]) > 1e-4 || math.Abs(firedRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected both arm poses grounded at y=0: cocked=%v fired=%v", cockedRep.BoundsMin, firedRep.BoundsMin)
	}

	// Verify -lit toggles emissive materials on firepot and onager.
	_, litRep, err := mctpsBuildScene(mctpsOptions{
		Style: "firepot",
		Arm:   0.35,
		Lit:   true,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("lit firepot: %v", err)
	}
	_, unlitRep, err := mctpsBuildScene(mctpsOptions{
		Style: "firepot",
		Arm:   0.35,
		Lit:   false,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("unlit firepot: %v", err)
	}
	if !litRep.HasEmissive || unlitRep.HasEmissive {
		t.Fatalf("expected -lit=true emissive and -lit=false non-emissive: lit=%+v unlit=%+v", litRep, unlitRep)
	}

	// Verify custom dimensions widen and lengthen the chassis bounds.
	_, defaultRep, err := mctpsBuildScene(mctpsOptions{
		Style: "onager",
		Arm:   0.35,
		Lit:   false,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("default onager: %v", err)
	}
	_, wideRep, err := mctpsBuildScene(mctpsOptions{
		Style:  "onager",
		Width:  3.4,
		Depth:  5.0,
		Height: 3.1,
		Arm:    0.35,
		Lit:    false,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("wide onager: %v", err)
	}
	defaultSpanX := defaultRep.BoundsMax[0] - defaultRep.BoundsMin[0]
	wideSpanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	if wideSpanX <= defaultSpanX+0.5 {
		t.Fatalf("expected custom -width to expand X bounds: default=%v wide=%v", defaultSpanX, wideSpanX)
	}
}

func TestMeshCatapultSiegeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "catapult", "-style", "torsion-onager"},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "extra.glb", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "catapult", "-style", "siege", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-width", "0", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-length", "0", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-arm-angle", "21", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "torsion-onager", "-arm-angle", "83", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "iron-mangonel", "-loaded", "-o", outPath},
		{"gen", "mesh", "catapult", "-style", "mangonel", "-lit", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
