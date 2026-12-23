package meshsl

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

func TestMeshSlideSetAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "classic", minSubmeshes: 4},
		{name: "spiral", minSubmeshes: 5},
		{name: "water", minSubmeshes: 6},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			opts := msldsOptions{
				Style:  st.name,
				Width:  msldsDefaultWidth,
				Depth:  msldsDefaultDepth,
				Height: msldsDefaultHeight,
				Steps:  msldsDefaultSteps,
				Waves:  msldsDefaultWaves,
				Seed:   7,
			}
			built, rep, err := msldsBuild(opts)
			if err != nil {
				t.Fatalf("msldsBuild(%s) failed: %v", st.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s produced empty geometry: verts=%d tris=%d", st.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < st.minSubmeshes {
				t.Fatalf("style %s expected at least %d material submeshes, got %d", st.name, st.minSubmeshes, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", st.name, rep.BoundsMin, rep.BoundsMax)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("style %s height unexpectedly small: boundsMax=%v", st.name, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nPos := len(part.Mesh.Positions)
					if nPos == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s invalid part counts: pos=%d idx=%d", st.name, nPos, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
						t.Fatalf("style %s attribute mismatch: pos=%d norm=%d uv=%d", st.name, nPos, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s non-finite vertex position: %v", st.name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s non-unit normal: %v (len=%v)", st.name, n, l)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV: %v", st.name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s out-of-range index %d >= %d", st.name, idx, nPos)
						}
					}
				}
			}

			outPath := filepath.Join(dir, st.name+".glb")
			if _, err := msldsWriteGLB(outPath, opts); err != nil {
				t.Fatalf("msldsWriteGLB(%s) failed: %v", st.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", st.name, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s GLB material count=%d, want %d", st.name, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshSlideSetVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options and seed produce byte-identical GLB files.
	opts := msldsOptions{
		Style:  "spiral",
		Width:  2.2,
		Depth:  3.6,
		Height: 3.2,
		Steps:  8,
		Waves:  3,
		Seed:   42,
	}
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := msldsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := msldsWriteGLB(outB, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs")
	}

	// Increasing -steps increases triangle count.
	_, repLowSteps, err := msldsBuild(msldsOptions{
		Style:  "classic",
		Width:  msldsDefaultWidth,
		Depth:  msldsDefaultDepth,
		Height: msldsDefaultHeight,
		Steps:  4,
		Waves:  2,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("classic low steps: %v", err)
	}
	_, repHighSteps, err := msldsBuild(msldsOptions{
		Style:  "classic",
		Width:  msldsDefaultWidth,
		Depth:  msldsDefaultDepth,
		Height: msldsDefaultHeight,
		Steps:  12,
		Waves:  2,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("classic high steps: %v", err)
	}
	if repHighSteps.Triangles <= repLowSteps.Triangles {
		t.Fatalf("expected steps=12 (%d tris) > steps=4 (%d tris)", repHighSteps.Triangles, repLowSteps.Triangles)
	}

	// Increasing -waves increases triangle count for chute/coil detail.
	for _, style := range []string{"classic", "spiral", "water"} {
		_, repLowWaves, err := msldsBuild(msldsOptions{
			Style:  style,
			Width:  msldsDefaultWidth,
			Depth:  msldsDefaultDepth,
			Height: msldsDefaultHeight,
			Steps:  7,
			Waves:  1,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s low waves: %v", style, err)
		}
		_, repHighWaves, err := msldsBuild(msldsOptions{
			Style:  style,
			Width:  msldsDefaultWidth,
			Depth:  msldsDefaultDepth,
			Height: msldsDefaultHeight,
			Steps:  7,
			Waves:  5,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s high waves: %v", style, err)
		}
		if repHighWaves.Triangles <= repLowWaves.Triangles {
			t.Fatalf("style %s: expected waves=5 (%d tris) > waves=1 (%d tris)", style, repHighWaves.Triangles, repLowWaves.Triangles)
		}
	}
}

func TestMeshSlideSetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWater := filepath.Join(dir, "water.glb")

	// JSON output run for poolside water slide.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "slideset",
		"-style", "water",
		"-width", "1.9",
		"-depth", "4.0",
		"-height", "2.8",
		"-steps", "8",
		"-waves", "3",
		"-seed", "11",
		"-json",
		"-o", outWater,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh slideset water exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msldsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWater ||
		doc.Style != "water" || doc.Steps != 8 || doc.Waves != 3 || doc.Seed != 11 ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds_min.Y=0, got %v", doc.BoundsMin)
	}

	// Plain text run for classic park slide.
	outClassic := filepath.Join(dir, "classic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "slideset",
		"-style", "classic",
		"-steps", "6",
		"-waves", "2",
		"-o", outClassic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh slideset classic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outClassic) || !strings.Contains(stdout.String(), "style=classic") || !strings.Contains(stdout.String(), "steps=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSlideSetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "slideset"},
		{"gen", "mesh", "slideset", "extra.glb", "-o", outPath},
		{"gen", "mesh", "slideset", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "slideset", "-width", "0", "-o", outPath},
		{"gen", "mesh", "slideset", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "slideset", "-height", "0", "-o", outPath},
		{"gen", "mesh", "slideset", "-steps", "2", "-o", outPath},
		{"gen", "mesh", "slideset", "-steps", "21", "-o", outPath},
		{"gen", "mesh", "slideset", "-waves", "0", "-o", outPath},
		{"gen", "mesh", "slideset", "-waves", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
