package meshst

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

func TestMeshSteamEngineAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
		wantEmissive bool
	}{
		{"mill", 7, true},
		{"traction", 6, true},
		{"dynamo", 7, true},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "steamengine",
				"-o", outPath,
				"-style", tc.name,
				"-flywheel-angle", "45",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mstmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style=%q, want %q", doc.Style, tc.name)
			}
			if doc.Materials < tc.minMaterials || doc.Submeshes != doc.Materials || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive=%v, want %v", doc.HasEmissive, tc.wantEmissive)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded on y=0: BoundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("unexpected height: BoundsMax=%v", doc.BoundsMax)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials=%d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshSteamEngineDimensionsAndFlags(t *testing.T) {
	dir := t.TempDir()
	outCustom := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "steamengine",
		"-o", outCustom,
		"-style", "dynamo",
		"-width", "4.0",
		"-depth", "2.4",
		"-height", "3.0",
		"-flywheel-angle", "120",
		"-glow=false",
		"-seed", "99",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom run exit %d, stderr=%s", code, stderr.String())
	}

	var doc mstmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Glow || doc.HasEmissive {
		t.Fatalf("expected glow disabled, got glow=%v hasEmissive=%v", doc.Glow, doc.HasEmissive)
	}
	if math.Abs(doc.Width-4.0) > 1e-3 || math.Abs(doc.Depth-2.4) > 1e-3 || math.Abs(doc.Height-3.0) > 1e-3 {
		t.Fatalf("unexpected dimensions: got %.4fx%.4fx%.4f, want 4.0x2.4x3.0", doc.Width, doc.Depth, doc.Height)
	}
	if math.Abs(doc.FlywheelAngle-120.0) > 1e-9 || doc.Seed != 99 {
		t.Fatalf("unexpected angle/seed: %+v", doc)
	}

	// Plain text output smoke test.
	outPlain := filepath.Join(dir, "plain.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "steamengine",
		"-o", outPlain,
		"-style", "traction",
		"-flywheel-angle", "30",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, outPlain) || !strings.Contains(line, "style=traction") || !strings.Contains(line, "angle=30.0deg") {
		t.Fatalf("unexpected plain output: %q", line)
	}
}

func TestMeshSteamEngineDeterminismAndValidity(t *testing.T) {
	opts := mstmOptions{
		Style:         "mill",
		Width:         3.6,
		Depth:         2.0,
		Height:        2.5,
		FlywheelAngle: 67.5,
		Glow:          true,
		Seed:          42,
	}

	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	repA, err := mstmWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mstmWriteGLB A: %v", err)
	}
	repB, err := mstmWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mstmWriteGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != repB.Bytes {
		t.Fatalf("reports differ: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}

	// Verify mesh integrity across all styles.
	for _, st := range []string{"mill", "traction", "dynamo"} {
		built, _, err := mstmBuild(mstmOptions{
			Style:         st,
			FlywheelAngle: 35,
			Glow:          true,
			Seed:          11,
		})
		if err != nil {
			t.Fatalf("mstmBuild %s: %v", st, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := len(p.Mesh.Positions)
				if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
					t.Fatalf("style %s part %s attribute mismatch: pos=%d norm=%d uv=%d", st, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid index count %d", st, p.Material.Name, len(p.Mesh.Indices))
				}
				for i, v := range p.Mesh.Positions {
					if !mstmIsFinite(float64(v.X)) || !mstmIsFinite(float64(v.Y)) || !mstmIsFinite(float64(v.Z)) {
						t.Fatalf("style %s part %s non-finite pos[%d]=%v", st, p.Material.Name, i, v)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mstmIsFinite(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal[%d]=%v (len=%v)", st, p.Material.Name, i, n, l)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if !mstmIsFinite(float64(uv.X)) || !mstmIsFinite(float64(uv.Y)) {
						t.Fatalf("style %s part %s non-finite uv[%d]=%v", st, p.Material.Name, i, uv)
					}
				}
				for i, idx := range p.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d out of range (%d)", st, p.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshSteamEngineUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "steamengine"},
		{"gen", "mesh", "steamengine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "steamengine", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "steamengine", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "steamengine", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "steamengine", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "steamengine", "-flywheel-angle", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
