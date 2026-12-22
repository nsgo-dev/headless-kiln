package meshcat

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

func TestMeshCatacombsPresetsAndValidity(t *testing.T) {
	presets := []string{
		mctcPresetCorridor,
		mctcPresetOssuary,
		mctcPresetCrossroad,
		mctcPresetSarcophagus,
		mctcPresetStairs,
		mctcPresetCollapsed,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mctcOptions{
				Preset:  preset,
				Scale:   1.0,
				Bays:    2,
				Alcoves: true,
				Gate:    preset == mctcPresetSarcophagus,
				Lit:     true,
				Finish:  mctcFinishLimestone,
				Seed:    42,
			}
			built, rep, err := mctcBuild(opts)
			if err != nil {
				t.Fatalf("mctcBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 4 {
				t.Fatalf("preset %s expected at least 4 material slots, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s too short: maxY=%v", preset, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s index %d out of range %d", preset, p.Material.Name, idx, nPos)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s non-finite vertex at %d: %+v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s non-unit normal at %d: %+v (mag=%v)", preset, p.Material.Name, i, n, mag)
						}
					}
				}
			}
		})
	}
}

func TestMeshCatacombsFlagsAndFinishes(t *testing.T) {
	// Test all finishes produce distinct stone colors.
	finishes := []string{
		mctcFinishLimestone,
		mctcFinishDamp,
		mctcFinishSandstone,
		mctcFinishBasalt,
		mctcFinishMossy,
	}
	seenColors := map[[3]float64]string{}
	for _, fin := range finishes {
		pal := mctcFinishPalette(fin)
		if prev, ok := seenColors[pal.stoneColor]; ok {
			t.Fatalf("finish %s duplicates stone color of %s", fin, prev)
		}
		seenColors[pal.stoneColor] = fin
	}

	// Test bays scaling.
	_, rep1, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 1, Alcoves: true, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build bays=1: %v", err)
	}
	_, rep4, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 4, Alcoves: true, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build bays=4: %v", err)
	}
	if rep4.Vertices <= rep1.Vertices {
		t.Fatalf("expected bays=4 (%d verts) > bays=1 (%d verts)", rep4.Vertices, rep1.Vertices)
	}

	// Test uniform scale doubles height while remaining grounded at y=0.
	_, repScaled, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 2.0, Bays: 1, Alcoves: true, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build scale=2: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: minY=%v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("scale=2 maxY=%v, want %v", repScaled.BoundsMax[1], 2.0*rep1.BoundsMax[1])
	}

	// Test alcoves=false vs true.
	_, repNoAlcoves, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 2, Alcoves: false, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build alcoves=false: %v", err)
	}
	_, repWithAlcoves, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 2, Alcoves: true, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build alcoves=true: %v", err)
	}
	if repWithAlcoves.Vertices <= repNoAlcoves.Vertices {
		t.Fatalf("expected alcoves=true (%d) > alcoves=false (%d)", repWithAlcoves.Vertices, repNoAlcoves.Vertices)
	}

	// Test gate=true adds vertices.
	_, repWithGate, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 2, Alcoves: true, Gate: true, Lit: true, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build gate=true: %v", err)
	}
	if repWithGate.Vertices <= repWithAlcoves.Vertices {
		t.Fatalf("expected gate=true (%d) > gate=false (%d)", repWithGate.Vertices, repWithAlcoves.Vertices)
	}

	// Test lit=false omits flame material.
	_, repUnlit, err := mctcBuild(mctcOptions{Preset: mctcPresetCorridor, Scale: 1, Bays: 2, Alcoves: true, Gate: false, Lit: false, Finish: mctcFinishLimestone, Seed: 1})
	if err != nil {
		t.Fatalf("build lit=false: %v", err)
	}
	for _, m := range repUnlit.Materials {
		if m == "catacombs_flame" {
			t.Fatalf("expected catacombs_flame omitted when lit=false, got %v", repUnlit.Materials)
		}
	}
}

func TestMeshCatacombsDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	optsA := mctcOptions{Preset: mctcPresetCollapsed, Scale: 1.0, Bays: 2, Alcoves: true, Gate: true, Lit: true, Finish: mctcFinishDamp, Seed: 99}
	optsC := optsA
	optsC.Seed = 100

	if _, err := mctcWriteGLB(outA, optsA); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mctcWriteGLB(outB, optsA); err != nil {
		t.Fatalf("write B: %v", err)
	}
	if _, err := mctcWriteGLB(outC, optsC); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected identical GLB bytes for same seed")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshCatacombsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCorridor := filepath.Join(dir, "corridor.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "catacombs",
		"-preset", "corridor",
		"-scale", "1.2",
		"-bays", "3",
		"-alcoves=true",
		"-gate=true",
		"-lit=true",
		"-finish", "damp",
		"-seed", "7",
		"-json",
		"-out", outCorridor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcatacombs corridor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCorridor ||
		doc.Preset != "corridor" || doc.Finish != "damp" || doc.Bays != 3 ||
		!doc.Gate || !doc.Lit || !doc.Alcoves || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCorridor)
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

	// Plain text run for sarcophagus verifies default gate=true behavior.
	outSarc := filepath.Join(dir, "sarcophagus.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "catacombs",
		"-preset", "sarcophagus",
		"-finish", "mossy",
		"-out", outSarc,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcatacombs sarcophagus exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSarc) || !strings.Contains(stdout.String(), "preset=sarcophagus") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Sarcophagus with explicit -gate=false should report gate=false.
	outSarcNoGate := filepath.Join(dir, "sarcophagus_nogate.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "catacombs",
		"-preset", "sarcophagus",
		"-gate=false",
		"-json",
		"-out", outSarcNoGate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcatacombs sarcophagus -gate=false exit %d, stderr=%s", code, stderr.String())
	}
	var docNoGate mctcResult
	if err := json.Unmarshal(stdout.Bytes(), &docNoGate); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if docNoGate.Gate {
		t.Fatalf("expected gate=false when explicitly disabled on sarcophagus")
	}
}

func TestMeshCatacombsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "catacombs"},
		{"gen", "mesh", "catacombs", "extra.glb", "-out", outPath},
		{"gen", "mesh", "catacombs", "-out", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "catacombs", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "catacombs", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "catacombs", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "catacombs", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "catacombs", "-scale", "101", "-out", outPath},
		{"gen", "mesh", "catacombs", "-bays", "0", "-out", outPath},
		{"gen", "mesh", "catacombs", "-bays", "6", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
