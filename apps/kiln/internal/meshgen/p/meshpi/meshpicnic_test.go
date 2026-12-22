package meshpi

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

func TestMeshPicnicAllPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"wood", "umbrella", "concrete", "octagon", "blanket", "steel"}
	heights := make(map[string]float64, len(presets))

	for _, preset := range presets {
		outPath := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "picnic",
			"-preset", preset,
			"-seed", "42",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
		}

		var doc mpcnResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
			t.Fatalf("preset %s: unexpected doc: %+v", preset, doc)
		}
		if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 3 {
			t.Fatalf("preset %s: expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d",
				preset, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s: expected grounded boundsMin.Y=0, got %v", preset, doc.BoundsMin)
		}
		if doc.BoundsMax[1] <= 0.1 {
			t.Fatalf("preset %s: expected positive height, got %v", preset, doc.BoundsMax)
		}
		heights[preset] = doc.BoundsMax[1]

		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("preset %s: read glb: %v", preset, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
		}
		if len(g.Materials) != doc.Submeshes {
			t.Fatalf("preset %s: expected %d materials in GLB, got %d", preset, doc.Submeshes, len(g.Materials))
		}

		// Verify mesh geometry integrity via mpcnBuild.
		built, _, err := mpcnBuild(mpcnOptions{
			preset:   preset,
			scale:    1.0,
			umbrella: doc.Umbrella,
			basket:   doc.Basket,
			cloth:    doc.Cloth,
			finish:   doc.Finish,
			seed:     42,
		})
		if err != nil {
			t.Fatalf("preset %s: mpcnBuild failed: %v", preset, err)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("preset %s: invalid mesh counts pos=%d idx=%d", preset, len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("preset %s: attribute length mismatch pos=%d norm=%d uv=%d", preset, len(m.Positions), len(m.Normals), len(m.UVs))
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("preset %s: non-finite vertex at %d: %+v", preset, i, p)
				}
				n := m.Normals[i]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("preset %s: non-unit normal at %d: len=%v", preset, i, nl)
				}
			}
			for _, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("preset %s: index %d out of bounds (%d)", preset, idx, len(m.Positions))
				}
			}
		}
	}

	if heights["umbrella"] <= heights["wood"]+1.0 {
		t.Fatalf("expected umbrella preset (%.2f) to be substantially taller than wood preset (%.2f)",
			heights["umbrella"], heights["wood"])
	}
}

func TestMeshPicnicFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Full wood table with cloth, basket, umbrella, custom scale, and painted finish.
	outFull := filepath.Join(dir, "wood_full.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "picnic",
		"-preset", "wood",
		"-finish", "painted",
		"-scale", "1.5",
		"-umbrella",
		"-basket",
		"-cloth",
		"-seed", "19",
		"-json",
		"-out", outFull,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("wood full exit %d, stderr=%s", code, stderr.String())
	}
	var docFull mpcnResult
	if err := json.Unmarshal(stdout.Bytes(), &docFull); err != nil {
		t.Fatalf("unmarshal full json: %v", err)
	}
	if !docFull.Umbrella || !docFull.Basket || !docFull.Cloth || docFull.Finish != "painted" || docFull.Scale != 1.5 {
		t.Fatalf("unexpected full doc: %+v", docFull)
	}
	if docFull.Submeshes < 8 {
		t.Fatalf("expected at least 8 material submeshes with cloth+basket+umbrella, got %d", docFull.Submeshes)
	}
	if math.Abs(docFull.BoundsMin[1]) > 1e-4 || docFull.BoundsMax[1] < 3.0 {
		t.Fatalf("expected scaled grounded umbrella bounds, got min=%v max=%v", docFull.BoundsMin, docFull.BoundsMax)
	}

	// Verify all finishes are accepted in plain-text mode.
	for _, fin := range []string{"cedar", "weathered", "concrete", "green", "painted"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "picnic",
			"-preset", "octagon",
			"-finish", fin,
			"-cloth",
			"-out", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outFin) || !strings.Contains(stdout.String(), "finish="+fin) {
			t.Fatalf("unexpected plain output for finish %s: %q", fin, stdout.String())
		}
	}

	// Explicit -umbrella=false disables the default umbrella on the umbrella preset.
	outNoUmb := filepath.Join(dir, "no_umb.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "picnic",
		"-preset", "umbrella",
		"-umbrella=false",
		"-json",
		"-out", outNoUmb,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("umbrella=false exit %d, stderr=%s", code, stderr.String())
	}
	var docNoUmb mpcnResult
	if err := json.Unmarshal(stdout.Bytes(), &docNoUmb); err != nil {
		t.Fatalf("unmarshal no_umb json: %v", err)
	}
	if docNoUmb.Umbrella || docNoUmb.BoundsMax[1] > 1.2 {
		t.Fatalf("expected umbrella disabled, got umbrella=%t maxY=%v", docNoUmb.Umbrella, docNoUmb.BoundsMax[1])
	}
}

func TestMeshPicnicDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "picnic",
			"-preset", "blanket",
			"-umbrella",
			"-seed", "12345",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%s): exit %d stderr=%s", out, code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
}

func TestMeshPicnicUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "picnic"},
		{"gen", "mesh", "picnic", "extra.glb", "-out", outPath},
		{"gen", "mesh", "picnic", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "picnic", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "picnic", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "picnic", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
