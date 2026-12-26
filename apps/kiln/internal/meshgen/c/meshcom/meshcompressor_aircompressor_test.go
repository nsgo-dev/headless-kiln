package meshcom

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

func TestMeshAirCompressorAllStylesAndValidity(t *testing.T) {
	styles := []string{"horizontal", "vertical", "trailer"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := macmpDefaultOptions()
			opts.Style = style

			built, rep, err := macmpBuild(opts)
			if err != nil {
				t.Fatalf("macmpBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 9 {
				t.Fatalf("style %s: expected at least 9 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin.Y=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.6 {
				t.Fatalf("style %s: expected reasonable height > 0.6m, got %.3f", style, rep.BoundsMax[1])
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

			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := macmpWriteGLB(outPath, opts); err != nil {
				t.Fatalf("macmpWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if _, err := gltf.Load(data, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
		})
	}
}

func TestMeshAirCompressorHoseMaterialAndScaling(t *testing.T) {
	// Toggle -hose=true vs -hose=false.
	withHose := macmpDefaultOptions()
	withHose.Style = "horizontal"
	withHose.Hose = true
	_, repWith, err := macmpBuild(withHose)
	if err != nil {
		t.Fatalf("macmpBuild with hose: %v", err)
	}

	noHose := withHose
	noHose.Hose = false
	_, repWithout, err := macmpBuild(noHose)
	if err != nil {
		t.Fatalf("macmpBuild without hose: %v", err)
	}
	if repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected -hose=true to add geometry: with=%d without=%d", repWith.Triangles, repWithout.Triangles)
	}
	if repWith.Submeshes != repWithout.Submeshes+1 {
		t.Fatalf("expected -hose=true to add 1 orange hose submesh: with=%d without=%d", repWith.Submeshes, repWithout.Submeshes)
	}

	// Verify material presets produce distinct tank paint names.
	presets := []string{"red", "blue", "yellow", "green", "weathered"}
	for _, preset := range presets {
		opts := macmpDefaultOptions()
		opts.Style = "vertical"
		opts.Material = preset
		_, rep, err := macmpBuild(opts)
		if err != nil {
			t.Fatalf("macmpBuild preset %s: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("expected material %q, got %q", preset, rep.Material)
		}
		wantMat := "aircompressor_tank_" + preset
		found := false
		for _, m := range rep.Materials {
			if m == wantMat {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("preset %s: expected %q in materials %v", preset, wantMat, rep.Materials)
		}
	}

	// Non-uniform scaling must preserve unit normals and grounded minY=0.
	scaled := macmpDefaultOptions()
	scaled.Style = "trailer"
	scaled.Length = 3.6
	scaled.Width = 1.9
	scaled.Height = 1.85
	built, rep, err := macmpBuild(scaled)
	if err != nil {
		t.Fatalf("macmpBuild scaled: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", rep.BoundsMin)
	}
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

func TestMeshAirCompressorDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := macmpDefaultOptions()
	opts.Style = "vertical"
	opts.Material = "weathered"
	opts.Seed = 2026

	if _, err := macmpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := macmpWriteGLB(outB, opts); err != nil {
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

func TestMeshAirCompressorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "compressor.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "compressor",
		"-style", "horizontal",
		"-length", "1.3",
		"-width", "0.62",
		"-height", "0.95",
		"-hose=true",
		"-material", "green",
		"-seed", "99",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh compressor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc macmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "horizontal" || doc.Material != "green" || !doc.Hose || doc.Seed != 99 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 10 {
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

	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"missing -o", []string{"gen", "mesh", "compressor", "-style", "horizontal"}, "-o"},
		{"positional arg", []string{"gen", "mesh", "compressor", "-style", "horizontal", "-o", filepath.Join(dir, "p.glb"), "extra"}, "positional"},
		{"unknown style", []string{"gen", "mesh", "compressor", "-style", "unknown", "-o", filepath.Join(dir, "s.glb")}, "-style"},
		{"unknown material", []string{"gen", "mesh", "compressor", "-style", "horizontal", "-material", "chrome", "-o", filepath.Join(dir, "m.glb")}, "-material"},
		{"negative length", []string{"gen", "mesh", "compressor", "-style", "horizontal", "-length", "-1", "-o", filepath.Join(dir, "l.glb")}, "-length"},
		{"negative width", []string{"gen", "mesh", "compressor", "-style", "horizontal", "-width", "-0.5", "-o", filepath.Join(dir, "w.glb")}, "-width"},
		{"negative height", []string{"gen", "mesh", "compressor", "-style", "horizontal", "-height", "-2", "-o", filepath.Join(dir, "ht.glb")}, "-height"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errOut, errErr bytes.Buffer
			if code := Run(tc.args, nil, &errOut, &errErr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage, got %d (stderr=%q)", tc.name, code, errErr.String())
			}
			if !strings.Contains(errErr.String(), tc.wantErr) {
				t.Fatalf("%s: expected %q in stderr, got %q", tc.name, tc.wantErr, errErr.String())
			}
		})
	}
}
