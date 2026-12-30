package clitests11

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestSubdivCLISchemesAndJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())

	tests := []struct {
		name        string
		args        []string
		wantScheme  string
		wantLevels  int
		wantCreases int
		wantTris    int
		keepBounds  bool
	}{
		{
			name:        "loop-smooth",
			args:        []string{"-scheme", "loop", "-levels", "2", "-crease-angle", "180"},
			wantScheme:  "loop",
			wantLevels:  2,
			wantCreases: 0,
			wantTris:    192,
			keepBounds:  false,
		},
		{
			name:        "loop-creased",
			args:        []string{"-scheme", "loop", "-levels", "2", "-crease-angle", "45"},
			wantScheme:  "loop",
			wantLevels:  2,
			wantCreases: 12,
			wantTris:    192,
			keepBounds:  true,
		},
		{
			name:        "catmull-smooth",
			args:        []string{"-scheme", "catmull", "-levels", "2", "-smooth", "3"},
			wantScheme:  "catmull",
			wantLevels:  2,
			wantCreases: 0,
			wantTris:    192,
			keepBounds:  false,
		},
		{
			name:        "simple-density",
			args:        []string{"-scheme", "simple", "-levels", "2"},
			wantScheme:  "simple",
			wantLevels:  2,
			wantCreases: 0,
			wantTris:    192,
			keepBounds:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			argv := append([]string{"subdiv", inPath, "-o", outPath, "-json"}, tc.args...)
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln subdiv exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc clitintmask.SubdivResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "subdiv" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if string(doc.Scheme) != tc.wantScheme || doc.Levels != tc.wantLevels {
				t.Fatalf("scheme/levels = %s/%d, want %s/%d", doc.Scheme, doc.Levels, tc.wantScheme, tc.wantLevels)
			}
			if doc.CreaseEdgeCount != tc.wantCreases {
				t.Fatalf("creaseEdgeCount = %d, want %d", doc.CreaseEdgeCount, tc.wantCreases)
			}
			if doc.Before.Triangles != 12 || doc.After.Triangles != tc.wantTris {
				t.Fatalf("tris %d->%d, want 12->%d", doc.Before.Triangles, doc.After.Triangles, tc.wantTris)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-empty output GLB")
			}
			if tc.keepBounds {
				for axis := range 3 {
					if math.Abs(doc.Bounds.Min[axis]-(-0.5)) > 1e-4 || math.Abs(doc.Bounds.Max[axis]-0.5) > 1e-4 {
						t.Fatalf("axis=%d bounds=[%g,%g], want [-0.5,0.5]", axis, doc.Bounds.Min[axis], doc.Bounds.Max[axis])
					}
				}
			}

			// Reload exported GLB and verify triangles, normals and UVs survived the round-trip.
			sc, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || sc == nil || sc.Built == nil {
				t.Fatalf("reload %s failed: err=%v ds=%+v", outPath, err, ds)
			}
			totalTris := 0
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					totalTris += len(p.Mesh.Indices) / 3
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("reloaded normals len=%d != pos len=%d", len(p.Mesh.Normals), len(p.Mesh.Positions))
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("reloaded uvs len=%d != pos len=%d", len(p.Mesh.UVs), len(p.Mesh.Positions))
					}
				}
			}
			if totalTris != tc.wantTris {
				t.Fatalf("reloaded tris = %d, want %d", totalTris, tc.wantTris)
			}
		})
	}
}

func TestSubdivCLIDeterministicGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"subdiv", inPath, "-o", out, "-scheme", "catmull", "-levels", "2", "-crease-angle", "45", "-smooth", "2"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("kiln subdiv exit=%d stderr=%s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected bit-identical GLB output across runs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestSubdivCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())

	cases := [][]string{
		{"subdiv"},
		{"subdiv", inPath, "-scheme", "invalid"},
		{"subdiv", inPath, "-levels", "0"},
		{"subdiv", inPath, "-levels", "7"},
		{"subdiv", inPath, "-crease-angle", "200"},
		{"subdiv", inPath, "-smooth", "-1"},
		{"subdiv", inPath, "-poke-offset", "0.1"},
		{"subdiv", inPath, "-scheme", "simple", "-poke-offset", "0.1"},
		{"subdiv", inPath, "-scheme", "poke", "-poke-offset", "NaN"},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("argv=%v exit=%d, want ExitUsage (%d); stderr=%s", argv, code, clicore.ExitUsage, stderr.String())
		}
		if !strings.Contains(stderr.String(), "kiln subdiv:") {
			t.Fatalf("argv=%v expected error on stderr, got %q", argv, stderr.String())
		}
	}
}

