package mesho

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshOlivePressAllStylesAndValidity(t *testing.T) {
	styles := []string{
		molprStyleRoman,
		molprStyleMillstone,
		molprStyleCourtyard,
	}

	for _, style := range styles {
		for _, press := range []float64{0.0, 0.5, 1.0} {
			opts := molprOptions{
				Style:  style,
				Width:  molprDefaultWidth,
				Depth:  molprDefaultDepth,
				Height: molprDefaultHeight,
				Press:  press,
				Jars:   3,
				Seed:   42,
			}
			built, rep, err := molprBuildScene(opts)
			if err != nil {
				t.Fatalf("style=%s press=%.1f: build error: %v", style, press, err)
			}
			if rep.Style != style || rep.Jars != 3 || math.Abs(rep.Press-press) > 1e-9 {
				t.Fatalf("style=%s press=%.1f: unexpected report metadata: %+v", style, press, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 6 {
				t.Fatalf("style=%s press=%.1f: expected 6 PBR submeshes, got verts=%d tris=%d submeshes=%d",
					style, press, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style=%s press=%.1f: not grounded at Y=0: boundsMin=%v", style, press, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("style=%s press=%.1f: degenerate bounds: min=%v max=%v", style, press, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style=%s: mismatched mesh arrays pos=%d norm=%d uv=%d",
							style, len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style=%s: invalid index count %d", style, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style=%s: non-finite vertex position %v", style, pos)
						}
					}
					for _, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style=%s: non-unit normal %v (len=%f)", style, nrm, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style=%s: non-finite UV %v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style=%s: out-of-range index %d >= %d", style, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshOlivePressVariations(t *testing.T) {
	// Verify -jars changes triangle count and submesh presence.
	_, rep0, err := molprBuildScene(molprOptions{
		Style: molprStyleRoman, Width: 2.6, Depth: 1.6, Height: 2.2, Press: 0.5, Jars: 0, Seed: 7,
	})
	if err != nil {
		t.Fatalf("jars=0: %v", err)
	}
	_, rep5, err := molprBuildScene(molprOptions{
		Style: molprStyleRoman, Width: 2.6, Depth: 1.6, Height: 2.2, Press: 0.5, Jars: 5, Seed: 7,
	})
	if err != nil {
		t.Fatalf("jars=5: %v", err)
	}
	if rep5.Triangles <= rep0.Triangles {
		t.Fatalf("expected jars=5 (%d tris) > jars=0 (%d tris)", rep5.Triangles, rep0.Triangles)
	}
	if rep0.Submeshes != 5 || rep5.Submeshes != 6 {
		t.Fatalf("expected 5 submeshes without jars and 6 with jars, got %d and %d", rep0.Submeshes, rep5.Submeshes)
	}

	// Verify -press modifies geometry (compression / screw descent / sweep rotation).
	for _, style := range []string{molprStyleRoman, molprStyleMillstone, molprStyleCourtyard} {
		builtLow, _, err := molprBuildScene(molprOptions{
			Style: style, Width: 2.6, Depth: 1.6, Height: 2.2, Press: 0.0, Jars: 2, Seed: 11,
		})
		if err != nil {
			t.Fatalf("style=%s press=0: %v", style, err)
		}
		builtHigh, _, err := molprBuildScene(molprOptions{
			Style: style, Width: 2.6, Depth: 1.6, Height: 2.2, Press: 1.0, Jars: 2, Seed: 11,
		})
		if err != nil {
			t.Fatalf("style=%s press=1: %v", style, err)
		}
		if molprScenePositionsEqual(builtLow.Drawables[0].Parts, builtHigh.Drawables[0].Parts) {
			t.Fatalf("style=%s: expected -press=0.0 and -press=1.0 to produce distinct geometry", style)
		}
	}

	// Verify larger -width/-height expand bounding box while staying grounded.
	_, repSmall, err := molprBuildScene(molprOptions{
		Style: molprStyleCourtyard, Width: 2.0, Depth: 1.4, Height: 2.0, Press: 0.5, Jars: 2, Seed: 1,
	})
	if err != nil {
		t.Fatalf("small courtyard: %v", err)
	}
	_, repLarge, err := molprBuildScene(molprOptions{
		Style: molprStyleCourtyard, Width: 4.0, Depth: 2.8, Height: 3.6, Press: 0.5, Jars: 2, Seed: 1,
	})
	if err != nil {
		t.Fatalf("large courtyard: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger width to expand X bounds")
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected larger height to expand Y bounds")
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("large courtyard not grounded: %v", repLarge.BoundsMin)
	}
}

func molprScenePositionsEqual(a, b []scenemodel.Part) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		pa, pb := a[i].Mesh.Positions, b[i].Mesh.Positions
		if len(pa) != len(pb) {
			return false
		}
		for j := range pa {
			if math.Abs(float64(pa[j].X-pb[j].X)) > 1e-5 ||
				math.Abs(float64(pa[j].Y-pb[j].Y)) > 1e-5 ||
				math.Abs(float64(pa[j].Z-pb[j].Z)) > 1e-5 {
				return false
			}
		}
	}
	return true
}

func TestMeshOlivePressDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := molprOptions{
		Style:  molprStyleMillstone,
		Width:  2.8,
		Depth:  2.6,
		Height: 2.1,
		Press:  0.65,
		Jars:   4,
		Seed:   99,
	}
	if _, err := molprWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := molprWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical options")
	}
}

func TestMeshOlivePressCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCourtyard := filepath.Join(dir, "courtyard.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "olivepress",
		"-style", "courtyard",
		"-width", "2.4",
		"-depth", "1.8",
		"-height", "2.5",
		"-press", "0.75",
		"-jars", "3",
		"-seed", "7",
		"-json",
		"-o", outCourtyard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh olivepress courtyard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc molprResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCourtyard ||
		doc.Style != "courtyard" || doc.Jars != 3 || math.Abs(doc.Press-0.75) > 1e-6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("olivepress not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCourtyard)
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

	// Plain text run for roman style.
	outRoman := filepath.Join(dir, "roman.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "olivepress",
		"-style", "roman",
		"-jars", "2",
		"-o", outRoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh olivepress roman exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRoman) || !strings.Contains(stdout.String(), "style=roman") || !strings.Contains(stdout.String(), "jars=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshOlivePressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "olivepress"},
		{"gen", "mesh", "olivepress", "extra.glb", "-o", outPath},
		{"gen", "mesh", "olivepress", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "olivepress", "-width", "0", "-o", outPath},
		{"gen", "mesh", "olivepress", "-width", "25", "-o", outPath},
		{"gen", "mesh", "olivepress", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "olivepress", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "olivepress", "-press", "-0.1", "-o", outPath},
		{"gen", "mesh", "olivepress", "-press", "1.5", "-o", outPath},
		{"gen", "mesh", "olivepress", "-jars", "-1", "-o", outPath},
		{"gen", "mesh", "olivepress", "-jars", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
