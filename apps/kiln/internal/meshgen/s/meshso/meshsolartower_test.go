package meshso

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

func TestMeshSolarTowerPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"csp", "heliostat", "colony", "parabolic", "beacon", "ruined"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := msltwOptions{
				Preset:  preset,
				Scale:   1.0,
				Mirrors: 10,
				Glow:    true,
				Finish:  "concrete",
				Seed:    42,
			}
			built, rep, err := msltwBuild(opts)
			if err != nil {
				t.Fatalf("msltwBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s: unexpected counts: verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("preset %s: expected HasEmissive=true when Glow=true", preset)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s: expected positive height, got BoundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every part's geometry: finite vertices, unit normals, in-range indices.
			for pi, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s drawable %d: attribute length mismatch pos=%d norm=%d uv=%d",
							preset, pi, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s: indices not multiple of 3: %d", preset, len(part.Mesh.Indices))
					}
					for vi, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s: non-finite vertex at %d: %+v", preset, vi, p)
						}
					}
					for ni, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s: non-unit normal at %d: %+v (len=%v)", preset, ni, n, l)
						}
					}
					for ii, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s: index %d out of range (%d >= %d)", preset, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSolarTowerFinishesGlowScaleAndDeterminism(t *testing.T) {
	finishes := []string{"concrete", "steel", "mars", "rusted", "scifi"}
	for _, finish := range finishes {
		_, rep, err := msltwBuild(msltwOptions{
			Preset:  "csp",
			Scale:   1.0,
			Mirrors: 8,
			Glow:    true,
			Finish:  finish,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish || rep.Submeshes < 5 {
			t.Fatalf("finish %s: unexpected report %+v", finish, rep)
		}
	}

	// Glow=false disables emissive.
	_, repNoGlow, err := msltwBuild(msltwOptions{
		Preset:  "beacon",
		Scale:   1.0,
		Mirrors: 6,
		Glow:    false,
		Finish:  "scifi",
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("no-glow build: %v", err)
	}
	if repNoGlow.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Glow=false")
	}

	// Scale doubles bounding height.
	_, rep1, err := msltwBuild(msltwOptions{Preset: "colony", Scale: 1.0, Mirrors: 8, Glow: true, Finish: "mars", Seed: 11})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := msltwBuild(msltwOptions{Preset: "colony", Scale: 2.5, Mirrors: 8, Glow: true, Finish: "mars", Seed: 11})
	if err != nil {
		t.Fatalf("scale 2.5: %v", err)
	}
	ratio := rep2.BoundsMax[1] / rep1.BoundsMax[1]
	if math.Abs(ratio-2.5) > 1e-3 {
		t.Fatalf("expected height scale ratio 2.5, got %v (h1=%v, h2=%v)", ratio, rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Mirrors count changes geometry count.
	_, repMinM, err := msltwBuild(msltwOptions{Preset: "heliostat", Scale: 1.0, Mirrors: 4, Glow: true, Finish: "steel", Seed: 5})
	if err != nil {
		t.Fatalf("mirrors 4: %v", err)
	}
	_, repMaxM, err := msltwBuild(msltwOptions{Preset: "heliostat", Scale: 1.0, Mirrors: 16, Glow: true, Finish: "steel", Seed: 5})
	if err != nil {
		t.Fatalf("mirrors 16: %v", err)
	}
	if repMaxM.Triangles <= repMinM.Triangles {
		t.Fatalf("expected more triangles for 16 mirrors (%d) than 4 mirrors (%d)", repMaxM.Triangles, repMinM.Triangles)
	}

	// Byte-for-byte determinism across repeated GLB writes.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := msltwOptions{Preset: "ruined", Scale: 1.2, Mirrors: 12, Glow: true, Finish: "rusted", Seed: 99}
	if _, err := msltwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msltwWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshSolarTowerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCSP := filepath.Join(dir, "csp.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "solartower",
		"-preset", "csp",
		"-scale", "1.5",
		"-mirrors", "14",
		"-glow=true",
		"-finish", "concrete",
		"-seed", "7",
		"-json",
		"-out", outCSP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolartower csp exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msltwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCSP ||
		doc.Preset != "csp" || doc.Finish != "concrete" || doc.Mirrors != 14 ||
		!doc.Glow || !doc.HasEmissive || doc.Seed != 7 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCSP)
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

	// Plain text run for parabolic preset without glow.
	outParabolic := filepath.Join(dir, "parabolic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "solartower",
		"-preset", "parabolic",
		"-finish", "steel",
		"-mirrors", "9",
		"-glow=false",
		"-out", outParabolic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolartower parabolic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outParabolic) ||
		!strings.Contains(stdout.String(), "preset=parabolic") ||
		!strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSolarTowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "solartower"},
		{"gen", "mesh", "solartower", "extra.glb", "-out", outPath},
		{"gen", "mesh", "solartower", "-preset", "nuclear", "-out", outPath},
		{"gen", "mesh", "solartower", "-finish", "wood", "-out", outPath},
		{"gen", "mesh", "solartower", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "solartower", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "solartower", "-mirrors", "3", "-out", outPath},
		{"gen", "mesh", "solartower", "-mirrors", "17", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
