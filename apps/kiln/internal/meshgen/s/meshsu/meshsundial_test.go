package meshsu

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

func TestMeshSundialAllPresetsValid(t *testing.T) {
	presets := []string{"garden", "armillary", "roman", "ancient", "plaza", "puzzle"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := msndOptions{
				Preset:   preset,
				Scale:    1.0,
				Latitude: 45.0,
				Steps:    2,
				Moss:     false,
				Finish:   "stone",
				Seed:     7,
			}
			built, rep, err := msndBuildSundial(opts)
			if err != nil {
				t.Fatalf("msndBuildSundial(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty mesh: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			minSubs := 3
			if preset == "puzzle" {
				minSubs = 4
			}
			if rep.Submeshes < minSubs {
				t.Fatalf("preset %s: got %d submeshes, want >= %d", preset, rep.Submeshes, minSubs)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every submesh's vertices, normals, UVs, and indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("part %d index count %d not multiple of 3", pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if msndIsBadF32(p.X) || msndIsBadF32(p.Y) || msndIsBadF32(p.Z) {
						t.Fatalf("part %d vert %d has NaN/Inf position %v", pi, vi, p)
					}
					n := m.Normals[vi]
					if msndIsBadF32(n.X) || msndIsBadF32(n.Y) || msndIsBadF32(n.Z) {
						t.Fatalf("part %d vert %d has NaN/Inf normal %v", pi, vi, n)
					}
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("part %d vert %d non-unit normal length %.4f", pi, vi, nLen)
					}
					uv := m.UVs[vi]
					if msndIsBadF32(uv.X) || msndIsBadF32(uv.Y) {
						t.Fatalf("part %d vert %d has NaN/Inf UV %v", pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("part %d index[%d]=%d out of range [0,%d)", pi, ii, idx, nVerts)
					}
				}
			}
		})
	}
}

