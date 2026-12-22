package meshta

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

func TestMeshTaikoAllPresetsAndFinishes(t *testing.T) {
	presets := []string{
		mtkoPresetOdaiko,
		mtkoPresetNagado,
		mtkoPresetShime,
		mtkoPresetWar,
		mtkoPresetEnsemble,
		mtkoPresetFestival,
	}
	finishes := []string{
		mtkoFinishKeyaki,
		mtkoFinishCrimson,
		mtkoFinishBlack,
		mtkoFinishAged,
		mtkoFinishFestival,
	}

	dir := t.TempDir()
	for idx, preset := range presets {
		finish := finishes[idx%len(finishes)]
		t.Run(preset+"_"+finish, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+"_"+finish+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "taiko",
				"-preset", preset,
				"-finish", finish,
				"-scale", "1.2",
				"-sticks",
				"-studs", "28",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtaiko %s/%s exit %d, stderr=%s stdout=%s", preset, finish, code, stderr.String(), stdout.String())
			}

			var doc mtkoResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Finish != finish || !doc.Sticks ||
				doc.Studs != 28 || doc.Seed != 42 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("unexpected report: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("expected positive height, got boundsMax=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshTaikoMeshValidityAndFlags(t *testing.T) {
	// Verify sticks=false omits taiko_bachi and produces fewer vertices than sticks=true.
	withSticks, repWith, err := mtkoBuild(mtkoOptions{
		Preset: mtkoPresetOdaiko,
		Finish: mtkoFinishKeyaki,
		Scale:  1.0,
		Sticks: true,
		Studs:  24,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mtkoBuild with sticks: %v", err)
	}
	noSticks, repNo, err := mtkoBuild(mtkoOptions{
		Preset: mtkoPresetOdaiko,
		Finish: mtkoFinishKeyaki,
		Scale:  1.0,
		Sticks: false,
		Studs:  24,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mtkoBuild without sticks: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices {
		t.Fatalf("expected sticks=true (%d) > sticks=false (%d) vertices", repWith.Vertices, repNo.Vertices)
	}
	if repWith.Submeshes != repNo.Submeshes+1 {
		t.Fatalf("expected sticks=true to add 1 submesh, got with=%d without=%d", repWith.Submeshes, repNo.Submeshes)
	}

	// Verify studs count affects vertex count.
	_, repLowStuds, err := mtkoBuild(mtkoOptions{
		Preset: mtkoPresetNagado,
		Finish: mtkoFinishCrimson,
		Scale:  1.0,
		Sticks: true,
		Studs:  16,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mtkoBuild low studs: %v", err)
	}
	_, repHighStuds, err := mtkoBuild(mtkoOptions{
		Preset: mtkoPresetNagado,
		Finish: mtkoFinishCrimson,
		Scale:  1.0,
		Sticks: true,
		Studs:  40,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mtkoBuild high studs: %v", err)
	}
	if repHighStuds.Vertices <= repLowStuds.Vertices {
		t.Fatalf("expected studs=40 (%d) > studs=16 (%d) vertices", repHighStuds.Vertices, repLowStuds.Vertices)
	}

	// Verify scale linearly scales height while staying grounded at y=0.
	_, repScaled, err := mtkoBuild(mtkoOptions{
		Preset: mtkoPresetOdaiko,
		Finish: mtkoFinishKeyaki,
		Scale:  2.0,
		Sticks: true,
		Studs:  24,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mtkoBuild scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMin=%v", repScaled.BoundsMin)
	}
	if math.Abs(repScaled.BoundsMax[1]-repWith.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", repWith.BoundsMax[1]*2.0, repScaled.BoundsMax[1])
	}

	// Validate finite positions, unit normals, valid UVs, and in-range indices across both builds.
	for _, built := range []struct {
		name string
		obj  *scenemodel.Built
	}{
		{"withSticks", withSticks},
		{"noSticks", noSticks},
	} {
		for _, d := range built.obj.Drawables {
			for _, p := range d.Parts {
				nVerts := uint32(len(p.Mesh.Positions))
				if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s: invalid mesh part %s: verts=%d indices=%d", built.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
				}
				if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s: attribute length mismatch on %s", built.name, p.Material.Name)
				}
				for i, pos := range p.Mesh.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
						math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("%s: non-finite position at %s[%d]: %v", built.name, p.Material.Name, i, pos)
					}
					n := p.Mesh.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("%s: non-unit normal at %s[%d]: len=%v", built.name, p.Material.Name, i, nl)
					}
				}
				for i, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s: index out of range at %s[%d]: %d >= %d", built.name, p.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshTaikoDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtkoOptions{
		Preset: mtkoPresetFestival,
		Finish: mtkoFinishFestival,
		Scale:  1.0,
		Sticks: true,
		Studs:  24,
		Seed:   99,
	}
	if _, err := mtkoWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtkoWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}
}

func TestMeshTaikoPlainOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "taiko",
		"-preset", "war",
		"-finish", "black",
		"-studs", "20",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtaiko plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset=war") || !strings.Contains(stdout.String(), "finish=black") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"gen", "mesh", "taiko"},
		{"gen", "mesh", "taiko", "extra.glb", "-out", outPath},
		{"gen", "mesh", "taiko", "-preset", "bogus", "-out", outPath},
		{"gen", "mesh", "taiko", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "taiko", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "taiko", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "taiko", "-scale", "20", "-out", outPath},
		{"gen", "mesh", "taiko", "-studs", "15", "-out", outPath},
		{"gen", "mesh", "taiko", "-studs", "41", "-out", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
