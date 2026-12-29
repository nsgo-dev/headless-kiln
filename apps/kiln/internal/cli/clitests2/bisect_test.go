package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLIBisectUnitCube() render3d.Mesh {
	type faceDef struct {
		normal, uAxis, vAxis [3]float64
		origin               [3]float64
	}
	faces := []faceDef{
		{[3]float64{0, 0, 1}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}},
		{[3]float64{0, 0, -1}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}},
		{[3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}, [3]float64{1, 0, 1}},
		{[3]float64{-1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, [3]float64{0, 0, 0}},
		{[3]float64{0, 1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 1}},
		{[3]float64{0, -1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}},
	}
	pos := make([]math3d.Vec3, 0, 24)
	nrm := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	idx := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(pos))
		corners := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
		for _, c := range corners {
			pos = append(pos, math3d.Vec3{
				X: float32(f.origin[0] + f.uAxis[0]*c[0] + f.vAxis[0]*c[1]),
				Y: float32(f.origin[1] + f.uAxis[1]*c[0] + f.vAxis[1]*c[1]),
				Z: float32(f.origin[2] + f.uAxis[2]*c[0] + f.vAxis[2]*c[1]),
			})
			nrm = append(nrm, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(c[0]), Y: float32(c[1])})
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestBisectCLIKeepModes(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLIBisectUnitCube(), math3d.TransformIdentity())

	cases := []struct {
		name    string
		keep    string
		args    []string
		wantMin float64
		wantMax float64
		minCaps int
	}{
		{"inner", "inner", []string{"-plane", "y", "-offset", "0.5", "-keep", "inner", "-fill=true"}, 0.0, 0.5, 2},
		{"outer", "outer", []string{"-plane", "y", "-offset", "0.5", "-keep", "outer", "-fill=true"}, 0.5, 1.0, 2},
		{"both", "both", []string{"-plane", "y", "-offset", "0.5", "-keep", "both", "-gap", "0.2", "-fill=true"}, -0.1, 1.1, 4},
		{"nofill", "inner", []string{"-plane", "y", "-ratio", "0.5", "-keep", "inner", "-fill=false"}, 0.0, 0.5, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "out-"+tc.name+".glb")
			argv := append([]string{"bisect", cubePath}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln bisect %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc clirestored.BisectResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "bisect" || string(doc.Keep) != tc.keep {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Bytes == 0 || doc.TrianglesAfter == 0 {
				t.Fatalf("expected non-empty output: %+v", doc)
			}
			if tc.minCaps == 0 && doc.CapTrianglesAdded != 0 {
				t.Fatalf("expected 0 cap triangles, got %d", doc.CapTrianglesAdded)
			}
			if tc.minCaps > 0 && doc.CapTrianglesAdded < tc.minCaps {
				t.Fatalf("expected >= %d cap triangles, got %d", tc.minCaps, doc.CapTrianglesAdded)
			}
			if math.Abs(doc.BoundsAfter.Min[1]-tc.wantMin) > 1e-4 || math.Abs(doc.BoundsAfter.Max[1]-tc.wantMax) > 1e-4 {
				t.Fatalf("bounds Y = [%v, %v], want [%v, %v]", doc.BoundsAfter.Min[1], doc.BoundsAfter.Max[1], tc.wantMin, tc.wantMax)
			}

			reloaded, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload bisected GLB failed: err=%v ds=%v", err, ds)
			}
		})
	}
}

