package meshlo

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

func TestMeshLoggingTruckAllStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "semi", minSubmeshes: 11},
		{name: "grapple", minSubmeshes: 11},
		{name: "forwarder", minSubmeshes: 11},
	}

	for idx, tc := range styles {
		opts := mlgtkOptions{
			Style:  tc.name,
			Width:  2.6,
			Depth:  11.5,
			Height: 3.8,
			Logs:   10,
			Lit:    true,
			Seed:   int64(idx + 1),
		}
		built, rep, err := mlgtkBuild(opts)
		if err != nil {
			t.Fatalf("style %s: mlgtkBuild error: %v", tc.name, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("style %s: expected non-empty mesh, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes < tc.minSubmeshes {
			t.Fatalf("style %s: expected >= %d material submeshes, got %d (%v)", tc.name, tc.minSubmeshes, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-2 {
			t.Fatalf("style %s: expected tires grounded near y=0, got boundsMin[1]=%v", tc.name, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] < opts.Height*0.85 {
			t.Fatalf("style %s: unexpected crown height boundsMax[1]=%v (want >= %.2f)", tc.name, rep.BoundsMax[1], opts.Height*0.85)
		}

		// Validate every vertex, normal, UV, and triangle index across all submeshes.
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: indices not multiple of 3: %d", tc.name, pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite position %v", tc.name, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("style %s part %d vert %d: non-unit normal %v (len=%v)", tc.name, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d vert %d: non-finite UV %v", tc.name, pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, index := range m.Indices {
					if index >= nVerts {
						t.Fatalf("style %s part %d index %d out of bounds (%d >= %d)", tc.name, pi, ii, index, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshLoggingTruckDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mlgtkOptions{
		Style:  "grapple",
		Width:  2.7,
		Depth:  11.0,
		Height: 4.0,
		Logs:   12,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mlgtkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mlgtkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output, got len %d vs %d", len(bytesA), len(bytesB))
	}

	// Higher log count strictly increases triangle count, and 0 logs omits timber submeshes cleanly.
	_, repEmpty, err := mlgtkBuild(mlgtkOptions{
		Style: "semi", Width: 2.6, Depth: 11.5, Height: 3.8, Logs: 0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("empty logs: %v", err)
	}
	_, repMid, err := mlgtkBuild(mlgtkOptions{
		Style: "semi", Width: 2.6, Depth: 11.5, Height: 3.8, Logs: 8, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mid logs: %v", err)
	}
	_, repFull, err := mlgtkBuild(mlgtkOptions{
		Style: "semi", Width: 2.6, Depth: 11.5, Height: 3.8, Logs: 16, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("full logs: %v", err)
	}
	if !(repEmpty.Triangles < repMid.Triangles && repMid.Triangles < repFull.Triangles) {
		t.Fatalf("expected tris to grow with logs: 0=%d, 8=%d, 16=%d", repEmpty.Triangles, repMid.Triangles, repFull.Triangles)
	}
	if repEmpty.Submeshes >= repMid.Submeshes {
		t.Fatalf("expected empty truck to have fewer submeshes (%d) than loaded (%d)", repEmpty.Submeshes, repMid.Submeshes)
	}

	// Lit flag toggles emissive light materials in GLB.
	builtLit, _, err := mlgtkBuild(mlgtkOptions{
		Style: "forwarder", Width: 2.8, Depth: 10.2, Height: 3.9, Logs: 10, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mlgtkBuild(mlgtkOptions{
		Style: "forwarder", Width: 2.8, Depth: 10.2, Height: 3.9, Logs: 10, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("dark build: %v", err)
	}
	litSum := float32(0)
	darkSum := float32(0)
	for _, p := range builtLit.Drawables[0].Parts {
		if strings.HasPrefix(p.Material.Name, "light_") {
			litSum += p.Material.Emissive.X
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if strings.HasPrefix(p.Material.Name, "light_") {
			darkSum += p.Material.Emissive.X
		}
	}
	if litSum <= 0 || darkSum != 0 {
		t.Fatalf("expected lit emissive sum > 0 and dark == 0, got lit=%v dark=%v", litSum, darkSum)
	}
}

func TestMeshLoggingTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSemi := filepath.Join(dir, "semi_logging_truck.glb")

	// JSON run for Pacific-Northwest semi-truck.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "loggingtruck",
		"-style", "semi",
		"-width", "2.6",
		"-depth", "12.0",
		"-height", "3.9",
		"-logs", "12",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outSemi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh loggingtruck semi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlgtkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSemi ||
		doc.Style != "semi" || doc.Logs != 12 || !doc.Lit ||
		doc.Submeshes < 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-2 {
		t.Fatalf("expected grounded boundsMin[1] near 0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outSemi)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 11 {
		t.Fatalf("expected >= 11 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for articulated Scandinavian forwarder.
	outForwarder := filepath.Join(dir, "forwarder.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "loggingtruck",
		"-style", "forwarder",
		"-o", outForwarder,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh loggingtruck forwarder exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outForwarder) ||
		!strings.Contains(stdout.String(), "style=forwarder") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLoggingTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "loggingtruck"},
		{"gen", "mesh", "loggingtruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-depth", "30.0", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-height", "15.0", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-logs", "-1", "-o", outPath},
		{"gen", "mesh", "loggingtruck", "-logs", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
