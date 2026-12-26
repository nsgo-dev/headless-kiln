package clitests15

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// smallBox writes a box from lo to hi under a node placed by xform.
func smallBox(t *testing.T, path string, lo, hi math3d.Vec3, xform math3d.Transform) {
	t.Helper()
	clitest2.WriteTransformedTestGLB(t, path, "box", clitest2.MakeCLIBoxMesh(lo, hi), xform)
}

// smallExtent returns the size of the .glb at path with its node transforms applied.
func smallExtent(t *testing.T, path string) math3d.Vec3 {
	t.Helper()
	sc, _, err := climesh.LoadAssetScene(path)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}, math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for _, d := range sc.Built.Drawables {
		world := d.Node.WorldMatrix()
		for i := range d.Parts {
			for _, p := range d.Parts[i].Mesh.Positions {
				p = world.TransformPoint(p)
				lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
				hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
			}
		}
	}
	return hi.Sub(lo)
}

// TestBisectDefault cuts a model standing on the ground at its middle, and a plane that misses the model says so.
func TestBisectDefault(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "abacus.glb"), filepath.Join(dir, "b.glb")
	smallBox(t, in, math3d.Vec3{X: -0.5, Z: -0.5}, math3d.Vec3{X: 0.5, Y: 2, Z: 0.5}, math3d.TransformIdentity())
	if code, _, stderr := clitest1.RunCapture(t, "bisect", in, "-o", out); code != clicore.ExitOK {
		t.Fatalf("bisect: exit %d\n%s", code, stderr)
	}
	if got := smallExtent(t, out); math.Abs(float64(got.Y)-1) > 1e-5 {
		t.Errorf("the half is %g m tall, want 1", got.Y)
	}
	if code, _, stderr := clitest1.RunCapture(t, "bisect", in, "-offset", "0.5", "-keep", "inner", "-o", out); code != clicore.ExitOK {
		t.Fatalf("bisect -offset: exit %d\n%s", code, stderr)
	}
	if got := smallExtent(t, out); math.Abs(float64(got.Y)-0.5) > 1e-5 {
		t.Errorf("-offset 0.5 leaves %g m, want the lowest 0.5 m", got.Y)
	}
	for _, args := range [][]string{{"-offset", "5", "-keep", "outer"}, {"-offset", "-5", "-keep", "inner"}} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"bisect", in, "-o", filepath.Join(dir, "miss.glb")}, args...)...)
		if code != clicore.ExitFailed || !strings.Contains(stderr, "misses its bounds") {
			t.Errorf("bisect %v: exit %d, want exit %d and why nothing is left\n%s", args, code, clicore.ExitFailed, stderr)
		}
	}
}

// TestMeshquantizeGridWorld holds that -grid snaps where the node puts the vertices, not in the mesh's own units.
func TestMeshquantizeGridWorld(t *testing.T) {
	dir := t.TempDir()
	for name, scale := range map[string]float32{"metres": 1, "centimetres": 0.01} {
		in, out := filepath.Join(dir, name+".glb"), filepath.Join(dir, name+"-q.glb")
		half := 0.515 / scale
		xform := math3d.TransformIdentity()
		xform.Scale = math3d.Vec3{X: scale, Y: scale, Z: scale}
		smallBox(t, in, math3d.Vec3{X: -half, Y: -half, Z: -half}, math3d.Vec3{X: half, Y: half, Z: half}, xform)
		if code, _, stderr := clitest1.RunCapture(t, "meshquantize", in, "-grid", "0.5", "-o", out); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s", name, code, stderr)
		}
		if got := smallExtent(t, out); math.Abs(float64(got.X)-1) > 1e-5 || math.Abs(float64(got.Y)-1) > 1e-5 || math.Abs(float64(got.Z)-1) > 1e-5 {
			t.Errorf("%s: the 1.03 m box measures %v, want 1 m", name, got)
		}
	}
}

// TestOptimizeDefaultOutputs: optimize and glbopt of one model write two files.
func TestOptimizeDefaultOutputs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	smallBox(t, in, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.TransformIdentity())
	t.Chdir(dir)
	for cmd, want := range map[string]string{"optimize": "box-optimized.glb", "glbopt": "box-glbopt.glb"} {
		if code, _, stderr := clitest1.RunCapture(t, cmd, in); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s", cmd, code, stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "out", want)); err != nil {
			t.Errorf("%s: %v", cmd, err)
		}
	}
}

// TestConvertMissingInput: the error of a model that is not there names it, not the scene the loader wraps it in.
func TestConvertMissingInput(t *testing.T) {
	for _, ext := range []string{".obj", ".stl", ".gltf", ".fbx", ".ply"} {
		in := filepath.Join(t.TempDir(), "gone"+ext)
		code, _, stderr := clitest1.RunCapture(t, "convert", in)
		if code != clicore.ExitFailed || !strings.Contains(stderr, "gone"+ext) || strings.Contains(stderr, "probe") {
			t.Errorf("convert %s: exit %d, stderr %q", ext, code, stderr)
		}
	}
}

// TestFileErrorsExit1 holds that an unreadable file fails with exit 1 and an output extension a command cannot write is a wrong call, exit 2, before the input is read.
func TestFileErrorsExit1(t *testing.T) {
	dir := t.TempDir()
	gone := func(name string) string { return filepath.Join(dir, "gone"+name) }
	for _, tc := range []struct {
		code int
		args []string
	}{
		{clicore.ExitFailed, []string{"texblur", gone(".png"), "-o", filepath.Join(dir, "x.png")}},
		{clicore.ExitUsage, []string{"texblur", gone(".png"), "-o", filepath.Join(dir, "x.glb")}},
		{clicore.ExitUsage, []string{"texpack", "-r", gone(".png"), "-o", filepath.Join(dir, "x.txt")}},
		{clicore.ExitUsage, []string{"texblend", gone(".png"), gone(".png"), "-o", filepath.Join(dir, "x.txt")}},
		{clicore.ExitUsage, []string{"dilate", gone(".png"), "-o", filepath.Join(dir, "x.txt")}},
		{clicore.ExitUsage, []string{"scopes", gone(".png"), "-o", filepath.Join(dir, "x.txt")}},
		{clicore.ExitFailed, []string{"assetgraph", gone("")}},
		{clicore.ExitFailed, []string{"tilemap3d", gone(".tmj"), "-mapping", gone(".yaml"), "-o", filepath.Join(dir, "x.scene.yaml")}},
	} {
		if code, _, stderr := clitest1.RunCapture(t, tc.args...); code != tc.code {
			t.Errorf("%v: exit %d, want %d\n%s", tc.args, code, tc.code, stderr)
		}
	}
}
