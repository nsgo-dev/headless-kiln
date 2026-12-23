package meshhy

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

func TestMeshHydroplaneStylesAndValidity(t *testing.T) {
	cases := []struct {
		name  string
		style string
		prop  float64
		lit   bool
	}{
		{"floatplane_lit", mhydplStyleFloatplane, 0.0, true},
		{"floatplane_unlit_prop", mhydplStyleFloatplane, 45.0, false},
		{"racer_lit", mhydplStyleRacer, 15.0, true},
		{"racer_unlit", mhydplStyleRacer, 90.0, false},
		{"flyingboat_lit", mhydplStyleFlyingBoat, 30.0, true},
		{"flyingboat_unlit", mhydplStyleFlyingBoat, -60.0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mhydplOptions{
				Style:  tc.style,
				Width:  9.6,
				Depth:  7.8,
				Height: 2.9,
				Prop:   tc.prop,
				Lit:    tc.lit,
				Seed:   42,
			}
			built, rep, err := mhydplBuild(opts)
			if err != nil {
				t.Fatalf("mhydplBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != 10 {
				t.Fatalf("submeshes = %d, want 10 (materials=%v)", rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.5 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mhydplIsFinite(float64(p.X)) || !mhydplIsFinite(float64(p.Y)) || !mhydplIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mhydplIsFinite(float64(n.X)) || !mhydplIsFinite(float64(n.Y)) || !mhydplIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mhydplIsFinite(float64(uv.X)) || !mhydplIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshHydroplanePropAndLitVariations(t *testing.T) {
	base := mhydplOptions{
		Style:  mhydplStyleFloatplane,
		Width:  9.6,
		Depth:  7.8,
		Height: 2.9,
		Prop:   0.0,
		Lit:    true,
		Seed:   7,
	}
	rot := base
	rot.Prop = 45.0

	builtBase, _, err := mhydplBuild(base)
	if err != nil {
		t.Fatalf("mhydplBuild(base) failed: %v", err)
	}
	builtRot, _, err := mhydplBuild(rot)
	if err != nil {
		t.Fatalf("mhydplBuild(rot) failed: %v", err)
	}

	// Chrome propeller blades should shift when -prop rotates.
	var baseChrome, rotChrome []float32
	for _, p := range builtBase.Drawables[0].Parts {
		if p.Material.Name == "hydroplane_chrome" {
			for _, v := range p.Mesh.Positions {
				baseChrome = append(baseChrome, v.X, v.Y, v.Z)
			}
		}
	}
	for _, p := range builtRot.Drawables[0].Parts {
		if p.Material.Name == "hydroplane_chrome" {
			for _, v := range p.Mesh.Positions {
				rotChrome = append(rotChrome, v.X, v.Y, v.Z)
			}
		}
	}
	if len(baseChrome) == 0 || len(baseChrome) != len(rotChrome) {
		t.Fatalf("unexpected chrome vertex counts: %d vs %d", len(baseChrome), len(rotChrome))
	}
	moved := false
	for i := range baseChrome {
		if math.Abs(float64(baseChrome[i]-rotChrome[i])) > 1e-3 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected -prop rotation to move propeller blade vertices")
	}

	// Toggling -lit should turn emissive values on/off for navigation lights and landing lamp.
	unlit := base
	unlit.Lit = false
	builtUnlit, _, err := mhydplBuild(unlit)
	if err != nil {
		t.Fatalf("mhydplBuild(unlit) failed: %v", err)
	}
	for _, p := range builtBase.Drawables[0].Parts {
		if p.Material.Name == "hydroplane_nav_red" || p.Material.Name == "hydroplane_nav_green" || p.Material.Name == "hydroplane_lamp" {
			e := p.Material.Emissive
			if e.X+e.Y+e.Z <= 0.1 {
				t.Fatalf("expected emissive > 0 for %s when -lit=true, got %+v", p.Material.Name, e)
			}
		}
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Name == "hydroplane_nav_red" || p.Material.Name == "hydroplane_nav_green" || p.Material.Name == "hydroplane_lamp" {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected emissive == 0 for %s when -lit=false, got %+v", p.Material.Name, e)
			}
		}
	}
}

func TestMeshHydroplaneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "hydroplane",
			"-style", "flyingboat",
			"-width", "11.2",
			"-depth", "8.4",
			"-height", "3.2",
			"-prop", "22.5",
			"-lit=true",
			"-seed", "1337",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshHydroplaneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFloat := filepath.Join(dir, "floatplane.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hydroplane",
		"-style", "floatplane",
		"-width", "10.0",
		"-depth", "8.0",
		"-height", "3.0",
		"-prop", "30",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outFloat,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hydroplane floatplane exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhydplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFloat ||
		doc.Style != "floatplane" || !doc.Lit || doc.Prop != 30 ||
		doc.Submeshes != 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outFloat)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 10 {
		t.Fatalf("expected 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for Schneider-Trophy racing hydroplane.
	outRacer := filepath.Join(dir, "racer.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hydroplane",
		"-style", "racer",
		"-lit=false",
		"-o", outRacer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hydroplane racer exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRacer) ||
		!strings.Contains(stdout.String(), "style=racer") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHydroplaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hydroplane"},
		{"gen", "mesh", "hydroplane", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-width", "50", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-depth", "50", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-height", "20", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-prop", "NaN", "-o", outPath},
		{"gen", "mesh", "hydroplane", "-prop", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
