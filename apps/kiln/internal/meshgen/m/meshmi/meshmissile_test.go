package meshmi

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

func TestMeshMissileAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name          string
		defaultFinish string
		minMaterials  int
	}{
		{"airtoair", "white", 5},
		{"sam", "olive", 5},
		{"cruise", "stealth", 5},
		{"silo", "arctic", 5},
		{"pod", "olive", 5},
		{"scifi", "scifi", 5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "missile",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshmissile %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmslMissileResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish {
				t.Fatalf("preset/finish mismatch: got %s/%s want %s/%s", doc.Preset, doc.Finish, tc.name, tc.defaultFinish)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: BoundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshMissileFlagsAndGeometryValidity(t *testing.T) {
	// Test fins=6 vs fins=4, dolly=false vs dolly=true, bands=false vs bands=true, scale=2.0, and all finishes.
	baseBuilt, baseRep, err := mmslBuild(mmslOptions{
		Preset: "airtoair",
		Scale:  1.0,
		Fins:   4,
		Dolly:  true,
		Bands:  true,
		Finish: "white",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Verify every vertex position, normal, UV, and index in baseBuilt is finite and valid.
	for _, d := range baseBuilt.Drawables {
		for _, p := range d.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
				t.Fatalf("attribute length mismatch on %s", p.Material.Name)
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("indices not multiple of 3 on %s", p.Material.Name)
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("index %d out of range [0,%d) on %s", idx, nVerts, p.Material.Name)
				}
			}
			for i, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
					math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
					math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("non-finite position at %d on %s: %v", i, p.Material.Name, pos)
				}
				n := p.Mesh.Normals[i]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-2 {
					t.Fatalf("non-unit normal at %d on %s: len=%v", i, p.Material.Name, nl)
				}
			}
		}
	}

	// 6 fins should produce more triangles than 4 fins.
	_, fins6Rep, err := mmslBuild(mmslOptions{
		Preset: "airtoair",
		Scale:  1.0,
		Fins:   6,
		Dolly:  true,
		Bands:  true,
		Finish: "white",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("fins6 build: %v", err)
	}
	if fins6Rep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected fins=6 (%d tris) > fins=4 (%d tris)", fins6Rep.Triangles, baseRep.Triangles)
	}

	// Dolly=false should reduce triangles and remain grounded on y=0.
	_, noDollyRep, err := mmslBuild(mmslOptions{
		Preset: "airtoair",
		Scale:  1.0,
		Fins:   4,
		Dolly:  false,
		Bands:  true,
		Finish: "white",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("noDolly build: %v", err)
	}
	if noDollyRep.Triangles >= baseRep.Triangles {
		t.Fatalf("expected dolly=false (%d tris) < dolly=true (%d tris)", noDollyRep.Triangles, baseRep.Triangles)
	}
	if math.Abs(noDollyRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("dolly=false not grounded: minY=%v", noDollyRep.BoundsMin[1])
	}

	// Bands=false should omit band materials and have fewer submeshes.
	_, noBandsRep, err := mmslBuild(mmslOptions{
		Preset: "airtoair",
		Scale:  1.0,
		Fins:   4,
		Dolly:  true,
		Bands:  false,
		Finish: "white",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("noBands build: %v", err)
	}
	if noBandsRep.Submeshes >= baseRep.Submeshes {
		t.Fatalf("expected bands=false (%d submeshes) < bands=true (%d submeshes)", noBandsRep.Submeshes, baseRep.Submeshes)
	}

	// Scale=2.0 should double height.
	_, scaledRep, err := mmslBuild(mmslOptions{
		Preset: "airtoair",
		Scale:  2.0,
		Fins:   4,
		Dolly:  true,
		Bands:  true,
		Finish: "white",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: got %v want %v", scaledRep.BoundsMax[1], baseRep.BoundsMax[1]*2.0)
	}

	// All finishes should build cleanly.
	for _, fin := range []string{"white", "olive", "stealth", "arctic", "scifi"} {
		if _, _, err := mmslBuild(mmslOptions{
			Preset: "cruise",
			Scale:  1.0,
			Fins:   4,
			Dolly:  true,
			Bands:  true,
			Finish: fin,
			Seed:   3,
		}); err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
	}
}

func TestMeshMissileDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, outPath := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "missile",
			"-preset", "scifi",
			"-fins", "6",
			"-scale", "1.25",
			"-dolly=true",
			"-bands=true",
			"-finish", "scifi",
			"-seed", "42",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("meshmissile scifi exit %d: stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "fins=6") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("non-deterministic GLB output: len(a)=%d len(b)=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshMissileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "missile"},
		{"gen", "mesh", "missile", "extra.glb", "-out", outPath},
		{"gen", "mesh", "missile", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "missile", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "missile", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "missile", "-fins", "3", "-out", outPath},
		{"gen", "mesh", "missile", "-fins", "5", "-out", outPath},
		{"gen", "mesh", "missile", "-finish", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
