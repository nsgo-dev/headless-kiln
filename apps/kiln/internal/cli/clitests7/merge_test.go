package clitests7

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMergeCLI(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.glb")
	pathB := filepath.Join(dir, "b.glb")
	outOrigin := filepath.Join(dir, "combined.glb")
	outRow := filepath.Join(dir, "row.glb")

	sharedColor := math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.7, W: 1}
	clitest2.WriteMergeTestCubeGLB(t, pathA, "cube_a", sharedColor)
	clitest2.WriteMergeTestCubeGLB(t, pathB, "cube_b", sharedColor)

	// 1. Default origin merge with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"merge", pathA, pathB, "-o", outOrigin, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("merge -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal merge JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("merge JSON ok=false: %+v", doc)
	}
	if doc.Inputs != 2 || doc.PrimitivesBefore != 2 || doc.PrimitivesAfter != 1 {
		t.Fatalf("unexpected primitive counts: %+v", doc.MeshMergeReport)
	}
	if doc.MaterialsBefore != 2 || doc.MaterialsAfter != 1 {
		t.Fatalf("unexpected material counts: %+v", doc.MeshMergeReport)
	}
	if doc.TrianglesTotal != 24 {
		t.Fatalf("TrianglesTotal = %d, want 24", doc.TrianglesTotal)
	}

	raw, err := os.ReadFile(outOrigin)
	if err != nil {
		t.Fatalf("read combined GLB: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load combined GLB: %v", err)
	}
	if len(gd.Materials) != 1 {
		t.Fatalf("loaded glTF materials = %d, want 1", len(gd.Materials))
	}

	// 2. Row layout with -spacing 1.0.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-layout", "row", "-spacing", "1.0", "-o", outRow, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("merge -layout row exited %d: stderr=%s", code, stderr.String())
	}
	var rowDoc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &rowDoc); err != nil {
		t.Fatalf("unmarshal row JSON: %v", err)
	}
	if rowDoc.Layout != "row" {
		t.Fatalf("layout = %q, want row", rowDoc.Layout)
	}
	if rowDoc.Bounds == nil || math.Abs(rowDoc.Bounds.Size[0]-3.0) > 1e-4 {
		t.Fatalf("row bounds = %+v, want Size.X ≈ 3.0", rowDoc.Bounds)
	}

	// 3. Usage error without inputs; one input batches its own primitives.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", "-o", outOrigin}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge without inputs exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code = cliassetgraph.Run([]string{"merge", pathA, "-o", filepath.Join(dir, "one.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("merge with 1 input exited %d: stderr=%s", code, stderr.String())
	}

	// 3b. -dedup-verts welds the two coincident cubes' shared vertices; -recalc-normals keeps a unit normal on each.
	stdout.Reset()
	stderr.Reset()
	outWeld := filepath.Join(dir, "welded.glb")
	if code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-dedup-verts", "-recalc-normals", "-o", outWeld, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("merge -dedup-verts exited %d: stderr=%s", code, stderr.String())
	}
	var weldDoc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &weldDoc); err != nil {
		t.Fatalf("unmarshal -dedup-verts JSON: %v", err)
	}
	if weldDoc.VerticesTotal*2 != doc.VerticesTotal || weldDoc.TrianglesTotal != doc.TrianglesTotal {
		t.Fatalf("-dedup-verts: %d verts %d tris, want %d and %d", weldDoc.VerticesTotal, weldDoc.TrianglesTotal, doc.VerticesTotal/2, doc.TrianglesTotal)
	}

	// 4. Usage error when missing -o.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge without -o exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}

	// 5. Usage error on invalid -layout.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-layout", "bogus", "-o", outOrigin}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge with invalid -layout exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}
}

