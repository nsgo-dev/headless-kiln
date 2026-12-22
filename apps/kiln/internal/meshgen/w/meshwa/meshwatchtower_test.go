package meshwa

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

func TestMeshWatchtowerAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"wooden", "firelookout", "military", "medieval", "prison", "scifi"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "watchtower",
				"-preset", preset,
				"-stairs=true",
				"-spotlight=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshwatchtower %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mwtwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.TowerHeight {
				t.Fatalf("expected total height > towerHeight (%.2f), got boundsMax=%v", doc.TowerHeight, doc.BoundsMax)
			}

			// Validate exported GLB loads cleanly and has matching material count.
			data, err := os.ReadFile(outPath)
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

			// Validate built mesh geometry (finite vertices, unit normals, valid indices).
			built, _, err := mwtwBuildWatchtower(mwtwOptions{
				Preset:    preset,
				Scale:     1.0,
				Stairs:    true,
				Spotlight: true,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mwtwBuildWatchtower: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s mismatched attribute lengths", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshWatchtowerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical seed & flags produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "watchtower",
			"-preset", "military",
			"-finish", "concrete",
			"-scale", "1.5",
			"-tower-height", "7.0",
			"-stairs=true",
			"-spotlight=true",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=military") || !strings.Contains(stdout.String(), "finish=concrete") {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Optional toggles: disabling stairs and spotlight reduces vertex count and omits emissive slot.
	_, repOn, err := mwtwBuildWatchtower(mwtwOptions{
		Preset:      "wooden",
		Scale:       1.0,
		TowerHeight: 6.0,
		Stairs:      true,
		Spotlight:   true,
		Finish:      "wood",
		Seed:        7,
	})
	if err != nil {
		t.Fatalf("build on: %v", err)
	}
	_, repOff, err := mwtwBuildWatchtower(mwtwOptions{
		Preset:      "wooden",
		Scale:       1.0,
		TowerHeight: 6.0,
		Stairs:      false,
		Spotlight:   false,
		Finish:      "wood",
		Seed:        7,
	})
	if err != nil {
		t.Fatalf("build off: %v", err)
	}
	if repOff.Vertices >= repOn.Vertices {
		t.Fatalf("expected fewer vertices with stairs=false spotlight=false, got off=%d on=%d", repOff.Vertices, repOn.Vertices)
	}

	// Scale doubles height proportionally.
	_, rep1x, err := mwtwBuildWatchtower(mwtwOptions{Preset: "scifi", Scale: 1.0, Stairs: true, Spotlight: true, Seed: 3})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	_, rep2x, err := mwtwBuildWatchtower(mwtwOptions{Preset: "scifi", Scale: 2.0, Stairs: true, Spotlight: true, Seed: 3})
	if err != nil {
		t.Fatalf("build 2x: %v", err)
	}
	if math.Abs(rep2x.BoundsMax[1]-2*rep1x.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", 2*rep1x.BoundsMax[1], rep2x.BoundsMax[1])
	}

	// All finish overrides work cleanly.
	for _, finish := range []string{"wood", "stone", "olive", "concrete", "scifi"} {
		_, rep, err := mwtwBuildWatchtower(mwtwOptions{
			Preset:    "firelookout",
			Scale:     1.0,
			Finish:    finish,
			Stairs:    true,
			Spotlight: true,
			Seed:      1,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("expected finish %s, got %s", finish, rep.Finish)
		}
	}
}

func TestMeshWatchtowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "watchtower"},
		{"gen", "mesh", "watchtower", "extra.glb", "-out", outPath},
		{"gen", "mesh", "watchtower", "-preset", "lighthouse", "-out", outPath},
		{"gen", "mesh", "watchtower", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "watchtower", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "watchtower", "-tower-height", "-2", "-out", outPath},
		{"gen", "mesh", "watchtower", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
