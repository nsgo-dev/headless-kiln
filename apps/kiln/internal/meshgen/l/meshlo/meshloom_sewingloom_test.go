package meshlo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshSewingLoomAllStylesValidAndGrounded(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name    string
		wantMat string
	}{
		{"quilt", "loom_brass"},
		{"silk", "loom_bamboo"},
		{"tapestry", "loom_stone"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mslmCommand}, []string{
				"gen", "mesh", "loom",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh loom %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}

			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.wantMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s expected material %q in %v", tc.name, tc.wantMat, doc.Materials)
			}

			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}

			defW, defD, defH := mslmDefaultDims(tc.name)
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotD-defD) > 1e-3 || math.Abs(gotH-defH) > 1e-3 {
				t.Fatalf("%s size mismatch: got %.3fx%.3fx%.3f want %.3fx%.3fx%.3f",
					tc.name, gotW, gotD, gotH, defW, defD, defH)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mslmBuildScene(mslmOptions{
				Style: tc.name,
				Props: true,
				Tilt:  mslmDefaultTilt,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mslmBuildScene %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					nVerts := uint32(len(m.Positions))
					if nVerts == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", tc.name, part.Material.Name)
					}
					if len(m.Normals) != int(nVerts) || len(m.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d >= %d)", tc.name, part.Material.Name, i, idx, nVerts)
						}
					}
					for i, v := range m.Positions {
						if !mslmIsFinite(float64(v.X)) || !mslmIsFinite(float64(v.Y)) || !mslmIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite %v", tc.name, part.Material.Name, i, v)
						}
					}
					for i, uv := range m.UVs {
						if !mslmIsFinite(float64(uv.X)) || !mslmIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite %v", tc.name, part.Material.Name, i, uv)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mslmIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", tc.name, part.Material.Name, i, n, nl)
						}
					}
				}
			}
		})
	}
}

func TestMeshSewingLoomFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "quilt_a.glb")
	outB := filepath.Join(dir, "quilt_b.glb")
	opts := mslmOptions{
		Style:  "quilt",
		Width:  1.60,
		Depth:  0.95,
		Height: 1.20,
		Props:  true,
		Tilt:   0.6,
		Seed:   99,
	}
	if _, err := mslmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mslmWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Custom dimensions produce exact extents and preserve unit normals.
	built, rep, err := mslmBuildScene(mslmOptions{
		Style:  "silk",
		Width:  1.80,
		Depth:  2.10,
		Height: 1.50,
		Props:  true,
		Tilt:   0.25,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
	gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
	gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
	if math.Abs(gotW-1.80) > 1e-3 || math.Abs(gotD-2.10) > 1e-3 || math.Abs(gotH-1.50) > 1e-3 {
		t.Fatalf("custom dims mismatch: got %.3fx%.3fx%.3f", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-2 {
					t.Fatalf("non-uniform scale produced non-unit normal %v (len=%v)", n, nl)
				}
			}
		}
	}

	// Props toggle omits workshop accessories and reduces triangle count for every style.
	for _, st := range []string{"quilt", "silk", "tapestry"} {
		_, repNoProps, err := mslmBuildScene(mslmOptions{Style: st, Props: false, Tilt: 0.35, Seed: 1})
		if err != nil {
			t.Fatalf("%s no props: %v", st, err)
		}
		_, repWithProps, err := mslmBuildScene(mslmOptions{Style: st, Props: true, Tilt: 0.35, Seed: 1})
		if err != nil {
			t.Fatalf("%s with props: %v", st, err)
		}
		if repNoProps.Triangles >= repWithProps.Triangles {
			t.Fatalf("%s expected fewer triangles without props: no=%d with=%d", st, repNoProps.Triangles, repWithProps.Triangles)
		}
	}

	// Changing seed produces a distinct GLB.
	outSeed := filepath.Join(dir, "quilt_seed.glb")
	opts2 := opts
	opts2.Seed = 100
	if _, err := mslmWriteGLB(outSeed, opts2); err != nil {
		t.Fatalf("write seed 100: %v", err)
	}
	bytesSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read seed 100: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshSewingLoomCLIAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tapestry.glb")

	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mslmCommand}, []string{
		"gen", "mesh", "loom",
		"-style", "tapestry",
		"-tilt", "0.75",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tapestry") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "loom", "-style", "quilt"}},
		{"bad_style", []string{"gen", "mesh", "loom", "-style", "unknown", "-o", outPath}},
		{"neg_width", []string{"gen", "mesh", "loom", "-width", "-1", "-o", outPath}},
		{"neg_depth", []string{"gen", "mesh", "loom", "-depth", "-0.5", "-o", outPath}},
		{"neg_height", []string{"gen", "mesh", "loom", "-height", "-2", "-o", outPath}},
		{"bad_tilt", []string{"gen", "mesh", "loom", "-tilt", "1.5", "-o", outPath}},
		{"extra_arg", []string{"gen", "mesh", "loom", "-o", outPath, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			c := clikit.Run([]*clikit.Command{mslmCommand}, tc.args, nil, &out, &errBuf)
			if c == ExitOK {
				t.Fatalf("%s: expected non-zero exit code", tc.name)
			}
		})
	}
}
