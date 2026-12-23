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

func TestMeshCraneTruckAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"mobile", "utility", "wrecker"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mcrntOptions{
				Style:      style,
				Elev:       42,
				Slew:       25,
				Outriggers: true,
				Lit:        true,
				Seed:       42,
			}
			built, rep, err := mcrntBuildCraneTruck(opts)
			if err != nil {
				t.Fatalf("mcrntBuildCraneTruck(%s): %v", style, err)
			}
			if rep.Style != style || !rep.Outriggers || !rep.Lit || !rep.HasEmissive {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("style %s produced insufficient geometry: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 3.5 {
				t.Fatalf("style %s boom height too small: boundsMax=%v", style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, pi)
					}
					for vi, p := range m.Positions {
						if !mcrntIsFinite(float64(p.X)) || !mcrntIsFinite(float64(p.Y)) || !mcrntIsFinite(float64(p.Z)) {
							t.Fatalf("style %s part %d vertex %d non-finite: %+v", style, pi, vi, p)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mcrntIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %d normal %d not unit: %+v (len=%v)", style, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mcrntIsFinite(float64(uv.X)) || !mcrntIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %d uv %d non-finite: %+v", style, pi, vi, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for ii, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index[%d]=%d out of range [0,%d)", style, pi, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshCraneTruckVariations(t *testing.T) {
	base := mcrntOptions{
		Style:      "mobile",
		Elev:       20,
		Slew:       0,
		Outriggers: true,
		Lit:        true,
		Seed:       7,
	}
	_, lowRep, err := mcrntBuildCraneTruck(base)
	if err != nil {
		t.Fatalf("low elev build: %v", err)
	}

	// Higher boom elevation should raise max Y substantially.
	high := base
	high.Elev = 70
	_, highRep, err := mcrntBuildCraneTruck(high)
	if err != nil {
		t.Fatalf("high elev build: %v", err)
	}
	if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+1.5 {
		t.Fatalf("expected -elev 70 maxY (%.2f) > -elev 20 maxY (%.2f) + 1.5", highRep.BoundsMax[1], lowRep.BoundsMax[1])
	}

	// Slewing turret 90 degrees should shift boom X extent substantially.
	slewed := base
	slewed.Slew = 90
	_, slewRep, err := mcrntBuildCraneTruck(slewed)
	if err != nil {
		t.Fatalf("slew build: %v", err)
	}
	if slewRep.BoundsMax[0] <= lowRep.BoundsMax[0]+1.0 {
		t.Fatalf("expected -slew 90 maxX (%.2f) > -slew 0 maxX (%.2f) + 1.0", slewRep.BoundsMax[0], lowRep.BoundsMax[0])
	}

	// Stowed outriggers should narrow lateral X footprint vs deployed outriggers.
	stowed := base
	stowed.Outriggers = false
	_, stowedRep, err := mcrntBuildCraneTruck(stowed)
	if err != nil {
		t.Fatalf("stowed outriggers build: %v", err)
	}
	deployedSpanX := lowRep.BoundsMax[0] - lowRep.BoundsMin[0]
	stowedSpanX := stowedRep.BoundsMax[0] - stowedRep.BoundsMin[0]
	if stowedSpanX >= deployedSpanX-1.5 {
		t.Fatalf("expected stowed outriggers X span (%.2f) significantly narrower than deployed (%.2f)", stowedSpanX, deployedSpanX)
	}
	if math.Abs(stowedRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected stowed crane grounded on y=0, got %v", stowedRep.BoundsMin)
	}

	// Unlit mode should disable emissive materials.
	unlit := base
	unlit.Lit = false
	_, unlitRep, err := mcrntBuildCraneTruck(unlit)
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected -lit=false to have HasEmissive=false, got true")
	}
}

func TestMeshCraneTruckDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	baseOpts := mcrntOptions{
		Style:      "mobile",
		Width:      3.0,
		Depth:      11.2,
		Height:     3.7,
		Elev:       45,
		Slew:       -30,
		Outriggers: true,
		Lit:        true,
		Seed:       99,
	}
	if _, err := mcrntWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mcrntWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	diffOpts := baseOpts
	diffOpts.Seed = 100
	if _, err := mcrntWriteGLB(outC, diffOpts); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("gen mesh cranetruck output is not deterministic for identical options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to change geometry micro-detail")
	}
}

func TestMeshCraneTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMobile := filepath.Join(dir, "mobile.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cranetruck",
		"-style", "mobile",
		"-width", "2.9",
		"-depth", "11.0",
		"-height", "3.6",
		"-elev", "50",
		"-slew", "35",
		"-outriggers",
		"-lit",
		"-seed", "11",
		"-json",
		"-o", outMobile,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cranetruck mobile exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMobile ||
		doc.Style != "mobile" || !doc.Outriggers || !doc.Lit || !doc.HasEmissive ||
		doc.Elev != 50 || doc.Slew != 35 || doc.Submeshes < 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMobile)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 9 {
		t.Fatalf("expected >= 9 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for utility bucket truck.
	outUtility := filepath.Join(dir, "utility.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cranetruck",
		"-style", "utility",
		"-elev", "35",
		"-slew", "-45",
		"-o", outUtility,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cranetruck utility exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outUtility) || !strings.Contains(outText, "style=utility") || !strings.Contains(outText, "outriggers=true") {
		t.Fatalf("unexpected utility stdout: %q", outText)
	}

	// Plain text run for heavy wrecker with stowed outriggers and unlit lamps.
	outWrecker := filepath.Join(dir, "wrecker.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cranetruck",
		"-style", "wrecker",
		"-outriggers=false",
		"-lit=false",
		"-o", outWrecker,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cranetruck wrecker exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=wrecker") || !strings.Contains(stdout.String(), "outriggers=false") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected wrecker stdout: %q", stdout.String())
	}
}

func TestMeshCraneTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cranetruck"},
		{"gen", "mesh", "cranetruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-height", "-0.2", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-elev", "5", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-elev", "80", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-slew", "-181", "-o", outPath},
		{"gen", "mesh", "cranetruck", "-slew", "181", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
