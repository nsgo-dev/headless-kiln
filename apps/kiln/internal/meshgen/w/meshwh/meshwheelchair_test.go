package meshwh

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

func TestMeshWheelchairPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		minMaterials  int
	}{
		{"hospital", "chrome", 6},
		{"vintage", "wood", 6},
		{"electric", "black", 6},
		{"sports", "black", 6},
		{"abandoned", "rusted", 6},
		{"scifi", "scifi", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := mwchDefaultOptions()
			opts.Preset = tc.name
			built, rep, err := mwchBuildWheelchair(opts)
			if err != nil {
				t.Fatalf("mwchBuildWheelchair(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset=%q, want %q", rep.Preset, tc.name)
			}
			if rep.Finish != tc.defaultFinish {
				t.Fatalf("finish=%q, want %q", rep.Finish, tc.defaultFinish)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("expected >= %d submeshes, got %d (%v)", tc.minMaterials, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded wheelchair at y=0, got boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected realistic wheelchair height > 0.5m, got boundsMax=%v", rep.BoundsMax)
			}

			// Validate every vertex, normal, UV, and index in built scene.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("empty part mesh")
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count: %d", len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of bounds (verts=%d)", idx, nVerts)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex position: %v", v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.IsInf(l, 0) || l < 0.5 || l > 1.5 {
							t.Fatalf("invalid normal %v (len=%v)", n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshWheelchairFlagsAndDeterminism(t *testing.T) {
	// Determinism check: identical options produce byte-identical GLB files.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mwchOptions{
		Preset:    "abandoned",
		Scale:     1.0,
		Spokes:    14,
		Footrests: true,
		Finish:    "rusted",
		Seed:      42,
	}
	if _, err := mwchWriteGLB(outA, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mwchWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output for same seed and options")
	}

	// Spokes count affects triangle count.
	_, rep8, err := mwchBuildWheelchair(mwchOptions{Preset: "hospital", Scale: 1, Spokes: 8, Footrests: true, Seed: 1})
	if err != nil {
		t.Fatalf("spokes=8: %v", err)
	}
	_, rep20, err := mwchBuildWheelchair(mwchOptions{Preset: "hospital", Scale: 1, Spokes: 20, Footrests: true, Seed: 1})
	if err != nil {
		t.Fatalf("spokes=20: %v", err)
	}
	if rep20.Triangles <= rep8.Triangles {
		t.Fatalf("expected spokes=20 (%d tris) > spokes=8 (%d tris)", rep20.Triangles, rep8.Triangles)
	}

	// Footrests toggle changes geometry and removes footrest material on hospital preset.
	_, repNoFoot, err := mwchBuildWheelchair(mwchOptions{Preset: "hospital", Scale: 1, Spokes: 12, Footrests: false, Seed: 1})
	if err != nil {
		t.Fatalf("footrests=false: %v", err)
	}
	_, repWithFoot, err := mwchBuildWheelchair(mwchOptions{Preset: "hospital", Scale: 1, Spokes: 12, Footrests: true, Seed: 1})
	if err != nil {
		t.Fatalf("footrests=true: %v", err)
	}
	if repWithFoot.Triangles <= repNoFoot.Triangles {
		t.Fatalf("expected footrests=true (%d tris) > footrests=false (%d tris)", repWithFoot.Triangles, repNoFoot.Triangles)
	}

	// Scale multiplies bounding box linearly while keeping y=0 grounded.
	_, rep1, err := mwchBuildWheelchair(mwchOptions{Preset: "sports", Scale: 1.0, Spokes: 12, Footrests: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale=1: %v", err)
	}
	_, rep2, err := mwchBuildWheelchair(mwchOptions{Preset: "sports", Scale: 2.0, Spokes: 12, Footrests: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale=2: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled wheelchair grounded at y=0, got %v", rep2.BoundsMin)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected height to double: scale1=%.4f scale2=%.4f", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// All finishes succeed.
	for _, fin := range []string{"chrome", "black", "wood", "rusted", "scifi"} {
		_, repFin, err := mwchBuildWheelchair(mwchOptions{Preset: "hospital", Scale: 1.0, Spokes: 12, Footrests: true, Finish: fin, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if repFin.Finish != fin {
			t.Fatalf("got finish %q, want %q", repFin.Finish, fin)
		}
	}
}

func TestMeshWheelchairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "electric.glb")

	// JSON execution
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wheelchair",
		"-preset", "electric",
		"-scale", "1.1",
		"-spokes", "16",
		"-footrests=true",
		"-finish", "black",
		"-seed", "9",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwheelchair electric exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "electric" || doc.Finish != "black" || doc.Spokes != 16 ||
		!doc.Footrests || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded wheelchair, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text execution
	outPlain := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "wheelchair",
		"-preset", "scifi",
		"-footrests=false",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwheelchair scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "finish=scifi") ||
		!strings.Contains(stdout.String(), "footrests=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWheelchairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wheelchair"},
		{"gen", "mesh", "wheelchair", "extra.glb", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-spokes", "7", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-spokes", "21", "-out", outPath},
		{"gen", "mesh", "wheelchair", "-finish", "gold", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
