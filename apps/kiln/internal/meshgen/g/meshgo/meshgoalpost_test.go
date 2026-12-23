package meshgo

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

func TestMeshGoalpostAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style   string
		minMats int
		minH    float64
	}{
		{style: "soccer", minMats: 7, minH: 2.4},
		{style: "football", minMats: 6, minH: 10.0},
		{style: "hockey", minMats: 7, minH: 1.2},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "goalpost",
				"-style", tc.style,
				"-seed", "42",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh goalpost %s failed (exit %d): stdout=%s stderr=%s", tc.style, code, stdout.String(), stderr.String())
			}

			var doc mglpsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style || !doc.Ball {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("expected >=%d-material non-empty mesh, got %+v", tc.minMats, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded goalpost (boundsMin[1] == 0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minH {
				t.Fatalf("expected height >= %.2f for %s, got boundsMax=%v", tc.minH, tc.style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("expected >= %d materials in GLB, got %d", tc.minMats, len(g.Materials))
			}
		})
	}
}

func TestMeshGoalpostBallToggleAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	// Verify -ball=false reduces triangle count and forward Z extent across all styles while staying grounded.
	for _, style := range []string{"soccer", "football", "hockey"} {
		_, repWithBall, err := mglpsBuildGoalpost(mglpsOptions{Style: style, Ball: true, Seed: 7})
		if err != nil {
			t.Fatalf("build %s with ball: %v", style, err)
		}
		_, repNoBall, err := mglpsBuildGoalpost(mglpsOptions{Style: style, Ball: false, Seed: 7})
		if err != nil {
			t.Fatalf("build %s without ball: %v", style, err)
		}
		if math.Abs(repNoBall.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s without ball not grounded: boundsMin=%v", style, repNoBall.BoundsMin)
		}
		if repNoBall.Triangles >= repWithBall.Triangles {
			t.Fatalf("%s expected fewer triangles without ball: noBall=%d withBall=%d", style, repNoBall.Triangles, repWithBall.Triangles)
		}
		if repNoBall.BoundsMax[2] >= repWithBall.BoundsMax[2]-0.1 {
			t.Fatalf("%s expected smaller forward Z without ball: noBall=%.3f withBall=%.3f", style, repNoBall.BoundsMax[2], repWithBall.BoundsMax[2])
		}
	}

	// Verify custom dimensions scale geometry bounds properly and plain-text stdout works.
	_, repSmall, err := mglpsBuildGoalpost(mglpsOptions{Style: "soccer", Width: 3.0, Depth: 1.2, Height: 1.6, Ball: false, Seed: 3})
	if err != nil {
		t.Fatalf("build small soccer: %v", err)
	}
	_, repLarge, err := mglpsBuildGoalpost(mglpsOptions{Style: "soccer", Width: 9.0, Depth: 3.2, Height: 3.0, Ball: false, Seed: 3})
	if err != nil {
		t.Fatalf("build large soccer: %v", err)
	}
	if !(repSmall.BoundsMax[0]-repSmall.BoundsMin[0] < repLarge.BoundsMax[0]-repLarge.BoundsMin[0]) {
		t.Fatalf("expected larger width for larger soccer goal")
	}
	if !(repSmall.BoundsMax[1] < repLarge.BoundsMax[1]) {
		t.Fatalf("expected larger height for larger soccer goal")
	}
	if !(repSmall.BoundsMax[2]-repSmall.BoundsMin[2] < repLarge.BoundsMax[2]-repLarge.BoundsMin[2]) {
		t.Fatalf("expected larger depth for larger soccer goal")
	}

	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "goalpost",
		"-style", "hockey",
		"-width", "2.10",
		"-depth", "1.30",
		"-height", "1.40",
		"-ball=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) ||
		!strings.Contains(outStr, "style=hockey") ||
		!strings.Contains(outStr, "ball=false") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshGoalpostDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "goalpost", "-style", "football", "-seed", "99", "-o", outA}
	argsB := []string{"gen", "mesh", "goalpost", "-style", "football", "-seed", "99", "-o", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Validate positions, unit normals, UVs, and index bounds across all styles.
	for _, style := range []string{"soccer", "football", "hockey"} {
		built, _, err := mglpsBuildGoalpost(mglpsOptions{Style: style, Ball: true, Seed: 5})
		if err != nil {
			t.Fatalf("build %s: %v", style, err)
		}
		if len(built.Drawables) != 1 {
			t.Fatalf("%s: expected 1 drawable, got %d", style, len(built.Drawables))
		}
		for pi, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %d: mismatched attribute lengths pos=%d norm=%d uv=%d", style, pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %d: invalid index count %d", style, pi, len(p.Mesh.Indices))
			}
			for vi, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %d vert %d non-finite position: %+v", style, pi, vi, pos)
				}
			}
			for vi, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %d vert %d non-unit normal %+v (len=%v)", style, pi, vi, nrm, l)
				}
			}
			for vi, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %d vert %d non-finite uv: %+v", style, pi, vi, uv)
				}
			}
			for ii, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %d index %d out of range (%d >= %d)", style, pi, ii, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshGoalpostUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	badCases := [][]string{
		{"gen", "mesh", "goalpost"},
		{"gen", "mesh", "goalpost", "extra.glb", "-o", outPath},
		{"gen", "mesh", "goalpost", "-style", "lacrosse", "-o", outPath},
		{"gen", "mesh", "goalpost", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "goalpost", "-width", "20.0", "-o", outPath},
		{"gen", "mesh", "goalpost", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "goalpost", "-depth", "10.0", "-o", outPath},
		{"gen", "mesh", "goalpost", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "goalpost", "-height", "25.0", "-o", outPath},
		{"gen", "mesh", "goalpost", "-width", "NaN", "-o", outPath},
	}

	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", args, ExitUsage, code, stdout.String(), stderr.String())
		}
	}
}