func TestBisectCLIArbitraryPlaneTextOutput(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLIBisectUnitCube(), math3d.TransformIdentity())
	outPath := filepath.Join(dir, "diag.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"bisect", cubePath,
		"-point", "0.5,0.5,0.5",
		"-normal", "1,1,0",
		"-keep", "inner",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "keep=inner") || !strings.Contains(stdout.String(), "cap=") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestBisectCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLIBisectUnitCube(), math3d.TransformIdentity())

	cases := []struct {
		name string
		args []string
	}{
		{"no-args", []string{"bisect"}},
		{"bad-plane", []string{"bisect", cubePath, "-plane", "w"}},
		{"bad-keep", []string{"bisect", cubePath, "-keep", "middle"}},
		{"bad-ratio", []string{"bisect", cubePath, "-ratio", "1.5"}},
		{"bad-gap", []string{"bisect", cubePath, "-gap", "-0.1"}},
		{"bad-point", []string{"bisect", cubePath, "-point", "1,2"}},
		{"zero-normal", []string{"bisect", cubePath, "-normal", "0,0,0"}},
		{"bad-ext", []string{"bisect", cubePath, "-o", filepath.Join(dir, "out.txt")}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("case %s: got exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestBisectCLIRecomputeNormals cuts a cube whose normals all point along +X: -recalc-normals gives every face its own flat normal again, since the cube's faces keep their split vertices.
func TestBisectCLIRecomputeNormals(t *testing.T) {
	dir := t.TempDir()
	cube := makeCLIBisectUnitCube()
	for i := range cube.Normals {
		cube.Normals[i] = math3d.Vec3{X: 1}
	}
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, in, "cube", cube, math3d.TransformIdentity())

	faceAgreement := func(recompute bool) float64 {
		out := filepath.Join(dir, "out.glb")
		argv := []string{"bisect", in, "-plane", "y", "-offset", "0.5", "-o", out}
		if recompute {
			argv = append(argv, "-recalc-normals")
		}
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(argv, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v exit=%d stderr=%s", argv, code, stderr.String())
		}
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("reload: %v", err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		worst := 1.0
		for f := 0; f+2 < len(m.Indices); f += 3 {
			a, b, c := m.Positions[m.Indices[f]], m.Positions[m.Indices[f+1]], m.Positions[m.Indices[f+2]]
			fn := b.Sub(a).Cross(c.Sub(a)).Norm()
			for _, vi := range m.Indices[f : f+3] {
				worst = min(worst, float64(m.Normals[vi].Dot(fn)))
			}
		}
		return worst
	}
	if got := faceAgreement(false); got > 0.5 {
		t.Fatalf("without -recalc-normals the +X normals should disagree with the faces, worst dot %v", got)
	}
	if got := faceAgreement(true); got < 0.999 {
		t.Fatalf("-recalc-normals left a normal off its face, worst dot %v", got)
	}
}

// TestBisectCLIParts cuts models of several materials across every axis: a barrel, whose bung lies wholly on one side of the plane x=0, and a closed cube with a material on each face, whose halves are closed as well.
func TestBisectCLIParts(t *testing.T) {
	dir := t.TempDir()
	barrel, cube, out := filepath.Join(dir, "barrel.glb"), filepath.Join(dir, "cube.obj"), filepath.Join(dir, "half.glb")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d\n%s", args, code, stderr.String())
		}
		return stdout.String()
	}
	openEdges := func(path string) int {
		t.Helper()
		var doc clirestored.CapResult
		if err := json.Unmarshal([]byte(run("cap", path, "-o", filepath.Join(dir, "capped.glb"), "-json")), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.BoundaryEdgesBefore
	}
	run("gen", "mesh", "barrel", "-o", barrel)
	files := map[string]string{
		"cube.obj": `mtllib cube.mtl
v 0 0 0
v 1 0 0
v 1 1 0
v 0 1 0
v 0 0 1
v 1 0 1
v 1 1 1
v 0 1 1
usemtl back
f 1 4 3 2
usemtl front
f 5 6 7 8
usemtl bottom
f 1 2 6 5
usemtl top
f 4 8 7 3
usemtl left
f 1 5 8 4
usemtl right
f 2 3 7 6
`,
		"cube.mtl": "newmtl back\nKd 1 0 0\nnewmtl front\nKd 0 1 0\nnewmtl bottom\nKd 0 0 1\nnewmtl top\nKd 1 1 0\nnewmtl left\nKd 1 0 1\nnewmtl right\nKd 0 1 1\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n := openEdges(cube); n != 0 {
		t.Fatalf("the cube has %d open edges", n)
	}
	for _, plane := range []string{"x", "y", "z"} {
		for _, keep := range []string{"inner", "outer", "both"} {
			run("bisect", barrel, "-plane", plane, "-keep", keep, "-o", out)
			run("bisect", cube, "-plane", plane, "-keep", keep, "-gap", "0.1", "-o", out)
			if n := openEdges(out); n != 0 {
				t.Errorf("the cube cut with -plane %s -keep %s has %d open edges", plane, keep, n)
			}
		}
	}
	run("mirror", barrel, "-axis", "y", "-plane-offset", "0.2", "-side", "-", "-bisect", "-o", out)
}
