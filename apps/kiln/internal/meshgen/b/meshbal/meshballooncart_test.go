package meshbal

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

func TestMeshBalloonCartStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mblctStyleCarnival,
		mblctStylePark,
		mblctStyleFestival,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mblctBuild(mblctOptions{
				Style:    style,
				Width:    1.4,
				Depth:    0.85,
				Height:   2.2,
				Balloons: 18,
				Lit:      false,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mblctBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 10 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("style %s degenerate bounds on axis %d: min=%v max=%v", style, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}

			seenMat := make(map[string]bool)
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if seenMat[p.Material.Name] {
						t.Fatalf("style %s duplicate material name %q", style, p.Material.Name)
					}
					seenMat[p.Material.Name] = true
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s mismatched vertex attributes", style, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d: %v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite UV at %d: %v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshBalloonCartFlagsAndLitToggle(t *testing.T) {
	// Verify -lit toggles emissive output across styles.
	for _, style := range []string{mblctStyleCarnival, mblctStylePark, mblctStyleFestival} {
		unlit, _, err := mblctBuild(mblctOptions{Style: style, Balloons: 14, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("unlit build(%s): %v", style, err)
		}
		for _, p := range unlit.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("style %s unlit part %s unexpectedly emissive: %v", style, p.Material.Name, e)
			}
		}

		litBuilt, _, err := mblctBuild(mblctOptions{Style: style, Balloons: 14, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("lit build(%s): %v", style, err)
		}
		emissiveCount := 0
		for _, p := range litBuilt.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				emissiveCount++
			}
		}
		if emissiveCount == 0 {
			t.Fatalf("style %s lit build produced no emissive materials", style)
		}
	}

	// Verify -balloons and dimensions affect mesh counts and bounds.
	_, smallRep, err := mblctBuild(mblctOptions{
		Style:    mblctStyleCarnival,
		Width:    1.0,
		Depth:    0.7,
		Height:   1.8,
		Balloons: 6,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("small build: %v", err)
	}
	_, largeRep, err := mblctBuild(mblctOptions{
		Style:    mblctStyleCarnival,
		Width:    2.2,
		Depth:    1.3,
		Height:   3.0,
		Balloons: 28,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	if largeRep.Triangles <= smallRep.Triangles {
		t.Fatalf("expected more triangles with more balloons: large=%d small=%d", largeRep.Triangles, smallRep.Triangles)
	}
	if (largeRep.BoundsMax[0] - largeRep.BoundsMin[0]) <= (smallRep.BoundsMax[0] - smallRep.BoundsMin[0]) {
		t.Fatalf("expected wider X bounds for wider cart: large=%v..%v small=%v..%v", largeRep.BoundsMin, largeRep.BoundsMax, smallRep.BoundsMin, smallRep.BoundsMax)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+0.5 {
		t.Fatalf("expected taller Y bounds for taller cart: large=%.3f small=%.3f", largeRep.BoundsMax[1], smallRep.BoundsMax[1])
	}
}

func TestMeshBalloonCartDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mblctOptions{
		Style:    mblctStyleFestival,
		Width:    1.6,
		Depth:    0.95,
		Height:   2.4,
		Balloons: 20,
		Lit:      true,
		Seed:     42,
	}
	if _, err := mblctWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mblctWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mblctWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshBalloonCartCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPark := filepath.Join(dir, "park.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ballooncart",
		"-style", "park",
		"-width", "1.3",
		"-depth", "0.8",
		"-height", "2.1",
		"-balloons", "16",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outPark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ballooncart park exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPark ||
		doc.Style != "park" || doc.Balloons != 16 || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 10 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("park cart not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPark)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("GLB materials=%d want %d", len(g.Materials), doc.Submeshes)
	}

	// Plain text run for festival style.
	outFest := filepath.Join(dir, "festival.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ballooncart",
		"-style", "festival",
		"-balloons", "22",
		"-o", outFest,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ballooncart festival exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFest) || !strings.Contains(stdout.String(), "style=festival") || !strings.Contains(stdout.String(), "balloons=22") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBalloonCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ballooncart"},
		{"gen", "mesh", "ballooncart", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-width", "6.0", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-balloons", "0", "-o", outPath},
		{"gen", "mesh", "ballooncart", "-balloons", "100", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