// TestMergeTakesOverSnap holds merge to the bounds and the per-input moves snap gave for the same three boxes, none of them standing at the origin.
func TestMergeTakesOverSnap(t *testing.T) {
	dir := t.TempDir()
	args := []string{"merge"}
	for _, b := range []struct {
		name     string
		at, half [3]float64
	}{{"a", [3]float64{1, 2, 3}, [3]float64{1, 0.5, 1}}, {"b", [3]float64{-2, 0, 1}, [3]float64{0.5, 1, 0.25}}, {"c", [3]float64{4, 1, 0}, [3]float64{0.25, 0.25, 1.5}}} {
		var sb strings.Builder
		for i := range 8 {
			fmt.Fprintf(&sb, "v %g %g %g\n", b.at[0]+b.half[0]*float64((i&1)*2-1), b.at[1]+b.half[1]*float64((i>>1&1)*2-1), b.at[2]+b.half[2]*float64((i>>2)*2-1))
		}
		sb.WriteString("f 1 3 4 2\nf 5 6 8 7\nf 1 2 6 5\nf 3 7 8 4\nf 1 5 7 3\nf 2 4 8 6\n")
		in := filepath.Join(dir, b.name+".obj")
		if err := os.WriteFile(in, []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, in)
	}
	args = append(args, "-o", filepath.Join(dir, "out.glb"), "-dedup-materials=false", "-merge-by-material=false", "-json")
	for _, tc := range []struct {
		old, now string
		offsets  [3][3]float64
		min, max [3]float64
	}{
		{"", "-layout stack-y -center", [3][3]float64{{-1, -1.5, -3}, {2, 2, -1}, {-4, 2.25, 0}}, [3]float64{-1, 0, -1.5}, [3]float64{1, 3.5, 1.5}},
		{"-gap 0.25 -align min -center-xz=false", "-layout stack-y -spacing 0.25 -align min", [3][3]float64{{0, -1.5, -2}, {2.5, 2.25, -0.75}, {-3.75, 2.75, 1.5}}, [3]float64{}, [3]float64{2, 4, 3}},
		{"-layout row-x -gap 0.5 -align max", "-layout row -align max -center", [3][3]float64{{-2.25, -1.5, -2.5}, {2.75, 1, 0.25}, {-2, -0.75, 0}}, [3]float64{-2.25, 0, -1.5}, [3]float64{2.25, 2, 1.5}},
		{"-layout row-z -center-xz=false", "-layout row-z -spacing 0", [3][3]float64{{-1, -1.5, -2}, {2, 1, 1.25}, {-4, -0.75, 4}}, [3]float64{-1, 0, 0}, [3]float64{1, 2, 5.5}},
		{"-layout grid -cols 1 -gap 1 -align min", "-layout grid -cols 1 -spacing 1 -align min -center", [3][3]float64{{-1, -1.5, -5.75}, {1.5, 1, -1.5}, {-4.75, -0.75, 2.25}}, [3]float64{-1, 0, -3.75}, [3]float64{1, 2, 3.75}},
		{"-layout grid -center-xz=false", "-layout grid -spacing 0", [3][3]float64{{0, -1.5, -2}, {4.5, 1, 0}, {-3, -0.75, 3.5}}, [3]float64{}, [3]float64{3, 2, 5}},
		{"-layout circle -gap 0.5", "-layout circle -center", [3][3]float64{{0.283463, -1.5, -2.375}, {0.216537, 1, 1.395691}, {-5.783463, -0.75, -1.145691}}, [3]float64{-2.283463, 0, -2.645691}, [3]float64{2.283463, 2, 2.645691}},
		{"-layout circle -radius 4 -center-xz=false", "-layout circle -radius 4", [3][3]float64{{3, -1.5, -3}, {0, 1, 2.464102}, {-6, -0.75, -3.464102}}, [3]float64{-2.5, 0, -4.964102}, [3]float64{5, 2, 3.714102}},
	} {
		t.Run(tc.now, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(append(slices.Clone(args), strings.Fields(tc.now)...), nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s\n%s", code, &stdout, &stderr)
			}
			var doc clipose.MergeResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			near := func(a, b [3]float64) bool {
				return math.Abs(a[0]-b[0]) < 1e-5 && math.Abs(a[1]-b[1]) < 1e-5 && math.Abs(a[2]-b[2]) < 1e-5
			}
			if doc.PrimitivesAfter != 3 || doc.MaterialsAfter != 3 || doc.TrianglesTotal != 36 {
				t.Errorf("%d primitives, %d materials and %d triangles, want 3, 3 and 36", doc.PrimitivesAfter, doc.MaterialsAfter, doc.TrianglesTotal)
			}
			if !near(doc.Bounds.Min, tc.min) || !near(doc.Bounds.Max, tc.max) {
				t.Errorf("bounds %v to %v, snap %s gave %v to %v", doc.Bounds.Min, doc.Bounds.Max, tc.old, tc.min, tc.max)
			}
			for i, p := range doc.Placements {
				if !near(p.Offset, tc.offsets[i]) || p.Input != args[1+i] {
					t.Errorf("input %d (%s) moved by %v, snap %s moved it by %v", i, p.Input, p.Offset, tc.old, tc.offsets[i])
				}
			}
		})
	}
	for _, flags := range []string{"-align min", "-layout circle -align min", "-layout grid -align left", "-cols 2", "-layout grid -cols -1", "-layout row -radius 2", "-layout circle -radius -1"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(slices.Clone(args), strings.Fields(flags)...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("merge %s: exit %d, want %d", flags, code, clicore.ExitUsage)
		}
	}
}