func TestSubdivCLIPinBoundariesAndKeptNormals(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Z: -1}, {X: 1, Z: -1}, {X: 1, Z: 1}, {X: -1, Z: 1}},
		Normals:   []math3d.Vec3{{Y: 0.6, Z: 0.8}, {Y: 0.6, Z: 0.8}, {Y: 0.6, Z: 0.8}, {Y: 0.6, Z: 0.8}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
	clitest2.WriteTransformedTestGLB(t, inPath, "quad", quad, math3d.TransformIdentity())

	run := func(name string, args ...string) clitintmask.SubdivResult {
		t.Helper()
		outPath := filepath.Join(dir, name+".glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"subdiv", inPath, "-o", outPath, "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln subdiv %v exit=%d stderr=%s", args, code, stderr.String())
		}
		var doc clitintmask.SubdivResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	pinned := run("pinned", "-levels", "2", "-pin-boundaries")
	if !pinned.PinBoundaries || pinned.After.Triangles != 32 {
		t.Fatalf("pinned report %+v", pinned.SubdivReport)
	}
	for _, axis := range []int{0, 2} {
		if math.Abs(pinned.Bounds.Min[axis]+1) > 1e-6 || math.Abs(pinned.Bounds.Max[axis]-1) > 1e-6 {
			t.Fatalf("pinned axis %d bounds [%g, %g], want [-1, 1]", axis, pinned.Bounds.Min[axis], pinned.Bounds.Max[axis])
		}
	}
	free := run("free", "-levels", "2")
	if free.Bounds.Max[0] >= 1-1e-6 {
		t.Fatalf("free loop subdivision kept the border at %g; pinning is not what keeps it", free.Bounds.Max[0])
	}

	run("kept", "-scheme", "simple", "-recalc-normals=false")
	sc, ds, err := climesh.LoadMeshInput(filepath.Join(dir, "kept.glb"))
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload kept.glb: err=%v ds=%+v", err, ds)
	}
	for _, n := range sc.Built.Drawables[0].Parts[0].Mesh.Normals {
		if math.Abs(float64(n.Y)-0.6) > 1e-4 || math.Abs(float64(n.Z)-0.8) > 1e-4 {
			t.Fatalf("kept normal %v, want the input's (0, 0.6, 0.8)", n)
		}
	}
}

// The poke operation of the former kiln topo: every triangle splits into three around its centre, moved out along the face normal by -poke-offset.
func TestSubdivCLIPoke(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())

	run := func(name string, args ...string) clitintmask.SubdivResult {
		t.Helper()
		outPath := filepath.Join(dir, name+".glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"subdiv", inPath, "-o", outPath, "-json", "-scheme", "poke"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln subdiv -scheme poke %v exit=%d stderr=%s", args, code, stderr.String())
		}
		var doc clitintmask.SubdivResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	flat := run("flat")
	if flat.Scheme != "poke" || flat.Before.Triangles != 12 || flat.After.Triangles != 36 || flat.After.Vertices != flat.Before.Vertices+12 || flat.PokeOffset != 0 {
		t.Fatalf("poke report %+v", flat.SubdivReport)
	}
	for axis := range 3 {
		if math.Abs(flat.Bounds.Max[axis]-0.5) > 1e-5 {
			t.Fatalf("poke without an offset moved the bounds: %+v", flat.Bounds)
		}
	}
	if twice := run("twice", "-levels", "2"); twice.After.Triangles != 108 {
		t.Fatalf("poke -levels 2 report %+v", twice.SubdivReport)
	}
	out := run("out", "-poke-offset", "0.1")
	if out.After.Triangles != 36 || out.PokeOffset != 0.1 {
		t.Fatalf("poke -poke-offset report %+v", out.SubdivReport)
	}
	if math.Abs(out.Bounds.Max[0]-0.6) > 1e-4 {
		t.Fatalf("poke -poke-offset 0.1 max X = %v, want 0.6", out.Bounds.Max[0])
	}
}

// TestSubdivCLILimitOfPolygonCage subdivides a pentagonal prism written as polygons: each face gives as many quads as it has corners, the default limit surface is as tall at level 1 as at level 4, and -limit=false comes down to it from outside.
func TestSubdivCLILimitOfPolygonCage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "prism.obj")
	var obj strings.Builder
	for _, y := range []float64{-1, 1} {
		for i := range 5 {
			s, c := math.Sincos(2 * math.Pi * float64(i) / 5)
			fmt.Fprintf(&obj, "v %g %g %g\n", c, y, s)
		}
	}
	obj.WriteString("f 1 2 3 4 5\nf 10 9 8 7 6\n")
	for i := range 5 {
		j := (i + 1) % 5
		fmt.Fprintf(&obj, "f %d %d %d %d\n", i+1, i+6, j+6, j+1)
	}
	if err := os.WriteFile(in, []byte(obj.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	height := func(level string, args ...string) float64 {
		var stdout, stderr bytes.Buffer
		argv := append([]string{"subdiv", in, "-scheme", "catmull", "-levels", level, "-o", filepath.Join(dir, "out.glb"), "-json"}, args...)
		if code := cliassetgraph.Run(argv, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", argv, code, stderr.String(), stdout.String())
		}
		var doc clitintmask.SubdivResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if level == "1" && doc.After.Triangles != 60 {
			t.Errorf("%d triangles at level 1, want 60 for the 30 quads of two pentagons and five quads", doc.After.Triangles)
		}
		return doc.Bounds.Max[1]
	}
	one, four := height("1"), height("4")
	if math.Abs(one-four) > 1e-5 {
		t.Errorf("the limit surface is %.6f high at level 1 and %.6f at level 4", one, four)
	}
	if outside, near := height("1", "-limit=false"), height("4", "-limit=false"); outside < one+0.05 || near < four || near > four+0.01 {
		t.Errorf("without the limit the surface is %.4f high at level 1 and %.4f at level 4, want it to come down to %.4f", outside, near, four)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"subdiv", in, "-scheme", "loop", "-limit"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("-limit with -scheme loop exits %d, want a usage error", code)
	}
}
