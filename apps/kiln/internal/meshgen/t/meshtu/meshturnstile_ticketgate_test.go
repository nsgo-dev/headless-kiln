package meshtu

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

func TestMeshTicketGateAllStylesAndGLBValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"flap-gate", 10, 0.9},
		{"tripod", 10, 0.9},
		{"canopy-fullheight", 10, 2.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "turnstile",
				"-style", tc.name,
				"-lanes", "2",
				"-open", "0.25",
				"-material", "transit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh turnstile %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtckgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Lanes != 2 || math.Abs(doc.Open-0.25) > 1e-6 ||
				!doc.Lit || doc.Material != "transit" || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Width < 1.5 || doc.Depth < 0.9 || doc.Height < tc.minHeight {
				t.Fatalf("%s default dimensions unexpectedly small: w=%.3f d=%.3f h=%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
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
		})
	}
}

func TestMeshTicketGateGeometryAttributesAndScaling(t *testing.T) {
	for _, style := range []string{"subway", "tripod", "fullheight"} {
		built, rep, err := mtckgBuild(mtckgOptions{
			Style:    style,
			Lanes:    3,
			Width:    3.6,
			Depth:    1.4,
			Height:   2.1,
			Open:     0.5,
			Lit:      true,
			Material: "brass",
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("mtckgBuild %s: %v", style, err)
		}
		if math.Abs(rep.Width-3.6) > 1e-3 || math.Abs(rep.Depth-1.4) > 1e-3 || math.Abs(rep.Height-2.1) > 1e-3 {
			t.Fatalf("%s scaled dimensions mismatch: w=%.4f d=%.4f h=%.4f", style, rep.Width, rep.Depth, rep.Height)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s not grounded after scaling: boundsMin=%v", style, rep.BoundsMin)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				nVerts := uint32(len(part.Mesh.Positions))
				if nVerts == 0 || len(part.Mesh.Indices) == 0 {
					t.Fatalf("%s part %s has empty geometry", style, part.Material.Name)
				}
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
						t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
					}
				}
				for _, uv := range part.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %s non-finite UV %v", style, part.Material.Name, uv)
					}
				}
				for _, n := range part.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
					}
				}
			}
		}
	}
}

