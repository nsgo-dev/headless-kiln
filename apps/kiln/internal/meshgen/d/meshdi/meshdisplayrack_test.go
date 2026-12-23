package meshdi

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

func TestMeshDisplayRackAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"spinner", "gondola", "boutique"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "displayrack",
				"-style", style,
				"-tiers", "4",
				"-stocked=true",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh displayrack %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mdsrkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Tiers != 4 || !doc.Stocked || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 5 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			opts := mdsrkResolveDefaults(mdsrkOptions{
				Style:   style,
				Tiers:   4,
				Stocked: true,
				Lit:     true,
				Seed:    42,
			})
			built, _, err := mdsrkBuild(opts)
			if err != nil {
				t.Fatalf("mdsrkBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshDisplayRackVariations(t *testing.T) {
	// Tiers variation: 6 tiers should produce more triangles than 2 tiers.
	_, rep2, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "spinner", Tiers: 2, Stocked: true, Lit: true, Seed: 7,
	}))
	if err != nil {
		t.Fatalf("tiers=2 build: %v", err)
	}
	_, rep6, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "spinner", Tiers: 6, Stocked: true, Lit: true, Seed: 7,
	}))
	if err != nil {
		t.Fatalf("tiers=6 build: %v", err)
	}
	if rep6.Triangles <= rep2.Triangles {
		t.Fatalf("expected 6-tier tris (%d) > 2-tier tris (%d)", rep6.Triangles, rep2.Triangles)
	}

	// Stocked variation: stocked=true should have more triangles and materials than stocked=false.
	_, stockedRep, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "gondola", Tiers: 4, Stocked: true, Lit: true, Seed: 3,
	}))
	if err != nil {
		t.Fatalf("stocked build: %v", err)
	}
	_, emptyRep, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "gondola", Tiers: 4, Stocked: false, Lit: true, Seed: 3,
	}))
	if err != nil {
		t.Fatalf("empty build: %v", err)
	}
	if emptyRep.Triangles >= stockedRep.Triangles {
		t.Fatalf("expected empty gondola tris (%d) < stocked tris (%d)", emptyRep.Triangles, stockedRep.Triangles)
	}
	if emptyRep.Submeshes >= stockedRep.Submeshes {
		t.Fatalf("expected empty gondola submeshes (%d) < stocked submeshes (%d)", emptyRep.Submeshes, stockedRep.Submeshes)
	}

	// Lit variation: check emissive and under-shelf LED bar toggle cleanly.
	_, litRep, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "boutique", Tiers: 4, Stocked: true, Lit: true, Seed: 5,
	}))
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	_, unlitRep, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "boutique", Tiers: 4, Stocked: true, Lit: false, Seed: 5,
	}))
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.Triangles >= litRep.Triangles {
		t.Fatalf("expected unlit boutique tris (%d) < lit tris (%d) due to under-shelf LED bars", unlitRep.Triangles, litRep.Triangles)
	}

	// Custom dimensions: wider and taller gondola updates bounds accordingly and stays grounded.
	_, customRep, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "gondola", Width: 2.2, Depth: 1.1, Height: 2.3, Tiers: 5, Stocked: true, Lit: true, Seed: 1,
	}))
	if err != nil {
		t.Fatalf("custom dim build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom dim not grounded: %v", customRep.BoundsMin)
	}
	if customRep.BoundsMax[1] < 2.25 {
		t.Fatalf("expected custom height near 2.3m, got %.3f", customRep.BoundsMax[1])
	}
	if (customRep.BoundsMax[0] - customRep.BoundsMin[0]) < 2.15 {
		t.Fatalf("expected custom width near 2.2m, got %.3f", customRep.BoundsMax[0]-customRep.BoundsMin[0])
	}
}

func TestMeshDisplayRackGlowMaterialEmissive(t *testing.T) {
	litBuilt, _, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "spinner", Tiers: 4, Stocked: true, Lit: true, Seed: 1,
	}))
	if err != nil {
		t.Fatalf("lit spinner: %v", err)
	}
	unlitBuilt, _, err := mdsrkBuild(mdsrkResolveDefaults(mdsrkOptions{
		Style: "spinner", Tiers: 4, Stocked: true, Lit: false, Seed: 1,
	}))
	if err != nil {
		t.Fatalf("unlit spinner: %v", err)
	}

	foundLit := false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "displayrack_glow" {
			foundLit = true
			if p.Material.Emissive.X <= 0 || p.Material.Emissive.Y <= 0 {
				t.Fatalf("expected positive emissive when lit=true, got %+v", p.Material.Emissive)
			}
		}
	}
	if !foundLit {
		t.Fatalf("displayrack_glow material not found in lit spinner")
	}

	foundUnlit := false
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "displayrack_glow" {
			foundUnlit = true
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("expected zero emissive when lit=false, got %+v", p.Material.Emissive)
			}
		}
	}
	if !foundUnlit {
		t.Fatalf("displayrack_glow material not found in unlit spinner")
	}
}

func TestMeshDisplayRackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "1337"},
		{outB, "1337"},
		{outC, "9999"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "displayrack", "-style", "gondola", "-seed", pair.seed, "-o", pair.out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s failed: %d %s", pair.seed, code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshDisplayRackValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{
			name:    "missing output",
			args:    []string{"gen", "mesh", "displayrack"},
			wantSub: "-o",
		},
		{
			name:    "positional arg",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "extra"},
			wantSub: "positional",
		},
		{
			name:    "invalid style",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "-style", "carousels"},
			wantSub: "-style",
		},
		{
			name:    "tiers too low",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "-tiers", "1"},
			wantSub: "-tiers",
		},
		{
			name:    "tiers too high",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "-tiers", "9"},
			wantSub: "-tiers",
		},
		{
			name:    "negative width",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "-width", "-1"},
			wantSub: "-width",
		},
		{
			name:    "huge height",
			args:    []string{"gen", "mesh", "displayrack", "-o", validOut, "-height", "99"},
			wantSub: "-height",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected error for %s, got ExitOK", tc.name)
			}
			combined := stderr.String() + stdout.String()
			if !strings.Contains(combined, tc.wantSub) {
				t.Fatalf("expected %q in output, got: %s", tc.wantSub, combined)
			}
		})
	}
}
