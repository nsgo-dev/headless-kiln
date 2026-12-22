package meshgr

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

func TestMeshGrindstoneAllPresets(t *testing.T) {
	presets := []string{"medieval", "handcrank", "seated", "electric", "dwarven", "millstone"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mgrsBuild(mgrsOptions{
				Preset:  preset,
				Scale:   1.0,
				Trough:  true,
				Weapon:  true,
				Treadle: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mgrsBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset=%q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every part's mesh geometry (finite positions, unit normals, valid indices).
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s part %q has 0 vertices", preset, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q non-finite pos[%d]=%v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %q non-unit normal[%d] len=%v", preset, p.Material.Name, i, l)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", preset, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGrindstoneFlagsAndScale(t *testing.T) {
	_, baseRep, err := mgrsBuild(mgrsOptions{
		Preset:  "medieval",
		Scale:   1.0,
		Trough:  true,
		Weapon:  true,
		Treadle: true,
		Finish:  "oak",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	_, bareRep, err := mgrsBuild(mgrsOptions{
		Preset:  "medieval",
		Scale:   1.0,
		Trough:  false,
		Weapon:  false,
		Treadle: false,
		Finish:  "iron",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= baseRep.Triangles {
		t.Fatalf("expected fewer triangles when trough/weapon/treadle disabled: bare=%d base=%d", bareRep.Triangles, baseRep.Triangles)
	}
	if bareRep.Finish != "iron" {
		t.Fatalf("finish=%q, want iron", bareRep.Finish)
	}

	_, scaledRep, err := mgrsBuild(mgrsOptions{
		Preset:  "medieval",
		Scale:   2.0,
		Trough:  true,
		Weapon:  true,
		Treadle: true,
		Finish:  "weathered",
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled model not grounded: boundsMin=%v", scaledRep.BoundsMin)
	}
	wantH := baseRep.BoundsMax[1] * 2.0
	if math.Abs(scaledRep.BoundsMax[1]-wantH) > 1e-3 {
		t.Fatalf("scaled height=%v, want %v", scaledRep.BoundsMax[1], wantH)
	}

	// Check all finishes normalize cleanly.
	for _, finish := range []string{"oak", "weathered", "iron", "dwarven", "industrial"} {
		_, rep, err := mgrsBuild(mgrsOptions{
			Preset: "handcrank",
			Scale:  1.0,
			Finish: finish,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("got finish %q, want %q", rep.Finish, finish)
		}
	}
}

func TestMeshGrindstoneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mgrsOptions{
		Preset:  "dwarven",
		Scale:   1.25,
		Trough:  true,
		Weapon:  true,
		Treadle: true,
		Finish:  "dwarven",
		Seed:    99,
	}
	if _, err := mgrsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgrsWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshGrindstoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "grindstone",
		"-preset", "medieval",
		"-scale", "1.1",
		"-trough=true",
		"-weapon=true",
		"-treadle=true",
		"-finish", "weathered",
		"-seed", "12",
		"-json",
		"-out", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgrindstone medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Preset != "medieval" || doc.Finish != "weathered" ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMedieval)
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

	// Plain text run for electric preset.
	outElectric := filepath.Join(dir, "electric.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "grindstone",
		"-preset", "electric",
		"-trough=false",
		"-out", outElectric,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgrindstone electric exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outElectric) || !strings.Contains(stdout.String(), "preset=electric") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGrindstoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grindstone"},
		{"gen", "mesh", "grindstone", "extra.glb", "-out", outPath},
		{"gen", "mesh", "grindstone", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "grindstone", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "grindstone", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "grindstone", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