func msndIsBadF32(v float32) bool {
	f := float64(v)
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func TestMeshSundialFlagsAndFinishes(t *testing.T) {
	// Scale flag scales bounds proportionally and keeps y=0 grounding.
	_, rep1, err := msndBuildSundial(msndOptions{
		Preset: "garden", Scale: 1.0, Latitude: 45, Steps: 2, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := msndBuildSundial(msndOptions{
		Preset: "garden", Scale: 2.5, Latitude: 45, Steps: 2, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("scale 2.5: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled sundial not grounded: %v", rep2.BoundsMin)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.5) > 1e-2 {
		t.Fatalf("scale did not scale height: h1=%.4f h2=%.4f", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Latitude changes gnomon height.
	_, repLowLat, err := msndBuildSundial(msndOptions{
		Preset: "plaza", Scale: 1.0, Latitude: 20, Steps: 2, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("lat 20: %v", err)
	}
	_, repHighLat, err := msndBuildSundial(msndOptions{
		Preset: "plaza", Scale: 1.0, Latitude: 60, Steps: 2, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("lat 60: %v", err)
	}
	if repHighLat.BoundsMax[1] <= repLowLat.BoundsMax[1] {
		t.Fatalf("expected higher latitude to raise gnomon tip: lat20=%.4f lat60=%.4f",
			repLowLat.BoundsMax[1], repHighLat.BoundsMax[1])
	}

	// Steps increases overall pedestal height.
	_, repStep1, err := msndBuildSundial(msndOptions{
		Preset: "garden", Scale: 1.0, Latitude: 45, Steps: 1, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("steps 1: %v", err)
	}
	_, repStep3, err := msndBuildSundial(msndOptions{
		Preset: "garden", Scale: 1.0, Latitude: 45, Steps: 3, Finish: "stone", Seed: 1,
	})
	if err != nil {
		t.Fatalf("steps 3: %v", err)
	}
	if repStep3.BoundsMax[1] <= repStep1.BoundsMax[1] {
		t.Fatalf("expected 3 steps taller than 1 step: s1=%.4f s3=%.4f",
			repStep1.BoundsMax[1], repStep3.BoundsMax[1])
	}

	// Moss flag adds sundial_moss submesh and vertices.
	_, repNoMoss, err := msndBuildSundial(msndOptions{
		Preset: "ancient", Scale: 1.0, Latitude: 45, Steps: 2, Moss: false, Finish: "stone", Seed: 3,
	})
	if err != nil {
		t.Fatalf("no moss: %v", err)
	}
	_, repMoss, err := msndBuildSundial(msndOptions{
		Preset: "ancient", Scale: 1.0, Latitude: 45, Steps: 2, Moss: true, Finish: "stone", Seed: 3,
	})
	if err != nil {
		t.Fatalf("with moss: %v", err)
	}
	if repMoss.Submeshes != repNoMoss.Submeshes+1 {
		t.Fatalf("expected +1 moss submesh: noMoss=%d moss=%d", repNoMoss.Submeshes, repMoss.Submeshes)
	}
	if repMoss.Vertices <= repNoMoss.Vertices {
		t.Fatalf("expected moss to add vertices: noMoss=%d moss=%d", repNoMoss.Vertices, repMoss.Vertices)
	}

	// All 5 finishes build cleanly and produce distinct base colors.
	finishes := []string{"stone", "marble", "verdigris", "bronze", "sandstone"}
	seenColors := make(map[[3]float32]string)
	for _, fin := range finishes {
		built, _, err := msndBuildSundial(msndOptions{
			Preset: "garden", Scale: 1.0, Latitude: 45, Steps: 2, Finish: fin, Seed: 1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		mat := built.Drawables[0].Parts[0].Material
		key := [3]float32{mat.BaseColor.X, mat.BaseColor.Y, mat.BaseColor.Z}
		if prev, ok := seenColors[key]; ok {
			t.Fatalf("finish %s collided with %s pedestal color %v", fin, prev, key)
		}
		seenColors[key] = fin
	}
}

func TestMeshSundialDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msndOptions{
		Preset:   "puzzle",
		Scale:    1.2,
		Latitude: 38.5,
		Steps:    3,
		Moss:     true,
		Finish:   "bronze",
		Seed:     42,
	}
	if _, err := msndWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msndWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Different seed changes output for puzzle/moss.
	outC := filepath.Join(dir, "c.glb")
	opts.Seed = 99
	if _, err := msndWriteGLB(outC, opts); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce different geometry")
	}
}

func TestMeshSundialCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGarden := filepath.Join(dir, "garden.glb")

	// JSON run for garden preset with moss and verdigris finish.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sundial",
		"-preset", "garden",
		"-scale", "1.25",
		"-latitude", "51.5",
		"-steps", "3",
		"-moss",
		"-finish", "verdigris",
		"-seed", "17",
		"-json",
		"-out", outGarden,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsundial garden exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGarden ||
		doc.Preset != "garden" || doc.Finish != "verdigris" || doc.Steps != 3 || !doc.Moss ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGarden)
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

	// Plain text run for puzzle preset.
	outPuzzle := filepath.Join(dir, "puzzle.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sundial",
		"-preset", "puzzle",
		"-latitude", "35",
		"-steps", "2",
		"-finish", "bronze",
		"-out", outPuzzle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsundial puzzle exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPuzzle) ||
		!strings.Contains(stdout.String(), "preset=puzzle") ||
		!strings.Contains(stdout.String(), "finish=bronze") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataPuzzle, err := os.ReadFile(outPuzzle)
	if err != nil {
		t.Fatalf("read puzzle glb: %v", err)
	}
	gPuzzle, err := gltf.Load(dataPuzzle, nil)
	if err != nil {
		t.Fatalf("gltf.Load puzzle failed: %v", err)
	}
	if len(gPuzzle.Materials) != 4 {
		t.Fatalf("expected 4 materials in puzzle GLB, got %d", len(gPuzzle.Materials))
	}
}

func TestMeshSundialCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sundial"},
		{"gen", "mesh", "sundial", "extra.glb", "-out", outPath},
		{"gen", "mesh", "sundial", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "sundial", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "sundial", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "sundial", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "sundial", "-latitude", "10", "-out", outPath},
		{"gen", "mesh", "sundial", "-latitude", "70", "-out", outPath},
		{"gen", "mesh", "sundial", "-steps", "0", "-out", outPath},
		{"gen", "mesh", "sundial", "-steps", "4", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
