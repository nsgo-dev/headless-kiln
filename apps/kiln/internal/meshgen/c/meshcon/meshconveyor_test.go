package meshcon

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

func TestMeshConveyorAllPresetsAndGeometry(t *testing.T) {
	presets := []string{"straight", "curve", "incline", "mining", "scanner", "scifi"}
	colors := []string{"industrial", "yellow", "blue", "rusted", "scifi"}

	for idx, preset := range presets {
		color := colors[idx%len(colors)]
		opts := mcnvOptions{
			Preset: preset,
			Scale:  1.0,
			Length: 4.0,
			Width:  1.0,
			Crates: 2,
			Rails:  true,
			Color:  color,
			Seed:   int64(idx + 1),
		}
		built, rep, err := mcnvBuild(opts)
		if err != nil {
			t.Fatalf("preset %s: mcnvBuild error: %v", preset, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 {
			t.Fatalf("preset %s: expected non-empty mesh, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
		}
		if rep.Submeshes != 6 {
			t.Fatalf("preset %s: expected 6 material submeshes, got %d (%v)", preset, rep.Submeshes, rep.Materials)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s: expected mesh grounded on y=0, got boundsMin[1]=%v", preset, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] <= 0.5 {
			t.Fatalf("preset %s: unexpected height boundsMax[1]=%v", preset, rep.BoundsMax[1])
		}

		// Validate every vertex, normal, UV, and triangle index across all parts.
		for _, dr := range built.Drawables {
			for pi, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("preset %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d: indices not multiple of 3: %d", preset, pi, len(m.Indices))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %d vert %d: non-finite position %v", preset, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("preset %s part %d vert %d: non-unit normal %v (len=%v)", preset, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("preset %s part %d vert %d: non-finite UV %v", preset, pi, vi, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %d index %d out of bounds (%d >= %d)", preset, pi, ii, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshConveyorFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcnvOptions{
		Preset: "mining",
		Scale:  1.25,
		Length: 5.0,
		Width:  1.2,
		Crates: 3,
		Rails:  true,
		Color:  "rusted",
		Seed:   42,
	}
	if _, err := mcnvWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcnvWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output, got len %d vs %d", len(bytesA), len(bytesB))
	}

	// Rails toggle changes triangle count.
	_, repWithRails, err := mcnvBuild(mcnvOptions{
		Preset: "straight", Scale: 1, Length: 4, Width: 1, Crates: 0, Rails: true, Color: "industrial", Seed: 1,
	})
	if err != nil {
		t.Fatalf("with rails: %v", err)
	}
	_, repNoRails, err := mcnvBuild(mcnvOptions{
		Preset: "straight", Scale: 1, Length: 4, Width: 1, Crates: 0, Rails: false, Color: "industrial", Seed: 1,
	})
	if err != nil {
		t.Fatalf("no rails: %v", err)
	}
	if repWithRails.Triangles <= repNoRails.Triangles {
		t.Fatalf("expected rails=true (%d tris) > rails=false (%d tris)", repWithRails.Triangles, repNoRails.Triangles)
	}
	if repNoRails.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes when crates=0 on straight preset, got %d", repNoRails.Submeshes)
	}

	// Scale multiplies bounding box linearly while keeping y=0 grounded.
	_, repS1, err := mcnvBuild(mcnvOptions{
		Preset: "incline", Scale: 1.0, Length: 4, Width: 1, Crates: 1, Rails: true, Color: "yellow", Seed: 3,
	})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, repS2, err := mcnvBuild(mcnvOptions{
		Preset: "incline", Scale: 2.0, Length: 4, Width: 1, Crates: 1, Rails: true, Color: "yellow", Seed: 3,
	})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", repS1.BoundsMax[1]*2.0, repS2.BoundsMax[1])
	}
	if math.Abs(repS2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded on y=0, got %v", repS2.BoundsMin[1])
	}
}

func TestMeshConveyorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStraight := filepath.Join(dir, "straight.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "conveyor",
		"-preset", "straight",
		"-scale", "1.1",
		"-length", "4.5",
		"-width", "1.1",
		"-crates", "3",
		"-rails=true",
		"-color", "yellow",
		"-seed", "9",
		"-json",
		"-out", outStraight,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshconveyor straight exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStraight ||
		doc.Preset != "straight" || doc.Color != "yellow" || doc.Crates != 3 || !doc.Rails ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outStraight)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi preset.
	outScifi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "conveyor",
		"-preset", "scifi",
		"-color", "scifi",
		"-crates", "2",
		"-rails=false",
		"-out", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshconveyor scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScifi) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "rails=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	scifiData, err := os.ReadFile(outScifi)
	if err != nil {
		t.Fatalf("read scifi glb: %v", err)
	}
	if _, err := gltf.Load(scifiData, nil); err != nil {
		t.Fatalf("gltf.Load scifi failed: %v", err)
	}
}

func TestMeshConveyorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "conveyor"},
		{"gen", "mesh", "conveyor", "extra.glb", "-out", outPath},
		{"gen", "mesh", "conveyor", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "conveyor", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "conveyor", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "conveyor", "-length", "0", "-out", outPath},
		{"gen", "mesh", "conveyor", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "conveyor", "-crates", "-1", "-out", outPath},
		{"gen", "mesh", "conveyor", "-crates", "6", "-out", outPath},
		{"gen", "mesh", "conveyor", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
