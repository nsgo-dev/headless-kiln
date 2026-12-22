package meshbam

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

func TestMeshBambooFenceAllPresetsAndFinishes(t *testing.T) {
	presets := []string{
		mbmfPresetKenninji,
		mbmfPresetYotsume,
		mbmfPresetGate,
		mbmfPresetPalisade,
		mbmfPresetCorner,
		mbmfPresetRoof,
	}
	finishes := []string{
		mbmfFinishFresh,
		mbmfFinishAged,
		mbmfFinishCharred,
		mbmfFinishGolden,
		mbmfFinishMossy,
	}

	dir := t.TempDir()
	for i, preset := range presets {
		finish := finishes[i%len(finishes)]
		outPath := filepath.Join(dir, preset+".glb")

		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "bamboofence",
			"-out", outPath,
			"-preset", preset,
			"-finish", finish,
			"-knots=true",
			"-seed", "42",
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("preset=%s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
		}

		var doc mbmfResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset=%s unmarshal json: %v\n%s", preset, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
			doc.Preset != preset || doc.Finish != finish || !doc.Knots ||
			doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 5 {
			t.Fatalf("preset=%s unexpected doc: %+v", preset, doc)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset=%s not grounded at Y=0: boundsMin=%v", preset, doc.BoundsMin)
		}
		if doc.BoundsMax[1] <= 0.5 {
			t.Fatalf("preset=%s unexpectedly flat: boundsMax=%v", preset, doc.BoundsMax)
		}

		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("preset=%s read glb: %v", preset, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("preset=%s gltf.Load failed: %v", preset, err)
		}
		if len(g.Materials) != 5 {
			t.Fatalf("preset=%s expected 5 materials in GLB, got %d", preset, len(g.Materials))
		}
		mbmfAssertValidBuiltMesh(t, preset, mbmfOptions{
			preset: preset,
			finish: finish,
			scale:  1.0,
			knots:  true,
			seed:   42,
		})
	}
}

func TestMeshBambooFenceFlagsAndScale(t *testing.T) {
	dir := t.TempDir()
	outNoKnots := filepath.Join(dir, "noknots.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "bamboofence",
		"-out", outNoKnots,
		"-preset", "kenninji",
		"-finish", "golden",
		"-length", "3.0",
		"-fence-height", "2.0",
		"-scale", "1.5",
		"-knots=false",
		"-seed", "9",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("no-knots run exit %d, stderr=%s", code, stderr.String())
	}

	var doc mbmfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Knots || doc.Submeshes != 4 {
		t.Fatalf("expected knots=false and 4 submeshes, got knots=%t submeshes=%d", doc.Knots, doc.Submeshes)
	}
	if math.Abs(doc.Length-4.5) > 1e-4 || math.Abs(doc.FenceHeight-3.0) > 1e-4 {
		t.Fatalf("unexpected scaled dimensions: length=%v height=%v", doc.Length, doc.FenceHeight)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}
	// Height should be close to scaled fenceHeight (3.0m).
	if doc.BoundsMax[1] < 2.8 || doc.BoundsMax[1] > 3.5 {
		t.Fatalf("unexpected scaled Y max: %v", doc.BoundsMax[1])
	}

	// Plain text output check.
	outPlain := filepath.Join(dir, "plain.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "bamboofence",
		"-out", outPlain,
		"-preset", "roof",
		"-finish", "mossy",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=roof") ||
		!strings.Contains(stdout.String(), "finish=mossy") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBambooFenceDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mbmfOptions{
		preset:      mbmfPresetPalisade,
		finish:      mbmfFinishAged,
		scale:       1.0,
		length:      2.6,
		fenceHeight: 2.3,
		knots:       true,
		seed:        12345,
	}
	if _, err := mbmfWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbmfWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("same seed produced non-deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Different seed should vary the palisade culms.
	outC := filepath.Join(dir, "c.glb")
	opts.seed = 99999
	if _, err := mbmfWriteGLB(outC, opts); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical palisade GLB bytes")
	}
}

func TestMeshBambooFenceCornerGeometry(t *testing.T) {
	built, rep, err := mbmfBuildScene(mbmfOptions{
		preset:      mbmfPresetCorner,
		finish:      mbmfFinishCharred,
		scale:       1.0,
		length:      2.0,
		fenceHeight: 1.8,
		knots:       true,
		seed:        7,
	})
	if err != nil {
		t.Fatalf("build corner: %v", err)
	}
	if built == nil || len(built.Drawables) != 1 {
		t.Fatalf("expected 1 drawable")
	}
	// Corner has wings along both +X and +Z, so both X and Z extents must exceed 1.8m.
	extentX := rep.BoundsMax[0] - rep.BoundsMin[0]
	extentZ := rep.BoundsMax[2] - rep.BoundsMin[2]
	if extentX < 1.8 || extentZ < 1.8 {
		t.Fatalf("corner should span both X and Z (~2m), got extentX=%.3f extentZ=%.3f", extentX, extentZ)
	}
}

func TestMeshBambooFenceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bamboofence"},
		{"gen", "mesh", "bamboofence", "extra.glb", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-length", "0.2", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-length", "25", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-fence-height", "0.1", "-out", outPath},
		{"gen", "mesh", "bamboofence", "-fence-height", "9.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mbmfAssertValidBuiltMesh(t *testing.T, label string, opts mbmfOptions) {
	t.Helper()
	built, _, err := mbmfBuildScene(opts)
	if err != nil {
		t.Fatalf("%s: build failed: %v", label, err)
	}
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s has empty geometry", label, p.Material.Name)
			}
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s index count not divisible by 3: %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
					math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
					math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %s vertex %d has non-finite position %v", label, p.Material.Name, i, pos)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || l < 0.9 || l > 1.1 {
					t.Fatalf("%s part %s vertex %d has non-unit normal %v (len=%v)", label, p.Material.Name, i, n, l)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s index[%d]=%d out of range [0,%d)", label, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}