func TestMeshTicketGateLanesOpenLitAndMaterialPresets(t *testing.T) {
	// More lanes -> wider bank and more triangles.
	_, oneLane, err := mtckgBuild(mtckgOptions{Style: "subway", Lanes: 1, Open: 0, Lit: true, Material: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("1-lane build: %v", err)
	}
	_, fourLanes, err := mtckgBuild(mtckgOptions{Style: "subway", Lanes: 4, Open: 0, Lit: true, Material: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("4-lane build: %v", err)
	}
	if fourLanes.Width <= oneLane.Width*2.0 || fourLanes.Triangles <= oneLane.Triangles*2 {
		t.Fatalf("expected 4-lane bank to be wider and denser than 1-lane: 1=(w=%.2f,tris=%d) 4=(w=%.2f,tris=%d)",
			oneLane.Width, oneLane.Triangles, fourLanes.Width, fourLanes.Triangles)
	}

	// Open=0 vs Open=1 alters geometry vertex positions for all styles.
	for _, style := range []string{"subway", "tripod", "fullheight"} {
		closedBuilt, _, err := mtckgBuild(mtckgOptions{Style: style, Lanes: 2, Open: 0, Lit: true, Material: "steel", Seed: 1})
		if err != nil {
			t.Fatalf("%s closed build: %v", style, err)
		}
		openBuilt, _, err := mtckgBuild(mtckgOptions{Style: style, Lanes: 2, Open: 1, Lit: true, Material: "steel", Seed: 1})
		if err != nil {
			t.Fatalf("%s open build: %v", style, err)
		}
		if mtckgMeshPositionsEqual(closedBuilt, openBuilt) {
			t.Fatalf("%s open=0 and open=1 produced identical vertex positions", style)
		}
	}

	// Lit=true vs Lit=false emissive verification.
	litBuilt, _, err := mtckgBuild(mtckgOptions{Style: "subway", Lanes: 2, Open: 0, Lit: true, Material: "dark", Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mtckgBuild(mtckgOptions{Style: "subway", Lanes: 2, Open: 0, Lit: false, Material: "dark", Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	mtckgCheckEmissive := func(b *scenemodel.Built, wantLit bool) {
		found := map[string]bool{}
		for _, part := range b.Drawables[0].Parts {
			name := part.Material.Name
			if name == "ic_reader_pad" || name == "lane_indicator_green" || name == "lane_indicator_red" || name == "fare_display_screen" {
				found[name] = true
				e := part.Material.Emissive
				sum := float64(e.X + e.Y + e.Z)
				if wantLit && sum <= 0.1 {
					t.Fatalf("expected emissive > 0 for %s when lit=true, got %v", name, e)
				}
				if !wantLit && sum > 1e-6 {
					t.Fatalf("expected zero emissive for %s when lit=false, got %v", name, e)
				}
			}
		}
		if len(found) != 4 {
			t.Fatalf("expected 4 emissive indicator materials, found %v", found)
		}
	}
	mtckgCheckEmissive(litBuilt, true)
	mtckgCheckEmissive(unlitBuilt, false)

	// Material presets produce distinct base colors on brushed_stainless or cabinet_panel.
	steelBuilt, _, err := mtckgBuild(mtckgOptions{Style: "tripod", Lanes: 1, Material: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("steel build: %v", err)
	}
	brassBuilt, _, err := mtckgBuild(mtckgOptions{Style: "tripod", Lanes: 1, Material: "brass", Seed: 1})
	if err != nil {
		t.Fatalf("brass build: %v", err)
	}
	if steelBuilt.Drawables[0].Parts[0].Material.BaseColor == brassBuilt.Drawables[0].Parts[0].Material.BaseColor {
		t.Fatalf("expected distinct base color for steel vs brass material presets")
	}
}

func mtckgMeshPositionsEqual(a, b *scenemodel.Built) bool {
	pa := a.Drawables[0].Parts
	pb := b.Drawables[0].Parts
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		va := pa[i].Mesh.Positions
		vb := pb[i].Mesh.Positions
		if len(va) != len(vb) {
			return false
		}
		for j := range va {
			if math.Abs(float64(va[j].X-vb[j].X)) > 1e-4 ||
				math.Abs(float64(va[j].Y-vb[j].Y)) > 1e-4 ||
				math.Abs(float64(va[j].Z-vb[j].Z)) > 1e-4 {
				return false
			}
		}
	}
	return true
}

func TestMeshTicketGateDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var lastStdout string
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "turnstile",
			"-style", "canopy-fullheight",
			"-lanes", "2",
			"-open", "0.4",
			"-lit=false",
			"-material", "dark",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		lastStdout = stdout.String()
	}
	if !strings.Contains(lastStdout, outB) || !strings.Contains(lastStdout, "style=canopy-fullheight") ||
		!strings.Contains(lastStdout, "lanes=2") || !strings.Contains(lastStdout, "lit=false") ||
		!strings.Contains(lastStdout, "material=dark") {
		t.Fatalf("unexpected plain stdout: %q", lastStdout)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("deterministic build mismatch: lenA=%d lenB=%d", len(rawA), len(rawB))
	}
}

func TestMeshTicketGateValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "turnstile", "-style", "flap-gate"},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "extra.glb", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "tollbooth", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-lanes", "0", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-lanes", "5", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-open", "-0.1", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-open", "1.5", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-width", "0.2", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-width", "25", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-depth", "0.1", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-height", "8", "-o", out},
		{"gen", "mesh", "turnstile", "-style", "flap-gate", "-material", "wood", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
