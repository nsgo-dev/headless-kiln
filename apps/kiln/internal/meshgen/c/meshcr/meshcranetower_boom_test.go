package meshcr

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

// mcrnbTestStyles are the command and style that build each crane boom style.
var mcrnbTestStyles = map[string][2]string{"tower": {"cranetower", "skyscraper"}, "mobile": {"cranetruck", "all-terrain"}, "gantry": {"cranetower", "rail-gantry"}}

func TestMeshCraneBoomStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"tower", 9, 25.0},
		{"mobile", 10, 14.0},
		{"gantry", 10, 12.0},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", mcrnbTestStyles[tc.name][0],
				"-style", mcrnbTestStyles[tc.name][1],
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh %s %s exit %d, stderr=%s stdout=%s", mcrnbTestStyles[tc.name][0], mcrnbTestStyles[tc.name][1], code, stderr.String(), stdout.String())
			}

			var doc mcrnbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != mcrnbTestStyles[tc.name][1] || !doc.Lit || !doc.HasEmissive || doc.Yaw != mcrnbDefaultYaw || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Height < tc.minHeight {
				t.Fatalf("%s height too small: %.3f < %.3f", tc.name, doc.Height, tc.minHeight)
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

			// Verify mesh invariants directly via builder.
			built, _, err := mcrnbBuildModel(mcrnbOptions{
				Style: tc.name,
				Yaw:   mcrnbDefaultYaw,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcrnbBuildModel %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", tc.name, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch", tc.name, pi)
					}
					for vi, v := range m.Positions {
						if !mcrnbIsFinite(float64(v.X)) || !mcrnbIsFinite(float64(v.Y)) || !mcrnbIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %d vert %d non-finite position: %v", tc.name, pi, vi, v)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %d vert %d non-unit normal %v (len=%v)", tc.name, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mcrnbIsFinite(float64(uv.X)) || !mcrnbIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %d vert %d non-finite uv: %v", tc.name, pi, vi, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %d index %d out of range (%d)", tc.name, pi, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshCraneBoomFlagsDeterminismAndValidation(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical writes produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := mcrnbOptions{
		Style:  "tower",
		Width:  18.0,
		Depth:  30.0,
		Height: 32.0,
		Yaw:    -45.0,
		Lit:    true,
		Seed:   99,
	}
	rep1, err := mcrnbWriteGLB(p1, opts)
	if err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := mcrnbWriteGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	// Custom dimensions fit accurately and remain grounded.
	if math.Abs(rep1.Width-18.0) > 1e-3 || math.Abs(rep1.Depth-30.0) > 1e-3 || math.Abs(rep1.Height-32.0) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got %.4fx%.4fx%.4f", rep1.Width, rep1.Depth, rep1.Height)
	}
	if math.Abs(rep1.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled crane not grounded: boundsMin=%v", rep1.BoundsMin)
	}

	// -yaw rotates the boom and changes overall footprint extents.
	_, repYaw0, err := mcrnbBuildModel(mcrnbOptions{Style: "tower", Yaw: 0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("tower yaw 0: %v", err)
	}
	_, repYaw90, err := mcrnbBuildModel(mcrnbOptions{Style: "tower", Yaw: 90, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("tower yaw 90: %v", err)
	}
	if math.Abs(repYaw0.Width-repYaw90.Width) < 5.0 || math.Abs(repYaw0.Depth-repYaw90.Depth) < 5.0 {
		t.Fatalf("expected -yaw 0 vs 90 to rotate jib extents: yaw0=(%.2fx%.2f) yaw90=(%.2fx%.2f)",
			repYaw0.Width, repYaw0.Depth, repYaw90.Width, repYaw90.Depth)
	}

	// -lit=false disables all emissive output.
	builtUnlit, unlitRep, err := mcrnbBuildModel(mcrnbOptions{Style: "mobile", Yaw: 35, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("unlit mobile: %v", err)
	}
	if unlitRep.Lit || unlitRep.HasEmissive {
		t.Fatalf("expected -lit=false to clear HasEmissive: %+v", unlitRep)
	}
	for _, d := range builtUnlit.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive on %s when -lit=false, got %v", p.Material.Name, e)
			}
		}
	}

	// Non-JSON text output works.
	outTxt := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cranetower", "-style", "rail-gantry", "-yaw", "-30", "-lit=false", "-o", outTxt}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=rail-gantry") || !strings.Contains(stdout.String(), "yaw=-30.0deg") ||
		!strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), outTxt) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	// Validation error cases.
	badCases := [][]string{
		{"gen", "mesh", "cranetower", "-style", "skyscraper"},
		{"gen", "mesh", "cranetower", "-style", "skyscraper", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "cranetower", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "cranetower", "-style", "skyscraper", "-o", filepath.Join(dir, "x.glb"), "-width", "-1"},
		{"gen", "mesh", "cranetower", "-style", "rail-gantry", "-o", filepath.Join(dir, "x.glb"), "-depth", "250"},
		{"gen", "mesh", "cranetruck", "-style", "all-terrain", "-o", filepath.Join(dir, "x.glb"), "-height", "0.2"},
		{"gen", "mesh", "cranetower", "-style", "skyscraper", "-o", filepath.Join(dir, "x.glb"), "-yaw", "181"},
		{"gen", "mesh", "cranetruck", "-style", "all-terrain", "-o", filepath.Join(dir, "x.glb"), "-slew", "-181"},
		{"gen", "mesh", "cranetower", "-style", "skyscraper", "-o", filepath.Join(dir, "x.glb"), "-jib", "20"},
		{"gen", "mesh", "cranetower", "-style", "hammerhead", "-o", filepath.Join(dir, "x.glb"), "-depth", "20"},
		{"gen", "mesh", "cranetruck", "-style", "all-terrain", "-o", filepath.Join(dir, "x.glb"), "-outriggers=false"},
	}
	for _, args := range badCases {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitUsage {
			t.Fatalf("expected ExitUsage for args %v, got %d (stderr=%s)", args, code, errBuf.String())
		}
	}
}
