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

func TestMeshMinePresetsAndMeshValidity(t *testing.T) {
	presets := []string{"naval", "antitank", "claymore", "bouncing", "proximity", "space"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mminBuild(mminOptions{
				Preset: preset,
				Scale:  1.0,
				Horns:  10,
				Armed:  true,
				Chain:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mminBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected non-empty mesh, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Materials < 4 || rep.Submeshes != rep.Materials {
				t.Fatalf("%s: expected >= 4 materials, got mats=%d submeshes=%d", preset, rep.Materials, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded on y=0, got boundsMinY=%f", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.05 {
				t.Fatalf("%s: expected positive height, got boundsMaxY=%f", preset, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s/%s: invalid vertex/index counts (%d/%d)", preset, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s/%s: mismatched attribute lengths", preset, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if !mminIsFinite(float64(pos.X)) || !mminIsFinite(float64(pos.Y)) || !mminIsFinite(float64(pos.Z)) {
							t.Fatalf("%s/%s: non-finite position at %d", preset, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s/%s: non-unit normal at %d: len=%f", preset, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s/%s: out-of-range index %d >= %d", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshMineFlagsAndFinishes(t *testing.T) {
	// Scale factor doubles dimensions while staying grounded at y=0.
	_, rep1, err := mminBuild(mminOptions{Preset: "antitank", Scale: 1.0, Horns: 10, Armed: true, Chain: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mminBuild(mminOptions{Preset: "antitank", Scale: 2.5, Horns: 10, Armed: true, Chain: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.5: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMinY=%f", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.5, rep2.BoundsMax[1])
	}

	// Horns count affects naval and space geometry.
	for _, preset := range []string{"naval", "space"} {
		_, r6, err := mminBuild(mminOptions{Preset: preset, Scale: 1.0, Horns: 6, Armed: true, Chain: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s horns=6: %v", preset, err)
		}
		_, r18, err := mminBuild(mminOptions{Preset: preset, Scale: 1.0, Horns: 18, Armed: true, Chain: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s horns=18: %v", preset, err)
		}
		if r18.Triangles <= r6.Triangles {
			t.Fatalf("%s: expected more triangles with 18 horns (%d) than 6 horns (%d)", preset, r18.Triangles, r6.Triangles)
		}
	}

	// Armed flag toggles emissive material slot.
	_, armedRep, err := mminBuild(mminOptions{Preset: "proximity", Scale: 1.0, Horns: 10, Armed: true, Chain: false, Seed: 5})
	if err != nil {
		t.Fatalf("armed=true: %v", err)
	}
	_, disarmedRep, err := mminBuild(mminOptions{Preset: "proximity", Scale: 1.0, Horns: 10, Armed: false, Chain: false, Seed: 5})
	if err != nil {
		t.Fatalf("armed=false: %v", err)
	}
	if armedRep.Materials != disarmedRep.Materials+1 {
		t.Fatalf("expected armed to add emissive material: armed=%d disarmed=%d", armedRep.Materials, disarmedRep.Materials)
	}

	// Chain flag adds mooring chain and seabed anchor height on naval preset.
	_, chainedRep, err := mminBuild(mminOptions{Preset: "naval", Scale: 1.0, Horns: 10, Armed: true, Chain: true, Seed: 2})
	if err != nil {
		t.Fatalf("chain=true: %v", err)
	}
	_, unchainedRep, err := mminBuild(mminOptions{Preset: "naval", Scale: 1.0, Horns: 10, Armed: true, Chain: false, Seed: 2})
	if err != nil {
		t.Fatalf("chain=false: %v", err)
	}
	if chainedRep.BoundsMax[1] <= unchainedRep.BoundsMax[1] || chainedRep.Triangles <= unchainedRep.Triangles {
		t.Fatalf("expected chain=true to increase height/tris: chained=(h=%.2f,t=%d) unchained=(h=%.2f,t=%d)",
			chainedRep.BoundsMax[1], chainedRep.Triangles, unchainedRep.BoundsMax[1], unchainedRep.Triangles)
	}

	// All finishes succeed.
	for _, finish := range []string{"olive", "rusted", "naval", "tactical", "scifi"} {
		_, rep, err := mminBuild(mminOptions{Preset: "claymore", Finish: finish, Scale: 1.0, Horns: 10, Armed: true, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("expected finish %q, got %q", finish, rep.Finish)
		}
	}
}

func TestMeshMineDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mminOptions{
		Preset: "naval",
		Finish: "rusted",
		Scale:  1.2,
		Horns:  12,
		Armed:  true,
		Chain:  true,
		Seed:   99,
	}
	if _, err := mminWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mminWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(a), len(b))
	}
}

func TestMeshMineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNaval := filepath.Join(dir, "naval.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mine",
		"-preset", "naval",
		"-finish", "rusted",
		"-scale", "1.5",
		"-horns", "14",
		"-armed=true",
		"-chain=true",
		"-seed", "7",
		"-json",
		"-out", outNaval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmine naval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mminResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNaval ||
		doc.Preset != "naval" || doc.Finish != "rusted" || doc.Horns != 14 ||
		!doc.Armed || !doc.Chain || doc.Materials != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outNaval)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for space preset.
	outSpace := filepath.Join(dir, "space.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mine",
		"-preset", "space",
		"-horns", "8",
		"-armed=false",
		"-out", outSpace,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmine space exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpace) || !strings.Contains(stdout.String(), "preset=space") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mine"},
		{"gen", "mesh", "mine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "mine", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "mine", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "mine", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "mine", "-horns", "5", "-out", outPath},
		{"gen", "mesh", "mine", "-horns", "19", "-out", outPath},
		{"gen", "mesh", "mine", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
