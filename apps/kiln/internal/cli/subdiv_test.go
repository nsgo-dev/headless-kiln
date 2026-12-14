package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLISubdivCube() render3d.Mesh {
	corners := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	faces := [][4]int{
		{0, 3, 2, 1}, // -Z
		{4, 5, 6, 7}, // +Z
		{0, 1, 5, 4}, // -Y
		{3, 7, 6, 2}, // +Y
		{0, 4, 7, 3}, // -X
		{1, 2, 6, 5}, // +X
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	for _, f := range faces {
		off := uint32(len(pos))
		for k, ci := range f {
			pos = append(pos, corners[ci])
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestSubdivCLISchemesAndJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	writeTransformedTestGLB(t, inPath, "cube", makeCLISubdivCube(), math3d.TransformIdentity())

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
			code := Run(argv, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln subdiv exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc subdivResult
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
			sc, ds, err := loadMeshInput(outPath)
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
	writeTransformedTestGLB(t, inPath, "cube", makeCLISubdivCube(), math3d.TransformIdentity())

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"subdiv", inPath, "-o", out, "-scheme", "catmull", "-levels", "2", "-crease-angle", "45", "-smooth", "2"}, nil, &stdout, &stderr)
		if code != ExitOK {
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
	writeTransformedTestGLB(t, inPath, "cube", makeCLISubdivCube(), math3d.TransformIdentity())

	cases := [][]string{
		{"subdiv"},
		{"subdiv", inPath, "-scheme", "invalid"},
		{"subdiv", inPath, "-levels", "0"},
		{"subdiv", inPath, "-levels", "5"},
		{"subdiv", inPath, "-crease-angle", "200"},
		{"subdiv", inPath, "-smooth", "-1"},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(argv, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("argv=%v exit=%d, want ExitUsage (%d); stderr=%s", argv, code, ExitUsage, stderr.String())
		}
		if !strings.Contains(stderr.String(), "kiln subdiv:") {
			t.Fatalf("argv=%v expected error on stderr, got %q", argv, stderr.String())
		}
	}
}
