package meshsu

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

func TestMeshSunClockAllStylesAndValidity(t *testing.T) {
	styles := []string{"celestial", "aztec", "equatorial"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := msncDefaultOptions()
			opts.Style = style

			built, rep, err := msncBuild(opts)
			if err != nil {
				t.Fatalf("msncBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("style %s: expected at least 5 material submeshes, got %d", style, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin.Y=0, got %v", style, rep.BoundsMin)
			}
			if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-opts.Width) > 1e-3 {
				t.Fatalf("style %s: width mismatch want=%.3f got=%.3f", style, opts.Width, rep.BoundsMax[0]-rep.BoundsMin[0])
			}
			if math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-opts.Depth) > 1e-3 {
				t.Fatalf("style %s: depth mismatch want=%.3f got=%.3f", style, opts.Depth, rep.BoundsMax[2]-rep.BoundsMin[2])
			}
			if math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-opts.Height) > 1e-3 {
				t.Fatalf("style %s: height mismatch want=%.3f got=%.3f", style, opts.Height, rep.BoundsMax[1]-rep.BoundsMin[1])
			}

			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
							style, pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d: invalid index count %d", style, pi, len(p.Mesh.Indices))
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d vert %d: non-finite position %v", style, pi, vi, pos)
						}
					}
					for ni, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d norm %d: non-unit normal %v (len=%f)", style, pi, ni, n, l)
						}
					}
					for ui, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d uv %d: non-finite uv %v", style, pi, ui, uv)
						}
					}
					for ii, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %d idx %d: out of range %d >= %d", style, pi, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSunClockDimensionsAndLatitude(t *testing.T) {
	opts := msncDefaultOptions()
	opts.Style = "equatorial"
	opts.Width = 4.0
	opts.Depth = 2.5
	opts.Height = 5.0
	opts.Latitude = 55.0

	built, rep, err := msncBuild(opts)
	if err != nil {
		t.Fatalf("msncBuild custom dimensions: %v", err)
	}
	if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-4.0) > 1e-3 ||
		math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-2.5) > 1e-3 ||
		math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-5.0) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}
	// Verify unit normals are preserved under non-uniform scaling.
	for _, d := range built.Drawables {
		for pi, p := range d.Parts {
			for ni, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("part %d norm %d non-unit after non-uniform scale: len=%f", pi, ni, l)
				}
			}
		}
	}
}

func TestMeshSunClockDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msncDefaultOptions()
	opts.Style = "aztec"
	opts.Seed = 2026

	if _, err := msncWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msncWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(dataA), len(dataB))
	}
}

func TestMeshSunClockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "celestial.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sunclock",
		"-style", "celestial",
		"-width", "3.6",
		"-depth", "3.6",
		"-height", "4.2",
		"-latitude", "38",
		"-seed", "77",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sunclock celestial exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msncResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "celestial" || doc.Seed != 77 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load(%s): %v", outPath, err)
	}

	// Verify validation errors return ExitUsage.
	var errOut, errErr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sunclock", "-style", "unknown", "-o", filepath.Join(dir, "bad.glb")}, nil, &errOut, &errErr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for unknown style, got %d", code)
	}
	if !strings.Contains(errErr.String(), "-style") {
		t.Fatalf("expected -style in error message, got %q", errErr.String())
	}

	errOut.Reset()
	errErr.Reset()
	if code := Run([]string{"gen", "mesh", "sunclock"}, nil, &errOut, &errErr); code != ExitUsage {
		t.Fatalf("expected ExitUsage when -o missing, got %d", code)
	}

	errOut.Reset()
	errErr.Reset()
	if code := Run([]string{"gen", "mesh", "sunclock", "-latitude", "95", "-o", filepath.Join(dir, "lat.glb")}, nil, &errOut, &errErr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for out-of-range latitude, got %d", code)
	}
}
