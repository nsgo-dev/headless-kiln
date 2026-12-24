package meshar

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

func TestMeshArcadeCabStylesAndMeshValidity(t *testing.T) {
	styles := []string{"upright", "candy", "racer"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := marbOptions{
				Style:   style,
				Players: 2,
				Stool:   true,
				Seed:    42,
			}
			built, rep, err := marbBuildScene(opts)
			if err != nil {
				t.Fatalf("marbBuildScene(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected mesh counts for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s degenerate Y bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable/part count", style)
			}

			hasMarquee := false
			hasScreen := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "marquee_glow" {
					hasMarquee = true
				}
				if part.Material.Name == "crt_screen" {
					hasScreen = true
				}
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				for vi, pos := range m.Positions {
					if !marbIsFinite(float64(pos.X)) || !marbIsFinite(float64(pos.Y)) || !marbIsFinite(float64(pos.Z)) {
						t.Fatalf("%s part %d vert %d non-finite position %v", style, pi, vi, pos)
					}
					n := m.Normals[vi]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !marbIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("%s part %d vert %d non-unit normal %v (len=%v)", style, pi, vi, n, nl)
					}
					uv := m.UVs[vi]
					if !marbIsFinite(float64(uv.X)) || !marbIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d non-finite UV %v", style, pi, vi, uv)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", style, pi, ii, idx, len(m.Positions))
					}
				}
			}
			if !hasMarquee || !hasScreen {
				t.Fatalf("%s missing emissive materials: marquee=%v screen=%v (mats=%v)", style, hasMarquee, hasScreen, rep.Materials)
			}
		})
	}
}

func TestMeshArcadeCabFlagsAndDimensions(t *testing.T) {
	// Candy stool toggle adds triangles and extends Z footprint.
	_, repNoStool, err := marbBuildScene(marbOptions{Style: "candy", Players: 2, Stool: false, Seed: 5})
	if err != nil {
		t.Fatalf("candy no-stool: %v", err)
	}
	_, repWithStool, err := marbBuildScene(marbOptions{Style: "candy", Players: 2, Stool: true, Seed: 5})
	if err != nil {
		t.Fatalf("candy with-stool: %v", err)
	}
	if repWithStool.Triangles <= repNoStool.Triangles {
		t.Fatalf("expected -stool=true to add triangles: noStool=%d withStool=%d", repNoStool.Triangles, repWithStool.Triangles)
	}
	if !repWithStool.Stool || repNoStool.Stool {
		t.Fatalf("unexpected stool report flags: noStool=%v withStool=%v", repNoStool.Stool, repWithStool.Stool)
	}
	spanZNo := repNoStool.BoundsMax[2] - repNoStool.BoundsMin[2]
	spanZYes := repWithStool.BoundsMax[2] - repWithStool.BoundsMin[2]
	if spanZYes <= spanZNo+0.15 {
		t.Fatalf("expected stool to extend Z span: noStool=%.3f withStool=%.3f", spanZNo, spanZYes)
	}

	// Racer 1P vs 2P (single-seat vs twin-seat pod).
	_, repRacer1, err := marbBuildScene(marbOptions{Style: "racer", Players: 1, Seed: 9})
	if err != nil {
		t.Fatalf("racer 1P: %v", err)
	}
	_, repRacer2, err := marbBuildScene(marbOptions{Style: "racer", Players: 2, Seed: 9})
	if err != nil {
		t.Fatalf("racer 2P: %v", err)
	}
	if repRacer2.Triangles <= repRacer1.Triangles {
		t.Fatalf("expected 2P racer to have more triangles than 1P: 1P=%d 2P=%d", repRacer1.Triangles, repRacer2.Triangles)
	}
	spanX1 := repRacer1.BoundsMax[0] - repRacer1.BoundsMin[0]
	spanX2 := repRacer2.BoundsMax[0] - repRacer2.BoundsMin[0]
	if spanX2 <= spanX1+0.40 {
		t.Fatalf("expected twin-seat racer to be wider than single-seat: 1P=%.3f 2P=%.3f", spanX1, spanX2)
	}

	// Custom dimensions on upright cabinet.
	_, repCustom, err := marbBuildScene(marbOptions{
		Style:   "upright",
		Width:   0.92,
		Depth:   1.05,
		Height:  2.10,
		Players: 2,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("upright custom dims: %v", err)
	}
	gotH := repCustom.BoundsMax[1] - repCustom.BoundsMin[1]
	if math.Abs(gotH-2.10) > 0.05 {
		t.Fatalf("custom upright height expected ~2.10, got %.3f", gotH)
	}
	gotW := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	if math.Abs(gotW-0.92) > 0.05 {
		t.Fatalf("custom upright width expected ~0.92, got %.3f", gotW)
	}
}

func TestMeshArcadeCabDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := marbOptions{
		Style:   "candy",
		Width:   0.78,
		Depth:   0.92,
		Height:  1.48,
		Players: 2,
		Stool:   true,
		Seed:    77,
	}
	if _, err := marbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := marbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshArcadeCabCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRacer := filepath.Join(dir, "racer.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "arcade",
		"-style", "racer-pod",
		"-players", "2",
		"-seed", "19",
		"-json",
		"-o", outRacer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arcade racer-pod exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRacer ||
		doc.Style != "racer" || doc.Players != 2 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRacer)
	if err != nil {
		t.Fatalf("read racer glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for upright cabinet.
	outUpright := filepath.Join(dir, "upright.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "arcade",
		"-style", "classic-upright",
		"-players", "2",
		"-o", outUpright,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arcade classic-upright exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outUpright) || !strings.Contains(stdout.String(), "style=classic-upright") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshArcadeCabCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "arcade", "-style", "classic-upright"},
		{"gen", "mesh", "arcade", "-style", "classic-upright", "extra.glb", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "bogus", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "astro-candy", "-lit=false", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "candy", "-stool=false", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "racer-pod", "-width", "0.10", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "racer-pod", "-depth", "5.00", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "racer-pod", "-height", "0.20", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "racer-pod", "-players", "4", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
