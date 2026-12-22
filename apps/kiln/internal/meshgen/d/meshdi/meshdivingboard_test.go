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

func TestMeshDivingBoardAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name            string
		wantDefaultMat  string
		minSubmeshes    int
		minHeightMeters float64
	}{
		{"springboard", "concrete", 6, 2.8},
		{"tower", "concrete", 6, 9.5},
		{"backyard", "fiberglass", 5, 0.5},
		{"startingblock", "fiberglass", 6, 0.6},
		{"lifeguard", "steel", 6, 2.5},
		{"waterpark", "wood", 6, 4.0},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "divingboard",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdvbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Material != tc.wantDefaultMat {
				t.Fatalf("preset/material mismatch: got (%q, %q), want (%q, %q)", doc.Preset, doc.Material, tc.name, tc.wantDefaultMat)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeightMeters {
				t.Fatalf("preset %s too short: BoundsMax[1]=%v, want >= %v", tc.name, doc.BoundsMax[1], tc.minHeightMeters)
			}

			// Verify GLB loads cleanly and has expected materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate underlying mesh buffers directly via mdvbBuild.
			built, _, err := mdvbBuild(mdvbOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Tiers:   3,
				Rails:   true,
				Fulcrum: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdvbBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("index count not multiple of 3 in %s", p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshDivingBoardFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "divingboard",
			"-preset", "springboard",
			"-platform-height", "3.0",
			"-scale", "1.2",
			"-material", "steel",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=springboard") || !strings.Contains(stdout.String(), "material=steel") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Flag effect: -rails=false and -fulcrum=false reduce triangle count.
	_, repFull, err := mdvbBuild(mdvbOptions{Preset: "springboard", Scale: 1, Tiers: 3, Rails: true, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repNoRails, err := mdvbBuild(mdvbOptions{Preset: "springboard", Scale: 1, Tiers: 3, Rails: false, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no rails: %v", err)
	}
	_, repNoFulcrum, err := mdvbBuild(mdvbOptions{Preset: "springboard", Scale: 1, Tiers: 3, Rails: true, Fulcrum: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no fulcrum: %v", err)
	}
	if repNoRails.Triangles >= repFull.Triangles {
		t.Fatalf("expected -rails=false to reduce triangles: full=%d, noRails=%d", repFull.Triangles, repNoRails.Triangles)
	}
	if repNoFulcrum.Triangles >= repFull.Triangles {
		t.Fatalf("expected -fulcrum=false to reduce triangles: full=%d, noFulcrum=%d", repFull.Triangles, repNoFulcrum.Triangles)
	}

	// Flag effect: tower -tiers 1 vs 3.
	_, repT1, err := mdvbBuild(mdvbOptions{Preset: "tower", Scale: 1, Tiers: 1, Rails: true, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build tower 1 tier: %v", err)
	}
	_, repT3, err := mdvbBuild(mdvbOptions{Preset: "tower", Scale: 1, Tiers: 3, Rails: true, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build tower 3 tiers: %v", err)
	}
	if repT3.Triangles <= repT1.Triangles {
		t.Fatalf("expected 3 tiers to have more triangles than 1 tier: t1=%d, t3=%d", repT1.Triangles, repT3.Triangles)
	}

	// Flag effect: -scale doubles vertical bounds while staying grounded on y=0.
	_, repS1, err := mdvbBuild(mdvbOptions{Preset: "backyard", Scale: 1.0, Tiers: 1, Rails: true, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, repS2, err := mdvbBuild(mdvbOptions{Preset: "backyard", Scale: 2.0, Tiers: 1, Rails: true, Fulcrum: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 did not double height: s1=%v s2=%v", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}
	if math.Abs(repS2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: BoundsMin[1]=%v", repS2.BoundsMin[1])
	}

	// All four -material options work.
	for _, mat := range []string{"concrete", "steel", "fiberglass", "wood"} {
		built, rep, err := mdvbBuild(mdvbOptions{Preset: "springboard", Material: mat, Scale: 1, Tiers: 3, Rails: true, Fulcrum: true, Seed: 1})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("got material %q, want %q", rep.Material, mat)
		}
		wantMatName := "divingboard_structure_" + mat
		if built.Drawables[0].Parts[0].Material.Name != wantMatName {
			t.Fatalf("got material name %q, want %q", built.Drawables[0].Parts[0].Material.Name, wantMatName)
		}
	}
}

func TestMeshDivingBoardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "divingboard"},
		{"gen", "mesh", "divingboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "divingboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "divingboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "divingboard", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "divingboard", "-platform-height", "-0.5", "-out", outPath},
		{"gen", "mesh", "divingboard", "-tiers", "0", "-out", outPath},
		{"gen", "mesh", "divingboard", "-tiers", "4", "-out", outPath},
		{"gen", "mesh", "divingboard", "-material", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
