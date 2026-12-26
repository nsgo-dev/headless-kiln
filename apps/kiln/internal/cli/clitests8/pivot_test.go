package clitests8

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestPivotCLIOriginAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-pivot.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "prop",
		clitest2.MakeCLIBoxMesh(math3d.Vec3{X: 2, Y: 1, Z: 4}, math3d.Vec3{X: 4, Y: 3, Z: 6}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"pivot", inPath, "-origin", "bottom-center", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "pivot" || !doc.TransformsBaked {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if doc.PivotShift != (scenecore2.Vec{-3, -1, -5}) {
		t.Fatalf("pivotShift = %v, want [-3, -1, -5]", doc.PivotShift)
	}
	if doc.NewBounds == nil || doc.NewBounds.Min != (scenecore2.Vec{-1, 0, -1}) || doc.NewBounds.Max != (scenecore2.Vec{1, 2, 1}) {
		t.Fatalf("newBounds = %+v, want [-1,0,-1]..[1,2,1]", doc.NewBounds)
	}

	// Reload output GLB and verify its world bounds match.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 && reloaded == nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	bb, ok := scenemesh.RestWorldBounds(reloaded.Built)
	if !ok {
		t.Fatal("reloaded GLB has no bounds")
	}
	if math.Abs(float64(bb.Min.Y)) > 1e-4 || math.Abs(float64(bb.Center().X)) > 1e-4 || math.Abs(float64(bb.Center().Z)) > 1e-4 {
		t.Fatalf("reloaded GLB bounds not grounded/centered: %v", bb)
	}
}

func TestPivotCLIApplyTransformsAndSnapGrid(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "wall-snapped.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "wall",
		clitest2.MakeCLIBoxMesh(math3d.Vec3{X: 0.03, Y: 0.02, Z: 0.01}, math3d.Vec3{X: 1.04, Y: 2.01, Z: 0.52}),
		math3d.Transform{
			Pos:   math3d.Vec3{X: 1.5, Y: 0.5, Z: -0.5},
			Rot:   math3d.QuatIdentity(),
			Scale: math3d.Vec3{X: -1, Y: 1, Z: 1},
		},
	)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"pivot", inPath, "-origin", "bottom-center", "-snap-grid", "0.25", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || !doc.TransformsBaked || doc.FlippedParts != 1 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if doc.SnapGrid != 0.25 || doc.SnappedVertices == 0 {
		t.Fatalf("expected grid snap stats, got %+v", doc)
	}

	reloaded, _, err := climesh.LoadMeshInput(outPath)
	if err != nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	for _, d := range reloaded.Built.Drawables {
		if d.Node.WorldMatrix() != math3d.Mat4Identity() {
			t.Fatalf("expected identity transform on reloaded node %q, got %v", d.Object, d.Node.WorldMatrix())
		}
		for _, p := range d.Parts {
			for vi, pos := range p.Mesh.Positions {
				for _, c := range []float32{pos.X, pos.Y, pos.Z} {
					rem := math.Abs(float64(c)/0.25 - math.Round(float64(c)/0.25))
					if rem > 1e-4 {
						t.Fatalf("reloaded vertex %d coord %v not on 0.25 grid", vi, c)
					}
				}
			}
		}
	}
}

func TestPivotCLICursorAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-cursor.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "box",
		clitest2.MakeCLIBoxMesh(math3d.Vec3{X: 1, Y: 2, Z: 3}, math3d.Vec3{X: 2, Y: 3, Z: 4}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"pivot", inPath, "-origin", "cursor", "-cursor", "1,2,3", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pivot cursor exit=%d stderr=%s", code, stderr.String())
	}
	var doc clipose.PivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.PivotShift != (scenecore2.Vec{-1, -2, -3}) {
		t.Fatalf("cursor shift = %v, want [-1, -2, -3]", doc.PivotShift)
	}

	badCases := [][]string{
		{"pivot"},
		{"pivot", inPath, "-origin", "invalid"},
		{"pivot", inPath, "-units", "parsec"},
		{"pivot", inPath, "-scale", "0"},
		{"pivot", inPath, "-scale", "-2"},
		{"pivot", inPath, "-fit-height", "-1"},
		{"pivot", inPath, "-offset", "1,2"},
		{"pivot", inPath, "-offset", "1,bad,3"},
		{"pivot", inPath, "-origin", "cursor"},
		{"pivot", inPath, "-cursor", "1,2,3"},
		{"pivot", inPath, "-origin", "cursor", "-cursor", "1,2"},
		{"pivot", inPath, "-snap-grid", "-0.1"},
		{"pivot", inPath, "-origin-y", "middle"},
		{"pivot", inPath, "-fit-size", "-1"},
		{"pivot", inPath, "-fit-size", "1", "-fit-height", "1"},
		{"pivot", inPath, "-fit-axis", "x"},
		{"pivot", inPath, "-fit-size", "1", "-fit-axis", "w"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if c := cliassetgraph.Run(args, nil, &stdout, &stderr); c != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, c, clicore.ExitUsage, stderr.String())
		}
	}
}

