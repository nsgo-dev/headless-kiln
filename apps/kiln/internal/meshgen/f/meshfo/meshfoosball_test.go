package meshfo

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

func TestMeshFoosballPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name        string
		wantRods    int
		wantPlayers int
		wantGlass   bool
		wantMats    int
	}{
		{name: "tournament", wantRods: 8, wantPlayers: 22, wantGlass: false, wantMats: 9},
		{name: "pub", wantRods: 8, wantPlayers: 22, wantGlass: true, wantMats: 10},
		{name: "modern", wantRods: 8, wantPlayers: 22, wantGlass: false, wantMats: 10}, // modern has glass side inlays
		{name: "retro", wantRods: 8, wantPlayers: 22, wantGlass: false, wantMats: 9},
		{name: "outdoor", wantRods: 8, wantPlayers: 22, wantGlass: false, wantMats: 9},
		{name: "mini", wantRods: 4, wantPlayers: 12, wantGlass: false, wantMats: 9},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mfsbBuild(mfsbOptions{
				Preset: tc.name,
				Scale:  1.0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfsbBuild(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.name)
			}
			if rep.Rods != tc.wantRods || rep.Players != tc.wantPlayers {
				t.Fatalf("rods/players = %d/%d, want %d/%d", rep.Rods, rep.Players, tc.wantRods, tc.wantPlayers)
			}
			if rep.Glass != tc.wantGlass {
				t.Fatalf("glass = %t, want %t", rep.Glass, tc.wantGlass)
			}
			if rep.Submeshes != tc.wantMats || len(rep.Materials) != tc.wantMats {
				t.Fatalf("submeshes/materials = %d/%d, want %d", rep.Submeshes, len(rep.Materials), tc.wantMats)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded on y=0: boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("unexpected height: boundsMax=%v", rep.BoundsMax)
			}

			// Verify mesh attribute integrity across all parts.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if !mfsbIsFinite(float64(v.X)) || !mfsbIsFinite(float64(v.Y)) || !mfsbIsFinite(float64(v.Z)) {
							t.Fatalf("part %s non-finite vertex %+v", p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						if !mfsbIsFinite(float64(n.X)) || !mfsbIsFinite(float64(n.Y)) || !mfsbIsFinite(float64(n.Z)) {
							t.Fatalf("part %s non-finite normal %+v", p.Material.Name, n)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("part %s index %d out of bounds (nPos=%d)", p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshFoosballFlagsScaleAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "run1.glb")
	out2 := filepath.Join(dir, "run2.glb")
	outSeed := filepath.Join(dir, "seed2.glb")

	opts := mfsbOptions{
		Preset:   "tournament",
		Scale:    1.0,
		Rods:     6,
		Glass:    true,
		GlassSet: true,
		ScoreA:   7,
		ScoreB:   3,
		Finish:   "arcade",
		Seed:     99,
	}
	rep1, err := mfsbWriteGLB(out1, opts)
	if err != nil {
		t.Fatalf("mfsbWriteGLB run1: %v", err)
	}
	rep2, err := mfsbWriteGLB(out2, opts)
	if err != nil {
		t.Fatalf("mfsbWriteGLB run2: %v", err)
	}
	if rep1.Rods != 6 || rep1.Players != 12 || !rep1.Glass || rep1.ScoreA != 7 || rep1.ScoreB != 3 || rep1.Finish != "arcade" {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.Submeshes != 10 {
		t.Fatalf("expected 10 submeshes with -glass, got %d", rep1.Submeshes)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read run1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read run2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}

	// Different seed changes ball / rod pose.
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mfsbWriteGLB(outSeed, optsDiff); err != nil {
		t.Fatalf("mfsbWriteGLB seed2: %v", err)
	}
	bSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(b1, bSeed) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Scale doubles dimensions while keeping table grounded at y=0.
	_, repScaled, err := mfsbBuild(mfsbOptions{
		Preset:   "tournament",
		Scale:    2.0,
		Rods:     6,
		Glass:    true,
		GlassSet: true,
		ScoreA:   7,
		ScoreB:   3,
		Finish:   "arcade",
		Seed:     99,
	})
	if err != nil {
		t.Fatalf("mfsbBuild scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled table not grounded on y=0: %v", repScaled.BoundsMin)
	}
	ratio := repScaled.BoundsMax[1] / rep1.BoundsMax[1]
	if math.Abs(ratio-2.0) > 1e-3 {
		t.Fatalf("expected 2x height scaling, got ratio %.4f", ratio)
	}

	// Pub with explicit -glass=false omits glass material.
	_, repPubNoGlass, err := mfsbBuild(mfsbOptions{
		Preset:   "pub",
		Scale:    1.0,
		Glass:    false,
		GlassSet: true,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("mfsbBuild pub no glass: %v", err)
	}
	if repPubNoGlass.Glass || repPubNoGlass.Submeshes != 9 {
		t.Fatalf("expected pub -glass=false to have 9 submeshes without glass, got glass=%t submeshes=%d", repPubNoGlass.Glass, repPubNoGlass.Submeshes)
	}
}

func TestMeshFoosballCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPub := filepath.Join(dir, "pub.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "foosball",
		"-preset", "pub",
		"-scale", "1.0",
		"-rods", "8",
		"-score-a", "6",
		"-score-b", "4",
		"-finish", "black",
		"-seed", "7",
		"-json",
		"-out", outPub,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoosball pub exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfsbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPub ||
		doc.Preset != "pub" || doc.Rods != 8 || doc.Players != 22 || !doc.Glass ||
		doc.ScoreA != 6 || doc.ScoreB != 4 || doc.Finish != "black" ||
		doc.Submeshes != 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPub)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 10 {
		t.Fatalf("expected 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for mini preset.
	outMini := filepath.Join(dir, "mini.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "foosball",
		"-preset", "mini",
		"-finish", "wood",
		"-out", outMini,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoosball mini exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMini) || !strings.Contains(stdout.String(), "preset=mini") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFoosballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "foosball"},
		{"gen", "mesh", "foosball", "extra.glb", "-out", outPath},
		{"gen", "mesh", "foosball", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "foosball", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "foosball", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "foosball", "-rods", "5", "-out", outPath},
		{"gen", "mesh", "foosball", "-rods", "-2", "-out", outPath},
		{"gen", "mesh", "foosball", "-score-a", "-1", "-out", outPath},
		{"gen", "mesh", "foosball", "-score-a", "11", "-out", outPath},
		{"gen", "mesh", "foosball", "-score-b", "-1", "-out", outPath},
		{"gen", "mesh", "foosball", "-score-b", "11", "-out", outPath},
		{"gen", "mesh", "foosball", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
