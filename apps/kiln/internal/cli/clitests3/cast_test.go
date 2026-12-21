package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLICastSubdividedCube(seg int, halfExtent float64) render3d.Mesh {
	type faceDef struct {
		normal, uAxis, vAxis [3]float64
	}
	faces := []faceDef{
		{[3]float64{0, 0, 1}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}},
		{[3]float64{0, 0, -1}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}},
		{[3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}},
		{[3]float64{-1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}},
		{[3]float64{0, 1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, -1}},
		{[3]float64{0, -1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}},
	}
	vertsPerFace := (seg + 1) * (seg + 1)
	pos := make([]math3d.Vec3, 0, len(faces)*vertsPerFace)
	nrm := make([]math3d.Vec3, 0, len(faces)*vertsPerFace)
	uvs := make([]math3d.Vec2, 0, len(faces)*vertsPerFace)
	idx := make([]uint32, 0, len(faces)*seg*seg*6)

	for _, f := range faces {
		base := uint32(len(pos))
		for iy := 0; iy <= seg; iy++ {
			v := float64(iy) / float64(seg)
			sv := (v*2 - 1) * halfExtent
			for ix := 0; ix <= seg; ix++ {
				u := float64(ix) / float64(seg)
				su := (u*2 - 1) * halfExtent
				p := [3]float64{
					f.normal[0]*halfExtent + f.uAxis[0]*su + f.vAxis[0]*sv,
					f.normal[1]*halfExtent + f.uAxis[1]*su + f.vAxis[1]*sv,
					f.normal[2]*halfExtent + f.uAxis[2]*su + f.vAxis[2]*sv,
				}
				pos = append(pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				nrm = append(nrm, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			}
		}
		stride := uint32(seg + 1)
		for iy := uint32(0); iy < uint32(seg); iy++ {
			for ix := uint32(0); ix < uint32(seg); ix++ {
				v00 := base + iy*stride + ix
				v10 := v00 + 1
				v01 := v00 + stride
				v11 := v01 + 1
				idx = append(idx, v00, v10, v11, v00, v11, v01)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestCastCLIAllShapes(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLICastSubdividedCube(3, 0.5), math3d.TransformIdentity())

	spherePath := filepath.Join(dir, "sphere.glb")
	clitest2.WriteTransformedTestGLB(t, spherePath, "sphere", clitest3.MakeCLISmoothNoisySphere(2, 0.75, 0), math3d.TransformIdentity())

	cases := []struct {
		name  string
		input string
		shape string
		args  []string
	}{
		{"sphere", cubePath, "sphere", []string{"-shape", "sphere", "-factor", "1.0", "-radius", "1.0"}},
		{"cylinder", cubePath, "cylinder", []string{"-shape", "cylinder", "-axis", "y", "-factor", "1.0", "-radius", "1.0"}},
		{"cuboid", spherePath, "cuboid", []string{"-shape", "cuboid", "-factor", "1.0", "-radius", "1.0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "out-"+tc.name+".glb")
			argv := append([]string{"cast", tc.input}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln cast %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc cliassemble3.CastResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "cast" || string(doc.Shape) != tc.shape {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.VerticesTotal == 0 || doc.VerticesMoved == 0 {
				t.Fatalf("expected moved vertices: %+v", doc.CastReport)
			}
			if math.Abs(doc.TargetRadius-1.0) > 1e-6 {
				t.Fatalf("expected targetRadius=1.0, got %v", doc.TargetRadius)
			}
			if doc.MaxDisplacement <= 1e-4 || doc.MeanDisplacement <= 1e-4 {
				t.Fatalf("expected non-zero displacement: %+v", doc.CastReport)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero GLB bytes")
			}

			reloaded, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload cast GLB failed: err=%v ds=%v", err, ds)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB missing drawable parts")
			}
		})
	}

	// Verify byte determinism across two identical CLI runs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"cast", cubePath, "-shape", "sphere", "-factor", "0.75", "-radius", "1.0", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("cast CLI output not byte-deterministic (%d vs %d bytes)", len(bA), len(bB))
	}
}

func TestCastCLILimitRadiusAxesAndCenter(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLICastSubdividedCube(3, 1.0), math3d.TransformIdentity())

	outPath := filepath.Join(dir, "partial.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"cast", cubePath,
		"-shape", "sphere",
		"-factor", "1.0",
		"-radius", "0.5",
		"-limit-radius", "1.2",
		"-axes", "xz",
		"-center", "0,0,0",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cast partial exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliassemble3.CastResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.VerticesMoved == 0 || doc.VerticesMoved >= doc.VerticesTotal {
		t.Fatalf("expected partial movement under -limit-radius 1.2, got %d/%d", doc.VerticesMoved, doc.VerticesTotal)
	}
}

// TestCastCLICenterKeywords holds -center origin and centroid: origin casts a cube that sits away from the origin onto a sphere around the origin, and on a symmetric cube the centroid is the bounding-box centre, so the output matches the default byte for byte.
func TestCastCLICenterKeywords(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLICastSubdividedCube(3, 0.5), math3d.TransformIdentity())
	movedPath := filepath.Join(dir, "moved.glb")
	moved := makeCLICastSubdividedCube(3, 0.5)
	for i := range moved.Positions {
		moved.Positions[i].X += 2
	}
	clitest2.WriteTransformedTestGLB(t, movedPath, "cube", moved, math3d.TransformIdentity())

	run := func(in, out string, extra ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		argv := append([]string{"cast", in, "-factor", "1", "-radius", "3", "-o", out}, extra...)
		if code := cliassetgraph.Run(argv, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit=%d stderr=%s", argv, code, stderr.String())
		}
	}

	originOut := filepath.Join(dir, "origin.glb")
	run(movedPath, originOut, "-center", "origin")
	sc, ds, err := climesh.LoadMeshInput(originOut)
	if err != nil || len(ds) > 0 {
		t.Fatalf("reload: %v %v", err, ds)
	}
	for _, p := range sc.Built.Drawables[0].Parts[0].Mesh.Positions {
		if d := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)); math.Abs(d-3) > 1e-4 {
			t.Fatalf("vertex %v is %v from the origin, want 3", p, d)
		}
	}

	boundsOut, centroidOut := filepath.Join(dir, "bounds.glb"), filepath.Join(dir, "centroid.glb")
	run(cubePath, boundsOut)
	run(cubePath, centroidOut, "-center", "centroid")
	a, err := os.ReadFile(boundsOut)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(centroidOut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("-center centroid on a symmetric cube differs from the bounding-box centre")
	}
}

func TestCastCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLICastSubdividedCube(1, 0.5), math3d.TransformIdentity())

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_input", []string{"cast"}, "got 0 arguments"},
		{"bad_shape", []string{"cast", cubePath, "-shape", "torus"}, "unknown cast shape"},
		{"bad_axis", []string{"cast", cubePath, "-axis", "w"}, "unknown cast axis"},
		{"bad_axes", []string{"cast", cubePath, "-axes", "xyw"}, "invalid cast axes"},
		{"bad_center", []string{"cast", cubePath, "-center", "1,2"}, "center must be"},
		{"bad_center_keyword", []string{"cast", cubePath, "-center", "world"}, "center must be"},
		{"neg_radius", []string{"cast", cubePath, "-radius", "-1"}, "-radius must be >= 0"},
		{"neg_limit", []string{"cast", cubePath, "-limit-radius", "-0.5"}, "-limit-radius must be >= 0"},
		{"bad_hard_angle", []string{"cast", cubePath, "-hard-angle", "200"}, "-hard-angle must be in [0, 180]"},
		{"bad_ext", []string{"cast", cubePath, "-o", filepath.Join(dir, "out.txt")}, "must end with"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: stderr=%q, want substring %q", tc.name, stderr.String(), tc.want)
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"cast", cubePath, "-shape", "bogus", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("json usage error exit=%d, want %d", code, clicore.ExitUsage)
	}
	var res clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("json failure envelope unmarshal failed: %v\n%s", err, stdout.String())
	}
	if res.OK || res.Command != "cast" || res.Error == "" {
		t.Fatalf("unexpected json failure envelope: %+v", res)
	}
}
