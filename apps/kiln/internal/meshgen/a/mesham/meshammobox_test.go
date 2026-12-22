package mesham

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

func TestMeshAmmoBoxPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"can", "crate", "open", "belted", "scifi", "stack"}
	for _, preset := range presets {
		for _, openLid := range []bool{false, true} {
			opts := mamoOptions{
				Preset: preset,
				Scale:  1.0,
				Open:   openLid,
				Rounds: 12,
				Seed:   42,
			}
			built, rep, err := mamoBuildScene(opts)
			if err != nil {
				t.Fatalf("preset=%s open=%t: mamoBuildScene failed: %v", preset, openLid, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset=%s open=%t: unexpected counts: %+v", preset, openLid, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset=%s open=%t: expected grounded minY=0, got %v", preset, openLid, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("preset=%s open=%t: unexpected height maxY=%v", preset, openLid, rep.BoundsMax[1])
			}
			if preset == "open" && !rep.Open {
				t.Fatalf("preset=open must report open=true")
			}

			// Verify every vertex, normal, UV, and triangle index across all parts.
			for pi, d := range built.Drawables {
				for si, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset=%s part[%d][%d]: invalid mesh counts verts=%d indices=%d", preset, pi, si, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("preset=%s part[%d][%d]: mismatched attribute lengths", preset, pi, si)
					}
					for vi, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset=%s part[%d][%d] vert %d non-finite position: %v", preset, pi, si, vi, p)
						}
					}
					for vi, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset=%s part[%d][%d] vert %d non-unit normal len=%v (%v)", preset, pi, si, vi, l, n)
						}
					}
					for ii, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset=%s part[%d][%d] index[%d]=%d out of range (%d)", preset, pi, si, ii, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshAmmoBoxDeterminismAndScale(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mamoOptions{
		Preset: "stack",
		Scale:  1.0,
		Open:   true,
		Rounds: 18,
		Finish: "tan",
		Seed:   777,
	}
	repA, err := mamoWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mamoWriteGLB(outB, opts)
	if err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	// Verify uniform scaling doubles height cleanly while staying grounded on y=0.
	scaledOpts := opts
	scaledOpts.Scale = 2.5
	_, repScaled, err := mamoBuildScene(scaledOpts)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled minY expected 0, got %v", repScaled.BoundsMin[1])
	}
	wantH := repA.BoundsMax[1] * 2.5
	if math.Abs(repScaled.BoundsMax[1]-wantH) > 1e-3 {
		t.Fatalf("scaled maxY=%v, want %v", repScaled.BoundsMax[1], wantH)
	}

	// Verify -rounds 0 vs -rounds 24 changes vertex count on belted preset.
	_, repZero, err := mamoBuildScene(mamoOptions{Preset: "belted", Scale: 1, Rounds: 0, Seed: 1})
	if err != nil {
		t.Fatalf("belted 0 rounds: %v", err)
	}
	_, repFull, err := mamoBuildScene(mamoOptions{Preset: "belted", Scale: 1, Rounds: 24, Seed: 1})
	if err != nil {
		t.Fatalf("belted 24 rounds: %v", err)
	}
	if repFull.Vertices <= repZero.Vertices {
		t.Fatalf("expected 24 rounds (%d verts) > 0 rounds (%d verts)", repFull.Vertices, repZero.Vertices)
	}
}

func TestMeshAmmoBoxCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run with scifi preset and open plasma cell bay.
	outSciFi := filepath.Join(dir, "scifi.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ammobox",
		"-preset", "scifi",
		"-finish", "scifi",
		"-scale", "1.2",
		"-open",
		"-rounds", "16",
		"-seed", "9",
		"-json",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshammobox scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mamoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Preset != "scifi" || doc.Finish != "scifi" || !doc.Open ||
		doc.Rounds != 16 || doc.Seed != 9 || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outSciFi)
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

	// Plain text runs across finishes and presets.
	finishes := []string{"olive", "tan", "wood", "black", "scifi"}
	for i, fin := range finishes {
		outPath := filepath.Join(dir, fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "ammobox",
			"-preset", "can",
			"-finish", fin,
			"-rounds", "6",
			"-seed", "3",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s (#%d) exit %d, stderr=%s", fin, i, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "finish="+fin) {
			t.Fatalf("unexpected plain stdout for %s: %q", fin, stdout.String())
		}
	}
}

func TestMeshAmmoBoxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ammobox"},
		{"gen", "mesh", "ammobox", "extra.glb", "-out", outPath},
		{"gen", "mesh", "ammobox", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "ammobox", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "ammobox", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "ammobox", "-rounds", "-1", "-out", outPath},
		{"gen", "mesh", "ammobox", "-rounds", "25", "-out", outPath},
		{"gen", "mesh", "ammobox", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
