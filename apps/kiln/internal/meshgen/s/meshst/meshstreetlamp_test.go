package meshst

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

func TestMeshStreetLampAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name          string
		defaultFinish string
		defaultArms   int
	}{
		{"victorian", "black", 1},
		{"highway", "galvanized", 1},
		{"boulevard", "bronze", 2},
		{"modern", "black", 1},
		{"stadium", "galvanized", 1},
		{"cyber", "cyber", 1},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "streetlamp",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshstreetlamp %s exit %d: stdout=%s stderr=%s", tc.name, code, stdout.String(), stderr.String())
			}

			var doc mstlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish || doc.Arms != tc.defaultArms {
				t.Fatalf("unexpected defaults: preset=%s finish=%s arms=%d", doc.Preset, doc.Finish, doc.Arms)
			}
			if !doc.Lit || doc.Banner || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if doc.Submeshes != 5 || len(doc.Materials) != 5 {
				t.Fatalf("expected 5 materials without banner, got submeshes=%d mats=%v", doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 3.0 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 5 {
				t.Fatalf("expected 5 GLB materials for %s, got %d", tc.name, len(g.Materials))
			}
		})
	}
}

func TestMeshStreetLampFlagsAndMeshValidity(t *testing.T) {
	// Compare 1 arm vs 2 arms, lit vs unlit, banner on vs off, and scale 2.0.
	opts1 := mstlOptions{
		preset: "victorian",
		scale:  1.0,
		arms:   1,
		lit:    true,
		banner: false,
		finish: "black",
		seed:   7,
	}
	built1, rep1, err := mstlBuildScene(opts1)
	if err != nil {
		t.Fatalf("build 1-arm: %v", err)
	}

	opts2 := opts1
	opts2.arms = 2
	opts2.banner = true
	opts2.lit = false
	opts2.finish = "rusted"
	opts2.scale = 2.0
	built2, rep2, err := mstlBuildScene(opts2)
	if err != nil {
		t.Fatalf("build 2-arm banner: %v", err)
	}

	if rep2.Triangles <= rep1.Triangles {
		t.Fatalf("expected 2-arm+banner tris (%d) > 1-arm tris (%d)", rep2.Triangles, rep1.Triangles)
	}
	if rep2.Submeshes != 6 {
		t.Fatalf("expected 6 submeshes with banner enabled, got %d", rep2.Submeshes)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded at y=0: %v", rep2.BoundsMin)
	}
	if rep2.BoundsMax[1] < rep1.BoundsMax[1]*1.8 {
		t.Fatalf("expected 2x scale height (~%.2f), got %.2f", rep1.BoundsMax[1]*2, rep2.BoundsMax[1])
	}

	// Verify lit emitter has positive emissive and unlit has zero emissive.
	checkEmitter := func(built *scenemodel.Built, wantLit bool) {
		found := false
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name != "streetlamp_emitter" {
				continue
			}
			found = true
			e := p.Material.Emissive
			mag := e.X + e.Y + e.Z
			if wantLit && mag <= 0 {
				t.Fatalf("expected lit emitter to have emissive > 0, got %v", e)
			}
			if !wantLit && mag != 0 {
				t.Fatalf("expected unlit emitter to have zero emissive, got %v", e)
			}
		}
		if !found {
			t.Fatalf("streetlamp_emitter material not found")
		}
	}
	checkEmitter(built1, true)
	checkEmitter(built2, false)

	// Verify every vertex, normal, UV is finite and all indices are in-bounds.
	for _, p := range built2.Drawables[0].Parts {
		nVerts := len(p.Mesh.Positions)
		if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
			t.Fatalf("part %s attribute length mismatch", p.Material.Name)
		}
		if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
			t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
		}
		for i, v := range p.Mesh.Positions {
			if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
				math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
				math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
				t.Fatalf("part %s non-finite position at %d: %v", p.Material.Name, i, v)
			}
		}
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("part %s non-unit normal at %d: %v (len=%v)", p.Material.Name, i, n, l)
			}
		}
		for _, idx := range p.Mesh.Indices {
			if int(idx) >= nVerts {
				t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
			}
		}
	}
}

func TestMeshStreetLampDeterminismAndFinishes(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "streetlamp",
			"-preset", "cyber",
			"-arms", "2",
			"-banner",
			"-lit",
			"-finish", "cyber",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("cyber run failed (exit %d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=cyber") || !strings.Contains(stdout.String(), "banner=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(rawA), len(rawB))
	}

	// Verify all finishes succeed via CLI.
	for _, fin := range []string{"black", "galvanized", "bronze", "rusted", "cyber"} {
		out := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "streetlamp",
			"-preset", "highway",
			"-finish", fin,
			"-arms", "2",
			"-banner",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed (exit %d): %s", fin, code, stderr.String())
		}
	}
}

func TestMeshStreetLampUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "streetlamp"}},
		{"bad ext", []string{"gen", "mesh", "streetlamp", "-out", filepath.Join(dir, "lamp.obj")}},
		{"positional arg", []string{"gen", "mesh", "streetlamp", "extra", "-out", outPath}},
		{"bad preset", []string{"gen", "mesh", "streetlamp", "-preset", "medieval", "-out", outPath}},
		{"bad finish", []string{"gen", "mesh", "streetlamp", "-finish", "gold", "-out", outPath}},
		{"scale too low", []string{"gen", "mesh", "streetlamp", "-scale", "0.05", "-out", outPath}},
		{"scale too high", []string{"gen", "mesh", "streetlamp", "-scale", "12", "-out", outPath}},
		{"arms zero", []string{"gen", "mesh", "streetlamp", "-arms", "0", "-out", outPath}},
		{"arms three", []string{"gen", "mesh", "streetlamp", "-arms", "3", "-out", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
