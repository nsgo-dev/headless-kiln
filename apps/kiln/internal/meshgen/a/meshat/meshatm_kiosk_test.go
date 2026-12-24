package meshat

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

func TestMeshATMKioskAllStylesAndGLBValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name            string
		flag            string
		defaultMaterial string
		minSubmeshes    int
	}{
		{"lobby", "lobby", "bank-blue", 12},
		{"wall", "wall", "brushed-steel", 12},
		{"cyber", "crypto-terminal", "neon-slate", 12},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "atm",
				"-preset", tc.flag,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh atm %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc matmkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.defaultMaterial || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Width < 0.7 || doc.Depth < 0.4 || doc.Height < 1.8 {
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

func TestMeshATMKioskGeometryAttributesAndScaling(t *testing.T) {
	for _, style := range []string{"lobby", "wall", "cyber"} {
		built, rep, err := matmkBuild(matmkOptions{
			Style:  style,
			Width:  1.15,
			Depth:  0.85,
			Height: 2.25,
			Lit:    true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("matmkBuild %s: %v", style, err)
		}
		if math.Abs(rep.Width-1.15) > 1e-3 || math.Abs(rep.Depth-0.85) > 1e-3 || math.Abs(rep.Height-2.25) > 1e-3 {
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

func TestMeshATMKioskLitAndMaterialPresets(t *testing.T) {
	litBuilt, _, err := matmkBuild(matmkOptions{Style: "lobby", Material: "bank-blue", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := matmkBuild(matmkOptions{Style: "lobby", Material: "bank-blue", Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	matmkCheckEmissive := func(b *scenemodel.Built, wantLit bool) {
		found := map[string]bool{}
		for _, part := range b.Drawables[0].Parts {
			name := part.Material.Name
			if name == "screen_display" || name == "marquee_header" || name == "card_bezel_green" || name == "status_accent" {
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
			t.Fatalf("expected all 4 emissive materials, found %v", found)
		}
	}

	matmkCheckEmissive(litBuilt, true)
	matmkCheckEmissive(unlitBuilt, false)

	// Verify all material presets build cleanly and vary chassis_body base color.
	presets := []string{"bank-blue", "brushed-steel", "obsidian", "neon-slate"}
	seenColors := map[[3]float32]string{}
	for _, preset := range presets {
		b, rep, err := matmkBuild(matmkOptions{Style: "cyber", Material: preset, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("preset %s build: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("expected report material %s, got %s", preset, rep.Material)
		}
		for _, part := range b.Drawables[0].Parts {
			if part.Material.Name == "chassis_body" {
				c := [3]float32{part.Material.BaseColor.X, part.Material.BaseColor.Y, part.Material.BaseColor.Z}
				if prev, dup := seenColors[c]; dup {
					t.Fatalf("preset %s shares identical chassis_body color with %s", preset, prev)
				}
				seenColors[c] = preset
			}
		}
	}
}

func TestMeshATMKioskDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "atm",
			"-preset", "crypto-terminal",
			"-material", "obsidian",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed (%s): %s", out, stderr.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLBs for same seed (len %d vs %d)", len(rawA), len(rawB))
	}
}

func TestMeshATMKioskValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "atm", "-preset", "lobby"}, "-o"},
		{"positional", []string{"gen", "mesh", "atm", "-preset", "lobby", "-o", out, "extra"}, "positional"},
		{"bad_preset", []string{"gen", "mesh", "atm", "-o", out, "-preset", "drive"}, "-preset"},
		{"scale_on_kiosk", []string{"gen", "mesh", "atm", "-o", out, "-preset", "wall", "-scale", "2"}, "-scale"},
		{"material_on_bank", []string{"gen", "mesh", "atm", "-o", out, "-preset", "bank", "-material", "obsidian"}, "-material"},
		{"bad_material", []string{"gen", "mesh", "atm", "-preset", "lobby", "-o", out, "-material", "wood"}, "-material"},
		{"bad_width", []string{"gen", "mesh", "atm", "-preset", "lobby", "-o", out, "-width", "0.1"}, "-width"},
		{"bad_depth", []string{"gen", "mesh", "atm", "-preset", "lobby", "-o", out, "-depth", "9.0"}, "-depth"},
		{"bad_height", []string{"gen", "mesh", "atm", "-preset", "lobby", "-o", out, "-height", "0.2"}, "-height"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected non-zero exit for %s", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
