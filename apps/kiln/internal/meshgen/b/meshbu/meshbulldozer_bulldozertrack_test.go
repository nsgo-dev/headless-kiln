package meshbu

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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBulldozerTrackAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	wantMats := []string{
		"body_paint",
		"blade_steel",
		"track_gunmetal",
		"chrome_hydraulic",
		"rops_frame",
		"cab_glass",
		"light_flood",
		"beacon_amber",
	}

	styles := []struct {
		name    string
		minTris int
	}{
		{name: "mining", minTris: 2500},
		{name: "forestry", minTris: 2500},
		{name: "armored", minTris: 2500},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mbldzCommand}, []string{
				"gen", "mesh", "bulldozer",
				"-style", tc.name,
				"-lift", "0.3",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bulldozer %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbldzResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 || math.Abs(doc.Lift-0.3) > 1e-6 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Triangles < tc.minTris || doc.Vertices == 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d uvs=%t tans=%t",
					tc.name, doc.Vertices, doc.Triangles, doc.HasUVs, doc.HasTangents)
			}
			if !slices.Equal(doc.Materials, wantMats) {
				t.Fatalf("%s materials = %v, want %v", tc.name, doc.Materials, wantMats)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: bounds=%+v", tc.name, doc.Bounds)
			}
			if doc.Width < 3.0 || doc.Depth < 5.0 || doc.Height < 2.8 {
				t.Fatalf("%s dimensions unexpectedly small: %.3fx%.3fx%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != len(wantMats) {
				t.Fatalf("%s glTF material count %d != %d", tc.name, len(g.Materials), len(wantMats))
			}

			built, _, err := mbldzBuildScene(mbldzOptions{
				Style: tc.name,
				Lift:  0.3,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbldzBuildScene %s: %v", tc.name, err)
			}
			mbldzAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mbldzAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) || len(part.Mesh.Tangents) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch (pos=%d nrm=%d uv=%d tan=%d)",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs), len(part.Mesh.Tangents))
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}

func TestMeshBulldozerTrackLiftLitAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Lift variation: lift=0.0 vs lift=1.0 should alter blade & ripper positions and GLB bytes.
	outLow := filepath.Join(dir, "lift_low.glb")
	outHigh := filepath.Join(dir, "lift_high.glb")
	for _, tc := range []struct {
		out  string
		lift string
	}{
		{outLow, "0.0"},
		{outHigh, "1.0"},
	} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbldzCommand}, []string{
			"gen", "mesh", "bulldozer",
			"-style", "mining",
			"-lift", tc.lift,
			"-seed", "7",
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("lift=%s failed: %d stderr=%s", tc.lift, code, stderr.String())
		}
	}
	rawLow, err := os.ReadFile(outLow)
	if err != nil {
		t.Fatalf("read low glb: %v", err)
	}
	rawHigh, err := os.ReadFile(outHigh)
	if err != nil {
		t.Fatalf("read high glb: %v", err)
	}
	if bytes.Equal(rawLow, rawHigh) {
		t.Fatalf("expected -lift=0.0 and -lift=1.0 to produce different geometry")
	}

	// Verify both lift extremes stay grounded and valid.
	builtLow, repLow, err := mbldzBuildScene(mbldzOptions{Style: "mining", Lift: 0.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build low: %v", err)
	}
	builtHigh, repHigh, err := mbldzBuildScene(mbldzOptions{Style: "mining", Lift: 1.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build high: %v", err)
	}
	mbldzAssertBuiltValid(t, "mining-lift-0", builtLow)
	mbldzAssertBuiltValid(t, "mining-lift-1", builtHigh)
	if math.Abs(repLow.Bounds.Min[1]) > 1e-4 || math.Abs(repHigh.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds for lift 0 and 1, got %+v and %+v", repLow.Bounds, repHigh.Bounds)
	}

	// Lit variation: -lit=true has emissive floodlights & beacon; -lit=false has zero emissive.
	builtLit, _, err := mbldzBuildScene(mbldzOptions{Style: "armored", Lift: 0.25, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mbldzBuildScene(mbldzOptions{Style: "armored", Lift: 0.25, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	litHasEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.5 || p.Material.Emissive.Y > 0.5 {
			litHasEmissive = true
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected -lit=true to set emissive floodlight/beacon materials")
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected -lit=false to have zero emissive on %s, got %+v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Explicit width/depth/height overrides + plain text stdout.
	outCustom := filepath.Join(dir, "custom_forestry.glb")
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mbldzCommand}, []string{
		"gen", "mesh", "bulldozer",
		"-style", "forestry",
		"-width", "4.0",
		"-depth", "7.0",
		"-height", "3.5",
		"-lit=false",
		"-o", outCustom,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom forestry exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outCustom) || !strings.Contains(outText, "style=forestry") || !strings.Contains(outText, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	builtCustom, repCustom, err := mbldzBuildScene(mbldzOptions{
		Style:  "forestry",
		Width:  4.0,
		Depth:  7.0,
		Height: 3.5,
		Lift:   0.25,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("build custom forestry: %v", err)
	}
	mbldzAssertBuiltValid(t, "forestry-custom", builtCustom)
	if math.Abs(repCustom.Width-4.0) > 1e-3 || math.Abs(repCustom.Depth-7.0) > 1e-3 || math.Abs(repCustom.Height-3.5) > 1e-3 {
		t.Fatalf("expected 4.0x7.0x3.5, got %.4fx%.4fx%.4f", repCustom.Width, repCustom.Depth, repCustom.Height)
	}
	if math.Abs(repCustom.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("custom forestry not grounded: %+v", repCustom.Bounds)
	}
}

func TestMeshBulldozerTrackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "456"},
	} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbldzCommand}, []string{
			"gen", "mesh", "bulldozer",
			"-style", "mining",
			"-lift", "0.4",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-for-byte identical GLBs for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLBs for different seeds")
	}
}

func TestMeshBulldozerTrackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "bulldozer"},
		{"gen", "mesh", "bulldozer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-width", "40", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-height", "25", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-lift", "-0.1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-lift", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbldzCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
