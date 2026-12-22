package meshha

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

func TestMeshHandTruckAllStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "classic", minSubmeshes: 7},
		{name: "appliance", minSubmeshes: 9},
		{name: "convertible", minSubmeshes: 8},
	}

	for idx, tc := range styles {
		for _, cargo := range []int{0, 2} {
			opts := mhndtOptions{
				Style:  tc.name,
				Width:  0.52,
				Depth:  0.48,
				Height: 1.28,
				Tilt:   12.0,
				Cargo:  cargo,
				Seed:   int64(idx + 1),
			}
			built, rep, err := mhndtBuild(opts)
			if err != nil {
				t.Fatalf("style %s cargo=%d: mhndtBuild error: %v", tc.name, cargo, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s cargo=%d: expected non-empty mesh, got verts=%d tris=%d", tc.name, cargo, rep.Vertices, rep.Triangles)
			}
			wantSubs := tc.minSubmeshes
			if cargo > 0 {
				wantSubs += 3
			}
			if rep.Submeshes < wantSubs {
				t.Fatalf("style %s cargo=%d: expected >= %d material submeshes, got %d (%v)", tc.name, cargo, wantSubs, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("style %s cargo=%d: expected grounded near y=0, got boundsMin[1]=%v", tc.name, cargo, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.80 {
				t.Fatalf("style %s cargo=%d: unexpected height boundsMax[1]=%v (want >= %.2f)", tc.name, cargo, rep.BoundsMax[1], opts.Height*0.80)
			}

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
}

func TestMeshHandTruckDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mhndtOptions{
		Style:    "appliance",
		Material: "industrial-blue",
		Width:    0.58,
		Depth:    0.52,
		Height:   1.42,
		Tilt:     18.0,
		Cargo:    3,
		Seed:     42,
	}
	if _, err := mhndtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhndtWriteGLB(outB, opts); err != nil {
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

	// Higher cargo box count strictly increases triangle count and adds cargo materials.
	_, repEmpty, err := mhndtBuild(mhndtOptions{
		Style: "classic", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 12.0, Cargo: 0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("empty cargo: %v", err)
	}
	_, repMid, err := mhndtBuild(mhndtOptions{
		Style: "classic", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 12.0, Cargo: 2, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mid cargo: %v", err)
	}
	_, repFull, err := mhndtBuild(mhndtOptions{
		Style: "classic", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 12.0, Cargo: 4, Seed: 1,
	})
	if err != nil {
		t.Fatalf("full cargo: %v", err)
	}
	if !(repEmpty.Triangles < repMid.Triangles && repMid.Triangles < repFull.Triangles) {
		t.Fatalf("expected tris to grow with cargo: 0=%d, 2=%d, 4=%d", repEmpty.Triangles, repMid.Triangles, repFull.Triangles)
	}
	if repEmpty.Submeshes >= repMid.Submeshes {
		t.Fatalf("expected empty hand truck to have fewer submeshes (%d) than loaded (%d)", repEmpty.Submeshes, repMid.Submeshes)
	}

	// Tilting backward lowers crown height and extends rear Z while staying grounded.
	_, repUpright, err := mhndtBuild(mhndtOptions{
		Style: "classic", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 0.0, Cargo: 0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("upright build: %v", err)
	}
	_, repTilted, err := mhndtBuild(mhndtOptions{
		Style: "classic", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 30.0, Cargo: 0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("tilted build: %v", err)
	}
	if repTilted.BoundsMax[1] >= repUpright.BoundsMax[1] {
		t.Fatalf("expected tilted crown height (%v) < upright (%v)", repTilted.BoundsMax[1], repUpright.BoundsMax[1])
	}
	if repTilted.BoundsMin[2] >= repUpright.BoundsMin[2] {
		t.Fatalf("expected tilted rear Z (%v) < upright (%v)", repTilted.BoundsMin[2], repUpright.BoundsMin[2])
	}

	// Material presets alter frame_paint metallic/color properties.
	builtRed, _, err := mhndtBuild(mhndtOptions{
		Style: "classic", Material: "steel-red", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 10.0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("red build: %v", err)
	}
	builtAlum, _, err := mhndtBuild(mhndtOptions{
		Style: "classic", Material: "brushed-aluminum", Width: 0.52, Depth: 0.48, Height: 1.28, Tilt: 10.0, Seed: 1,
	})
	if err != nil {
		t.Fatalf("aluminum build: %v", err)
	}
	var redMetal, alumMetal float32
	for _, p := range builtRed.Drawables[0].Parts {
		if p.Material.Name == "frame_paint" {
			redMetal = p.Material.Metallic
		}
	}
	for _, p := range builtAlum.Drawables[0].Parts {
		if p.Material.Name == "frame_paint" {
			alumMetal = p.Material.Metallic
		}
	}
	if alumMetal <= redMetal {
		t.Fatalf("expected brushed-aluminum metallic (%v) > steel-red metallic (%v)", alumMetal, redMetal)
	}
}

func TestMeshHandTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassic := filepath.Join(dir, "classic_hand_truck.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "handtruck",
		"-style", "classic",
		"-material", "safety-yellow",
		"-width", "0.55",
		"-depth", "0.50",
		"-height", "1.32",
		"-tilt", "15",
		"-cargo", "2",
		"-seed", "7",
		"-json",
		"-out", outClassic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhandtruck classic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhndtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassic ||
		doc.Style != "classic" || doc.Material != "safety-yellow" || doc.Cargo != 2 ||
		doc.Submeshes < 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded boundsMin[1] near 0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outClassic)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 10 {
		t.Fatalf("expected >= 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for convertible aluminum 2-in-1 hand truck.
	outConv := filepath.Join(dir, "convertible.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "handtruck",
		"-style", "convertible",
		"-out", outConv,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhandtruck convertible exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outConv) ||
		!strings.Contains(stdout.String(), "style=convertible") ||
		!strings.Contains(stdout.String(), "material=brushed-aluminum") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHandTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "handtruck"},
		{"gen", "mesh", "handtruck", "extra.glb", "-out", outPath},
		{"gen", "mesh", "handtruck", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "handtruck", "-material", "wood", "-out", outPath},
		{"gen", "mesh", "handtruck", "-width", "0.1", "-out", outPath},
		{"gen", "mesh", "handtruck", "-width", "2.0", "-out", outPath},
		{"gen", "mesh", "handtruck", "-depth", "0.1", "-out", outPath},
		{"gen", "mesh", "handtruck", "-depth", "2.0", "-out", outPath},
		{"gen", "mesh", "handtruck", "-height", "0.4", "-out", outPath},
		{"gen", "mesh", "handtruck", "-height", "3.0", "-out", outPath},
		{"gen", "mesh", "handtruck", "-tilt", "-5", "-out", outPath},
		{"gen", "mesh", "handtruck", "-tilt", "60", "-out", outPath},
		{"gen", "mesh", "handtruck", "-cargo", "-1", "-out", outPath},
		{"gen", "mesh", "handtruck", "-cargo", "6", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