func TestPivotCLIGameEngineNormalize(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "raw.glb")
	outPath := filepath.Join(dir, "ready.glb")

	// 100cm x 200cm x 100cm off-center mesh in Z-up-like coords.
	clitest2.WriteTransformedTestGLB(t, inPath, "raw",
		clitest2.MakeCLIBoxMesh(math3d.Vec3{X: 10, Y: 5, Z: 3}, math3d.Vec3{X: 12, Y: 7, Z: 5}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"pivot", inPath,
		"-origin", "bottom-center",
		"-fit-height", "4.0",
		"-rotate-y", "90",
		"-axis-convert", "z-up-to-y-up",
		"-offset", "0,0.5,0",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "pivot" {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Origin != "bottom-center" || doc.AxisConvert != "z-up-to-y-up" || doc.RotateYDeg != 90 {
		t.Fatalf("unexpected metadata: origin=%q axis=%q rotateY=%v", doc.Origin, doc.AxisConvert, doc.RotateYDeg)
	}
	if math.Abs(doc.ScaleApplied-2.0) > 1e-4 {
		t.Fatalf("scaleApplied = %v, want 2.0", doc.ScaleApplied)
	}
	if math.Abs(doc.BoundsAfter.Size[1]-4.0) > 1e-4 {
		t.Fatalf("boundsAfter height = %v, want 4.0", doc.BoundsAfter.Size[1])
	}
	if math.Abs(doc.BoundsAfter.Min[1]-0.5) > 1e-4 {
		t.Fatalf("boundsAfter minY = %v, want 0.5 (offset applied after bottom-center)", doc.BoundsAfter.Min[1])
	}
	if doc.Vertices != 24 || doc.Triangles != 12 {
		t.Fatalf("counts = (%d verts, %d tris), want (24, 12)", doc.Vertices, doc.Triangles)
	}
}

// TestPivotCLIMaxCornerOriginYFitSize fits the box's X extent to 2 m, moves its max corner to the origin on X and Z, and leaves its height where the scale put it.
func TestPivotCLIMaxCornerOriginYFitSize(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-fit.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "box",
		clitest2.MakeCLIBoxMesh(math3d.Vec3{X: 1, Y: 2, Z: 3}, math3d.Vec3{X: 2, Y: 3, Z: 4}),
		math3d.TransformIdentity(),
	)
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"pivot", inPath, "-origin", "max-corner", "-origin-y", "keep", "-fit-size", "2", "-fit-axis", "x", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s", code, stderr.String())
	}
	var doc clipose.PivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Origin != "max-corner" || doc.OriginY != "keep" || doc.FitAxis != "x" || math.Abs(doc.ScaleApplied-2) > 1e-9 || doc.NewBounds == nil {
		t.Fatalf("unexpected pivot result: %s", stdout.String())
	}
	wantMin, wantMax := scenecore2.Vec{-2, 4, -2}, scenecore2.Vec{0, 6, 0}
	for k := range 3 {
		if math.Abs(doc.NewBounds.Min[k]-wantMin[k]) > 1e-4 || math.Abs(doc.NewBounds.Max[k]-wantMax[k]) > 1e-4 {
			t.Fatalf("new bounds %v..%v, want %v..%v", doc.NewBounds.Min, doc.NewBounds.Max, wantMin, wantMax)
		}
	}
}

