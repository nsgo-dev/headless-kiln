package meshto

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

func mttmContainsMat(mats []string, want string) bool {
	for _, m := range mats {
		if m == want {
			return true
		}
	}
	return false
}

func TestMeshTotemAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style    string
		wantMats []string
	}{
		{
			style:    "cedar",
			wantMats: []string{"totem_cedar", "totem_crimson", "totem_turquoise", "totem_charcoal", "totem_stone", "totem_bone"},
		},
		{
			style:    "shaman",
			wantMats: []string{"totem_darkwood", "totem_bone", "totem_rope", "totem_stone", "totem_glow"},
		},
		{
			style:    "stone",
			wantMats: []string{"totem_stone", "totem_moss", "totem_gold", "totem_glow", "totem_bone"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			built, rep, err := mttmBuild(mttmOptions{
				Style:  tc.style,
				Width:  0.80,
				Depth:  0.80,
				Height: 4.20,
				Tiers:  3,
				Wings:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mttmBuild(%s): %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", tc.style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", tc.style, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-4.20) > 1e-4 {
				t.Fatalf("%s height mismatch: got %.4f, want 4.20", tc.style, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !mttmContainsMat(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.style, wantMat, rep.Materials)
				}
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s drawable parts mismatch", tc.style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s invalid mesh counts: pos=%d idx=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %s attribute length mismatch", tc.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %s non-finite position at %d: %v", tc.style, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || l < 0.9 || l > 1.1 {
						t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.style, part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %s non-finite uv at %d: %v", tc.style, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s out-of-range index at %d: %d >= %d", tc.style, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshTotemDimensionsTiersAndWings(t *testing.T) {
	_, repBase, err := mttmBuild(mttmOptions{Style: "cedar", Width: 0.8, Depth: 0.8, Height: 4.0, Tiers: 3, Wings: true, Seed: 1})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, repNoWings, err := mttmBuild(mttmOptions{Style: "cedar", Width: 0.8, Depth: 0.8, Height: 4.0, Tiers: 3, Wings: false, Seed: 1})
	if err != nil {
		t.Fatalf("no-wings build: %v", err)
	}
	if repNoWings.Triangles >= repBase.Triangles {
		t.Fatalf("expected fewer triangles without wings: base=%d noWings=%d", repBase.Triangles, repNoWings.Triangles)
	}
	spanBase := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	spanNoWings := repNoWings.BoundsMax[0] - repNoWings.BoundsMin[0]
	if spanNoWings >= spanBase {
		t.Fatalf("expected narrower X span without wings: base=%.3f noWings=%.3f", spanBase, spanNoWings)
	}

	_, repMoreTiers, err := mttmBuild(mttmOptions{Style: "shaman", Width: 0.8, Depth: 0.8, Height: 5.5, Tiers: 5, Wings: true, Seed: 1})
	if err != nil {
		t.Fatalf("more-tiers build: %v", err)
	}
	_, repLessTiers, err := mttmBuild(mttmOptions{Style: "shaman", Width: 0.8, Depth: 0.8, Height: 5.5, Tiers: 2, Wings: true, Seed: 1})
	if err != nil {
		t.Fatalf("less-tiers build: %v", err)
	}
	if repMoreTiers.Triangles <= repLessTiers.Triangles {
		t.Fatalf("expected more triangles with 5 tiers than 2: 5=%d 2=%d", repMoreTiers.Triangles, repLessTiers.Triangles)
	}
	if math.Abs(repMoreTiers.BoundsMax[1]-5.5) > 1e-4 {
		t.Fatalf("expected height 5.5, got %.4f", repMoreTiers.BoundsMax[1])
	}

	_, repWide, err := mttmBuild(mttmOptions{Style: "stone", Width: 1.6, Depth: 1.2, Height: 3.0, Tiers: 3, Wings: false, Seed: 3})
	if err != nil {
		t.Fatalf("wide stone build: %v", err)
	}
	if math.Abs(repWide.BoundsMin[1]) > 1e-5 || math.Abs(repWide.BoundsMax[1]-3.0) > 1e-4 {
		t.Fatalf("unexpected stone bounds Y: min=%.5f max=%.5f", repWide.BoundsMin[1], repWide.BoundsMax[1])
	}
}

func TestMeshTotemDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "totem",
			"-style", "cedar",
			"-width", "0.9",
			"-depth", "0.9",
			"-height", "4.5",
			"-tiers", "4",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh totem exit %d: stderr=%s", code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return data
	}

	dataA := run(outA, "77")
	dataB := run(outB, "77")
	dataC := run(outC, "999")

	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(dataA), len(dataB))
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshTotemCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCedar := filepath.Join(dir, "cedar.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "totem",
		"-style", "cedar",
		"-width", "0.85",
		"-depth", "0.85",
		"-height", "4.8",
		"-tiers", "3",
		"-wings=true",
		"-seed", "11",
		"-json",
		"-o", outCedar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh totem cedar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mttmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCedar ||
		doc.Style != "cedar" || doc.Tiers != 3 || !doc.Wings ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-4.8) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCedar)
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

	// Plain text output for shaman and stone styles.
	for _, st := range []string{"shaman", "stone"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "totem",
			"-style", st,
			"-tiers", "4",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh totem %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+st) {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshTotemCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "totem"},
		{"gen", "mesh", "totem", "extra.glb", "-o", outPath},
		{"gen", "mesh", "totem", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "totem", "-width", "0", "-o", outPath},
		{"gen", "mesh", "totem", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "totem", "-height", "0", "-o", outPath},
		{"gen", "mesh", "totem", "-tiers", "1", "-o", outPath},
		{"gen", "mesh", "totem", "-tiers", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
