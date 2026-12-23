package meshse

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
)

func TestMeshSeesawAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		reqMats      []string
	}{
		{
			name:         "classic",
			minSubmeshes: 6,
			reqMats:      []string{"seesaw_plank_paint", "seesaw_galv_steel", "seesaw_molded_seat", "seesaw_rubber_grip", "seesaw_bumper_tire", "seesaw_concrete_foot"},
		},
		{
			name:         "spring",
			minSubmeshes: 6,
			reqMats:      []string{"seesaw_beam_coat", "seesaw_galv_steel", "seesaw_spring_steel", "seesaw_molded_seat", "seesaw_rubber_grip", "seesaw_concrete_foot"},
		},
		{
			name:         "quad",
			minSubmeshes: 6,
			reqMats:      []string{"seesaw_plank_paint", "seesaw_galv_steel", "seesaw_molded_seat", "seesaw_rubber_grip", "seesaw_bumper_tire", "seesaw_concrete_foot"},
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mseswDefaultOptions()
			opts.Style = tc.name
			built, rep, err := mseswBuild(opts)
			if err != nil {
				t.Fatalf("mseswBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected report for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.7 {
				t.Fatalf("%s height too small: BoundsMax=%v", tc.name, rep.BoundsMax)
			}
			for _, reqMat := range tc.reqMats {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", tc.name, reqMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", tc.name)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", tc.name, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", tc.name, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", tc.name, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", tc.name, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", tc.name, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshSeesawOptionsAndTilt(t *testing.T) {
	// Target width, depth, height scaling while staying grounded on y=0.
	opts := mseswDefaultOptions()
	opts.Style = "classic"
	opts.Width = 3.6
	opts.Depth = 0.8
	opts.Height = 1.25
	_, rep, err := mseswBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled seesaw not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-3.6) > 1e-3 || math.Abs(rep.Depth-0.8) > 1e-3 || math.Abs(rep.Height-1.25) > 1e-3 {
		t.Fatalf("expected 3.6x0.8x1.25m, got %.4fx%.4fx%.4fm", rep.Width, rep.Depth, rep.Height)
	}

	// Tilt variation changes overall height cleanly (tilted beam reaches higher than level beam).
	levelOpts := mseswDefaultOptions()
	levelOpts.Style = "classic"
	levelOpts.Tilt = 0
	_, levelRep, err := mseswBuild(levelOpts)
	if err != nil {
		t.Fatalf("tilt=0 failed: %v", err)
	}

	tiltedOpts := mseswDefaultOptions()
	tiltedOpts.Style = "classic"
	tiltedOpts.Tilt = 18
	_, tiltedRep, err := mseswBuild(tiltedOpts)
	if err != nil {
		t.Fatalf("tilt=18 failed: %v", err)
	}
	if tiltedRep.Height <= levelRep.Height+0.15 {
		t.Fatalf("expected tilted height (%.3f) > level height (%.3f) + 0.15", tiltedRep.Height, levelRep.Height)
	}
	if math.Abs(tiltedRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tilted seesaw not grounded: %v", tiltedRep.BoundsMin)
	}

	// Negative tilt produces symmetric height on single-beam spring style.
	negOpts := mseswDefaultOptions()
	negOpts.Style = "spring"
	negOpts.Tilt = -15
	_, negRep, err := mseswBuild(negOpts)
	if err != nil {
		t.Fatalf("spring tilt=-15 failed: %v", err)
	}
	posOpts := mseswDefaultOptions()
	posOpts.Style = "spring"
	posOpts.Tilt = 15
	_, posRep, err := mseswBuild(posOpts)
	if err != nil {
		t.Fatalf("spring tilt=15 failed: %v", err)
	}
	if math.Abs(negRep.Height-posRep.Height) > 1e-3 {
		t.Fatalf("expected symmetric height for +-15deg tilt, got %.4f vs %.4f", negRep.Height, posRep.Height)
	}

	// Quad style should have significantly more geometry and depth than classic.
	quadOpts := mseswDefaultOptions()
	quadOpts.Style = "quad"
	_, quadRep, err := mseswBuild(quadOpts)
	if err != nil {
		t.Fatalf("quad build failed: %v", err)
	}
	if quadRep.Depth <= levelRep.Depth*1.5 || quadRep.Triangles <= levelRep.Triangles {
		t.Fatalf("expected quad (depth=%.2f, tris=%d) > classic (depth=%.2f, tris=%d)",
			quadRep.Depth, quadRep.Triangles, levelRep.Depth, levelRep.Triangles)
	}
}

func TestMeshSeesawDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mseswDefaultOptions()
	opts.Style = "spring"
	opts.Tilt = -12.5
	opts.Seed = 42

	if _, err := mseswWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mseswWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output, got differing bytes (%d vs %d)", len(bytesA), len(bytesB))
	}
}

func TestMeshSeesawCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outQuad := filepath.Join(dir, "quad.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "seesaw",
		"-style", "quad",
		"-tilt", "14",
		"-seed", "7",
		"-json",
		"-o", outQuad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh seesaw quad exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mseswResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outQuad ||
		doc.Style != "quad" || doc.Tilt != 14 || doc.Seed != 7 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outQuad)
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

	// Plain text run for spring style.
	outSpring := filepath.Join(dir, "spring.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "seesaw",
		"-style", "spring",
		"-o", outSpring,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh seesaw spring exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpring) || !strings.Contains(stdout.String(), "style=spring") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSeesawCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "seesaw"},
		{"gen", "mesh", "seesaw", "extra.glb", "-o", outPath},
		{"gen", "mesh", "seesaw", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "seesaw", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "seesaw", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "seesaw", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "seesaw", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "seesaw", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "seesaw", "-height", "4.0", "-o", outPath},
		{"gen", "mesh", "seesaw", "-tilt", "25", "-o", outPath},
		{"gen", "mesh", "seesaw", "-tilt", "-25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