// TestPivotTakesOverFitscale holds each flag kiln fitscale had to the pivot flags that replaced it: want is the bounds and the summed absolute normals fitscale wrote for the same irregular tetrahedron.
func TestPivotTakesOverFitscale(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tetra.obj")
	obj := "v 1.5 0.5 -3\nv 2.75 0.75 -2.5\nv 1.75 2.5 -4.5\nv 2.25 1 -1\nvn -0.6 -0.8 0\nvn 0.8 0 0.6\nvn 0 0.6 -0.8\nvn 0.48 0.6 0.64\nf 1//1 3//3 2//2\nf 1//1 2//2 4//4\nf 2//2 3//3 4//4\nf 3//3 1//1 4//4\n"
	if err := os.WriteFile(in, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		old, now string
		want     [9]float64
	}{
		{"-height 1.8 -yaw 30", "-fit-height 1.8 -rotate-y 30", [9]float64{-0.982356, 0, -1.25149, 0.982356, 1.8, 1.25149, 2.64813, 2, 1.42669}},
		{"-width 2 -zup-to-yup", "-fit-size 2 -fit-axis x -axis-convert z-up-to-y-up", [9]float64{-1, 0, -1.6, 1, 5.6, 1.6, 1.88, 2.04, 2}},
		{"-depth 3 -center-y", "-fit-size 3 -fit-axis z -origin center", [9]float64{-0.535714, -0.857143, -1.5, 0.535714, 0.857143, 1.5, 1.88, 2, 2.04}},
		{"-fit 2 -ground=false", "-fit-size 2 -origin-y keep", [9]float64{-0.357143, 0.285714, -1, 0.357143, 1.42857, 1, 1.88, 2, 2.04}},
		{"-fit-box 1,2,1", "-fit-box 1,2,1", [9]float64{-0.178571, 0, -0.5, 0.178571, 0.571429, 0.5, 1.88, 2, 2.04}},
		{"-fit-box 1,2,1 -stretch -center-xz=false", "-fit-box 1,2,1 -stretch -origin keep -origin-y bottom", [9]float64{1.2, 0, -1.28571, 2.2, 2, -0.285714, 1.36436, 1.18955, 2.81582}},
		{"-scale 3 -center-xz=false -ground=false", "-scale 3 -origin keep", [9]float64{4.5, 1.5, -13.5, 8.25, 7.5, -3, 1.88, 2, 2.04}},
	} {
		t.Run(tc.old, func(t *testing.T) {
			out := filepath.Join(dir, "out.glb")
			args := append([]string{"pivot", in, "-o", out, "-json"}, strings.Fields(tc.now)...)
			if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("kiln %s: exit %d\n%s\n%s", strings.Join(args, " "), code, stdout, stderr)
			}
			sc, _, err := climesh.LoadMeshInput(out)
			if err != nil {
				t.Fatal(err)
			}
			inf := math.Inf(1)
			got := [9]float64{inf, inf, inf, -inf, -inf, -inf}
			m := sc.Built.Drawables[0].Parts[0].Mesh
			for i, p := range m.Positions {
				n := m.Normals[i]
				for k, v := range [3]float32{p.X, p.Y, p.Z} {
					got[k], got[3+k] = min(got[k], float64(v)), max(got[3+k], float64(v))
				}
				for k, v := range [3]float32{n.X, n.Y, n.Z} {
					got[6+k] += math.Abs(float64(v))
				}
			}
			for k := range got {
				if math.Abs(got[k]-tc.want[k]) > 1e-4 {
					t.Fatalf("pivot %s gives %v, fitscale %s gave %v", tc.now, got, tc.old, tc.want)
				}
			}
		})
	}
}

// TestPivotFitUsage checks the flags pivot took over from fitscale refuse the combinations that would drop one, and that -apply-transforms says why it is gone.
func TestPivotFitUsage(t *testing.T) {
	in := filepath.Join(t.TempDir(), "in.obj")
	if err := os.WriteFile(in, []byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ flags, want string }{
		{"-stretch", "-fit-box"},
		{"-fit-box 1,2", "-fit-box"},
		{"-fit-box 1,0,2", "-fit-box"},
		{"-fit-box 1,2,3 -fit-height 1", "-fit-box"},
		{"-fit-size 2 -scale 3", "-scale"},
		{"-apply-transforms=false", "-apply-transforms was removed"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"pivot", in}, strings.Fields(tc.flags)...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("pivot %s: exit %d, want a usage error naming %q:\n%s", tc.flags, code, tc.want, stderr)
		}
	}
}
