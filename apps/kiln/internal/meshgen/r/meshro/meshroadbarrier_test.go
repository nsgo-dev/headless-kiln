package meshro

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

func TestMeshRoadBarrierAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "plastic", minMats: 7},
		{name: "sawhorse", minMats: 7},
		{name: "boomgate", minMats: 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "roadbarrier",
				"-style", tc.name,
				"-material", "standard",
				"-length", "2.20",
				"-depth", "0.55",
				"-height", "1.05",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshroadbarrier %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrdbbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != "standard" ||
				doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < 1.0 || doc.BoundsMax[1] > 1.8 {
				t.Fatalf("style %s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d glb materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			built, _, err := mrdbbBuild(mrdbbOptions{
				Style:    tc.name,
				Material: "standard",
				Length:   2.20,
				Depth:    0.55,
				Height:   1.05,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mrdbbBuild(%s): %v", tc.name, err)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", tc.name, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal at %d (mag=%v): %v", tc.name, part.Material.Name, i, mag, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", tc.name, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d >= %d", tc.name, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshRoadBarrierBoomGateOpenAndLit(t *testing.T) {
	closedBuilt, closedRep, err := mrdbbBuild(mrdbbOptions{
		Style:    "boomgate",
		Material: "standard",
		Length:   3.20,
		Depth:    0.55,
		Height:   1.10,
		Open:     0.0,
		Lit:      false,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("closed boomgate: %v", err)
	}
	openLitBuilt, openLitRep, err := mrdbbBuild(mrdbbOptions{
		Style:    "boomgate",
		Material: "standard",
		Length:   3.20,
		Depth:    0.55,
		Height:   1.10,
		Open:     1.0,
		Lit:      true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("open+lit boomgate: %v", err)
	}

	// Raising the boom arm to open=1.0 must substantially increase max Y height.
	if openLitRep.BoundsMax[1] <= closedRep.BoundsMax[1]+1.8 {
		t.Fatalf("expected boomgate -open 1 to raise boom arm: closedMaxY=%.3f openMaxY=%.3f",
			closedRep.BoundsMax[1], openLitRep.BoundsMax[1])
	}
	if math.Abs(openLitRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("boomgate open+lit not grounded: boundsMin=%v", openLitRep.BoundsMin)
	}

	// Verify unlit has zero emissive materials and lit has amber beacon + status LEDs emissive.
	unlitEm := 0
	for _, part := range closedBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			unlitEm++
		}
	}
	if unlitEm != 0 {
		t.Fatalf("unlit boomgate expected 0 emissive materials, got %d", unlitEm)
	}
	litEm := 0
	for _, part := range openLitBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEm++
		}
	}
	if litEm < 2 {
		t.Fatalf("lit boomgate expected >= 2 emissive materials, got %d", litEm)
	}
}

func TestMeshRoadBarrierMaterialPresetsAndLitPlastic(t *testing.T) {
	presets := []string{"standard", "weathered", "highvis", "tactical"}
	for _, preset := range presets {
		built, rep, err := mrdbbBuild(mrdbbOptions{
			Style:    "plastic",
			Material: preset,
			Length:   2.0,
			Depth:    0.55,
			Height:   1.05,
			Lit:      true,
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("preset %s: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("preset mismatch: got %q want %q", rep.Material, preset)
		}
		litEm := 0
		for _, part := range built.Drawables[0].Parts {
			e := part.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				litEm++
			}
		}
		if litEm < 1 {
			t.Fatalf("preset %s lit plastic expected >= 1 emissive beacon material, got %d", preset, litEm)
		}
	}
}

func TestMeshRoadBarrierDimensions(t *testing.T) {
	_, smallRep, err := mrdbbBuild(mrdbbOptions{
		Style:    "sawhorse",
		Material: "standard",
		Length:   1.20,
		Depth:    0.40,
		Height:   0.80,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("small sawhorse: %v", err)
	}
	_, largeRep, err := mrdbbBuild(mrdbbOptions{
		Style:    "sawhorse",
		Material: "standard",
		Length:   3.40,
		Depth:    0.95,
		Height:   1.55,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("large sawhorse: %v", err)
	}
	smallX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeX <= smallX+1.8 {
		t.Fatalf("expected longer length to increase X span: small=%.3f large=%.3f", smallX, largeX)
	}
	smallZ := smallRep.BoundsMax[2] - smallRep.BoundsMin[2]
	largeZ := largeRep.BoundsMax[2] - largeRep.BoundsMin[2]
	if largeZ <= smallZ+0.35 {
		t.Fatalf("expected deeper depth to increase Z span: small=%.3f large=%.3f", smallZ, largeZ)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+0.6 {
		t.Fatalf("expected taller height to increase Y max: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshRoadBarrierDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mrdbbOptions{
		Style:    "boomgate",
		Material: "highvis",
		Length:   3.00,
		Depth:    0.60,
		Height:   1.15,
		Open:     0.45,
		Lit:      true,
		Seed:     42,
	}
	if _, err := mrdbbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrdbbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshRoadBarrierFlagValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing_out", args: []string{"gen", "mesh", "roadbarrier"}, want: "-out"},
		{name: "bad_style", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-style", "concrete"}, want: "-style"},
		{name: "bad_material", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-material", "marble"}, want: "-material"},
		{name: "bad_length", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-length", "0.2"}, want: "-length"},
		{name: "bad_depth", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-depth", "5.0"}, want: "-depth"},
		{name: "bad_height", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-height", "0.1"}, want: "-height"},
		{name: "bad_open", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "-open", "1.5"}, want: "-open"},
		{name: "extra_arg", args: []string{"gen", "mesh", "roadbarrier", "-out", out, "extra"}, want: "positional"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("case %s: stderr %q does not mention %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
