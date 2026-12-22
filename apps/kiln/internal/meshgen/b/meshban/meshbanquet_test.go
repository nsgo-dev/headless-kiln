package meshban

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

func TestMeshBanquetAllPresetsJSON(t *testing.T) {
	presets := []struct {
		name       string
		wantFinish string
		minSubmesh int
	}{
		{"royal", "royal", 6},
		{"viking", "viking", 6},
		{"tavern", "rustic", 6},
		{"gothic", "gothic", 6},
		{"outdoor", "oak", 6},
		{"round", "oak", 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "banquet",
				"-out", outPath,
				"-preset", tc.name,
				"-seats", "8",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbanquet %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbnqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish {
				t.Fatalf("preset=%q finish=%q, want %q/%q", doc.Preset, doc.Finish, tc.name, tc.wantFinish)
			}
			if doc.Seats != 8 || !doc.Feast || !doc.Candles || !doc.Cloth {
				t.Fatalf("unexpected flags in report: %+v", doc.mbnqReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh {
				t.Fatalf("unexpected counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if !doc.HasEmissive {
				t.Fatalf("expected emissive candle flames when -candles=true")
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("BoundsMax[1] = %v, want > 0.8", doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Submeshes {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshBanquetMeshValidity(t *testing.T) {
	for _, preset := range []string{"royal", "viking", "tavern", "gothic", "outdoor", "round"} {
		built, rep, err := mbnqBuild(mbnqOptions{
			Preset:  preset,
			Scale:   1.0,
			Seats:   8,
			Feast:   true,
			Candles: true,
			Cloth:   true,
			Seed:    42,
		})
		if err != nil {
			t.Fatalf("mbnqBuild(%s): %v", preset, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
			t.Fatalf("%s: unexpected drawable/part layout", preset)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid mesh counts pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s/%s: mismatched attribute lengths", preset, part.Material.Name)
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", preset, part.Material.Name, i, p)
				}
			}
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: %+v (len=%v)", preset, part.Material.Name, i, n, l)
				}
			}
			nVerts := uint32(len(m.Positions))
			for _, idx := range m.Indices {
				if idx >= nVerts {
					t.Fatalf("%s/%s: index %d out of range [0, %d)", preset, part.Material.Name, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshBanquetFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Verify all explicit finishes work and plain-text output prints summary.
	for _, finish := range []string{"royal", "oak", "viking", "gothic", "rustic"} {
		outPath := filepath.Join(dir, "finish_"+finish+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "banquet",
			"-out", outPath,
			"-preset", "royal",
			"-finish", finish,
			"-seats", "6",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) {
			t.Fatalf("plain output missing finish=%s: %q", finish, stdout.String())
		}
	}

	// Verify -feast=false, -candles=false, -cloth=false reduce submeshes and disable emissive.
	_, bareRep, err := mbnqBuild(mbnqOptions{
		Preset:  "royal",
		Scale:   1.0,
		Seats:   6,
		Feast:   false,
		Candles: false,
		Cloth:   false,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when candles=false")
	}
	if bareRep.Submeshes >= 5 {
		t.Fatalf("expected fewer submeshes without feast/candles/cloth, got %d (%v)", bareRep.Submeshes, bareRep.Materials)
	}

	// Verify -seats scales vertex count and -scale scales bounds.
	_, rep4, err := mbnqBuild(mbnqOptions{Preset: "round", Scale: 1.0, Seats: 4, Feast: true, Candles: true, Cloth: true, Seed: 1})
	if err != nil {
		t.Fatalf("seats=4 build: %v", err)
	}
	_, rep12, err := mbnqBuild(mbnqOptions{Preset: "round", Scale: 1.0, Seats: 12, Feast: true, Candles: true, Cloth: true, Seed: 1})
	if err != nil {
		t.Fatalf("seats=12 build: %v", err)
	}
	if rep12.Vertices <= rep4.Vertices {
		t.Fatalf("expected 12 seats (%d verts) > 4 seats (%d verts)", rep12.Vertices, rep4.Vertices)
	}

	_, repScaled, err := mbnqBuild(mbnqOptions{Preset: "round", Scale: 2.0, Seats: 4, Feast: true, Candles: true, Cloth: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale=2 build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-rep4.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scaled maxY = %v, want ~%v", repScaled.BoundsMax[1], rep4.BoundsMax[1]*2.0)
	}
}

func TestMeshBanquetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "banquet", "-out", outA, "-preset", "tavern", "-seats", "6", "-seed", "12345"}
	argsB := []string{"gen", "mesh", "banquet", "-out", outB, "-preset", "tavern", "-seats", "6", "-seed", "12345"}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected byte-identical GLBs for same seed, sizes %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshBanquetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "banquet"}},
		{"extra_arg", []string{"gen", "mesh", "banquet", "-out", outPath, "extra"}},
		{"bad_preset", []string{"gen", "mesh", "banquet", "-out", outPath, "-preset", "unknown"}},
		{"bad_finish", []string{"gen", "mesh", "banquet", "-out", outPath, "-finish", "plastic"}},
		{"scale_zero", []string{"gen", "mesh", "banquet", "-out", outPath, "-scale", "0"}},
		{"scale_neg", []string{"gen", "mesh", "banquet", "-out", outPath, "-scale", "-1"}},
		{"scale_huge", []string{"gen", "mesh", "banquet", "-out", outPath, "-scale", "11"}},
		{"seats_low", []string{"gen", "mesh", "banquet", "-out", outPath, "-seats", "3"}},
		{"seats_high", []string{"gen", "mesh", "banquet", "-out", outPath, "-seats", "13"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
