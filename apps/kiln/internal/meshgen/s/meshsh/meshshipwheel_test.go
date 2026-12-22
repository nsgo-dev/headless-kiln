package meshsh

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

func TestMeshShipWheelPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantSpokes   int
		wantFinish   string
		wantBinnacle bool
		minSubmeshes int
	}{
		{"galleon", 8, "mahogany", false, 5},
		{"double", 8, "oak", true, 6},
		{"brass", 6, "brass", false, 3},
		{"telegraph", 8, "mahogany", false, 5},
		{"wall", 8, "mahogany", false, 4},
		{"airship", 8, "steampunk", false, 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mshwBuildModel(mshwOptions{
				preset: tc.name,
				scale:  1.0,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mshwBuildModel(%s) failed: %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset=%q want %q", rep.Preset, tc.name)
			}
			if rep.Spokes != tc.wantSpokes {
				t.Fatalf("spokes=%d want %d", rep.Spokes, tc.wantSpokes)
			}
			if rep.Finish != tc.wantFinish {
				t.Fatalf("finish=%q want %q", rep.Finish, tc.wantFinish)
			}
			if rep.Binnacle != tc.wantBinnacle {
				t.Fatalf("binnacle=%v want %v", rep.Binnacle, tc.wantBinnacle)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("submeshes=%d want >= %d", rep.Submeshes, tc.minSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded on y=0: boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("unexpected height: boundsMax=%v", rep.BoundsMax)
			}

			// Verify mesh invariants across every part.
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("part %d has invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for vi, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %d vert %d non-finite position: %v", pi, vi, v)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("part %d vert %d non-unit normal %v (len=%v)", pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %d vert %d non-finite uv: %v", pi, vi, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("part %d index %d out of range (%d)", pi, idx, len(m.Positions))
						}
					}
				}
			}

			// Verify GLB round-trip via gltf.Load.
			outPath := filepath.Join(dir, tc.name+".glb")
			if _, err := mshwWriteGLB(outPath, mshwOptions{preset: tc.name, scale: 1.0, seed: 7}); err != nil {
				t.Fatalf("mshwWriteGLB(%s) failed: %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("gltf materials=%d want %d", len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshShipWheelFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical writes produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := mshwOptions{
		preset:   "galleon",
		scale:    1.25,
		spokes:   10,
		angle:    37.5,
		binnacle: true,
		finish:   "weathered",
		seed:     42,
	}
	if _, err := mshwWriteGLB(p1, opts); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := mshwWriteGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	// Spoke counts 6 < 8 < 10 produce strictly increasing vertex counts.
	_, r6, err := mshwBuildModel(mshwOptions{preset: "wall", scale: 1.0, spokes: 6, seed: 1})
	if err != nil {
		t.Fatalf("spokes 6: %v", err)
	}
	_, r8, err := mshwBuildModel(mshwOptions{preset: "wall", scale: 1.0, spokes: 8, seed: 1})
	if err != nil {
		t.Fatalf("spokes 8: %v", err)
	}
	_, r10, err := mshwBuildModel(mshwOptions{preset: "wall", scale: 1.0, spokes: 10, seed: 1})
	if err != nil {
		t.Fatalf("spokes 10: %v", err)
	}
	if !(r6.Vertices < r8.Vertices && r8.Vertices < r10.Vertices) {
		t.Fatalf("expected monotonic spoke vertex counts: 6=%d 8=%d 10=%d", r6.Vertices, r8.Vertices, r10.Vertices)
	}

	// Binnacle flag adds geometry and glass submesh to galleon.
	_, rNoBin, err := mshwBuildModel(mshwOptions{preset: "galleon", scale: 1.0, binnacle: false, seed: 1})
	if err != nil {
		t.Fatalf("no binnacle: %v", err)
	}
	_, rBin, err := mshwBuildModel(mshwOptions{preset: "galleon", scale: 1.0, binnacle: true, seed: 1})
	if err != nil {
		t.Fatalf("with binnacle: %v", err)
	}
	if rBin.Vertices <= rNoBin.Vertices || rBin.Submeshes <= rNoBin.Submeshes {
		t.Fatalf("binnacle did not add geometry/submesh: without=(%d verts, %d subs) with=(%d verts, %d subs)",
			rNoBin.Vertices, rNoBin.Submeshes, rBin.Vertices, rBin.Submeshes)
	}

	// Scale multiplies height proportionally while keeping y=0 grounding.
	_, rScale2, err := mshwBuildModel(mshwOptions{preset: "galleon", scale: 2.0, seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rScale2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMin=%v", rScale2.BoundsMin)
	}
	if math.Abs(rScale2.BoundsMax[1]-rNoBin.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale height mismatch: got %.4f want %.4f", rScale2.BoundsMax[1], rNoBin.BoundsMax[1]*2.0)
	}

	// Rotation angle changes vertex positions.
	pA0 := filepath.Join(dir, "ang0.glb")
	pA45 := filepath.Join(dir, "ang45.glb")
	if _, err := mshwWriteGLB(pA0, mshwOptions{preset: "wall", scale: 1.0, angle: 0, seed: 1}); err != nil {
		t.Fatalf("angle 0: %v", err)
	}
	if _, err := mshwWriteGLB(pA45, mshwOptions{preset: "wall", scale: 1.0, angle: 45, seed: 1}); err != nil {
		t.Fatalf("angle 45: %v", err)
	}
	ba0, _ := os.ReadFile(pA0)
	ba45, _ := os.ReadFile(pA45)
	if bytes.Equal(ba0, ba45) {
		t.Fatalf("expected different GLB bytes for angle 0 vs 45")
	}

	// All finish names succeed.
	for _, fin := range []string{"mahogany", "oak", "weathered", "brass", "steampunk"} {
		_, rf, err := mshwBuildModel(mshwOptions{preset: "galleon", scale: 1.0, finish: fin, seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if rf.Finish != fin {
			t.Fatalf("finish got %q want %q", rf.Finish, fin)
		}
	}
}

func TestMeshShipWheelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "galleon.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shipwheel",
		"-preset", "galleon",
		"-scale", "1.1",
		"-spokes", "10",
		"-angle", "22.5",
		"-binnacle",
		"-finish", "oak",
		"-seed", "99",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshipwheel json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshwWheelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "galleon" || doc.Finish != "oak" || doc.Spokes != 10 ||
		!doc.Binnacle || doc.Seed != 99 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	// Plain text CLI run.
	outPlain := filepath.Join(dir, "airship.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shipwheel",
		"-preset", "airship",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshipwheel airship exit %d, stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) || !strings.Contains(outStr, "preset=airship") || !strings.Contains(outStr, "finish=steampunk") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshShipWheelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shipwheel"},
		{"gen", "mesh", "shipwheel", "extra.glb", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-spokes", "5", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-spokes", "7", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-spokes", "12", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-angle", "-1", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-angle", "361", "-out", outPath},
		{"gen", "mesh", "shipwheel", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
