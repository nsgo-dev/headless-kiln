package meshfl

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

func TestMeshFlowerStallAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name        string
		wantBuckets bool
		wantPots    bool
	}{
		{name: "cart", wantBuckets: true, wantPots: false},
		{name: "stand", wantBuckets: false, wantPots: true},
		{name: "booth", wantBuckets: true, wantPots: true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "flowerstall",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh flowerstall %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mflsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Canopy || !doc.Flowers || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 8 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if tc.wantBuckets && doc.Buckets == 0 {
				t.Fatalf("%s expected buckets > 0", tc.name)
			}
			if tc.wantPots && doc.Pots == 0 {
				t.Fatalf("%s expected pots > 0", tc.name)
			}
			if doc.Bouquets == 0 {
				t.Fatalf("%s expected bouquets > 0", tc.name)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			// Verify mesh geometry validity directly via builder.
			built, _, err := mflsBuild(mflsOptions{
				Style:   tc.name,
				Canopy:  true,
				Flowers: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mflsBuild %s: %v", tc.name, err)
			}
			mflsAssertBuiltValid(t, tc.name, built)
		})
	}
}

func TestMeshFlowerStallFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare full cart vs no canopy and no flowers.
	_, fullRep, err := mflsBuild(mflsOptions{Style: "cart", Canopy: true, Flowers: true, Seed: 1})
	if err != nil {
		t.Fatalf("full cart build: %v", err)
	}
	_, noCanopyRep, err := mflsBuild(mflsOptions{Style: "cart", Canopy: false, Flowers: true, Seed: 1})
	if err != nil {
		t.Fatalf("no-canopy cart build: %v", err)
	}
	if noCanopyRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected no-canopy tris (%d) < full tris (%d)", noCanopyRep.Triangles, fullRep.Triangles)
	}
	if noCanopyRep.BoundsMax[1] >= fullRep.BoundsMax[1] {
		t.Fatalf("expected no-canopy height (%.3f) < full height (%.3f)", noCanopyRep.BoundsMax[1], fullRep.BoundsMax[1])
	}

	_, bareRep, err := mflsBuild(mflsOptions{Style: "booth", Canopy: false, Flowers: false, Seed: 1})
	if err != nil {
		t.Fatalf("bare booth build: %v", err)
	}
	if bareRep.Buckets != 0 || bareRep.Pots != 0 || bareRep.Bouquets != 0 {
		t.Fatalf("expected zero floral props when -flowers=false, got %+v", bareRep)
	}

	// Verify non-uniform width/depth/height scaling preserves grounding and unit normals.
	defW, defD, defH := mflsDefaultDims("stand")
	builtScaled, scaledRep, err := mflsBuild(mflsOptions{
		Style:   "stand",
		Width:   defW * 1.5,
		Depth:   defD * 1.2,
		Height:  defH * 1.4,
		Canopy:  true,
		Flowers: true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("scaled stand build: %v", err)
	}
	_, unitRep, err := mflsBuild(mflsOptions{
		Style:   "stand",
		Canopy:  true,
		Flowers: true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("unit stand build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled stand not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*1.4) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", unitRep.BoundsMax[1]*1.4, scaledRep.BoundsMax[1])
	}
	mflsAssertBuiltValid(t, "scaled_stand", builtScaled)

	// Verify plain stdout output via CLI.
	outPath := filepath.Join(dir, "plain_booth.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "flowerstall",
		"-style", "booth",
		"-canopy=false",
		"-flowers=false",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain booth run failed (%d): %s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=booth") ||
		!strings.Contains(outText, "canopy=false") || !strings.Contains(outText, "flowers=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshFlowerStallDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "flowerstall",
			"-style", "booth",
			"-width", "2.8",
			"-depth", "1.6",
			"-height", "2.6",
			"-seed", "99",
			"-o", out,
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
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshFlowerStallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "flowerstall"},
		{"gen", "mesh", "flowerstall", "extra.glb", "-o", outPath},
		{"gen", "mesh", "flowerstall", "-style", "greenhouse", "-o", outPath},
		{"gen", "mesh", "flowerstall", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "flowerstall", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "flowerstall", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func mflsAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, part.Material.Name)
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
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
		}
	}
}
