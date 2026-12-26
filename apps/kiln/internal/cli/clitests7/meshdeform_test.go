package clitests7

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdefcliPositions(t *testing.T, path string) []math3d.Vec3 {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var out []math3d.Vec3
	for _, d := range sc.Built.Drawables {
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				out = append(out, wm.TransformPoint(v))
			}
		}
	}
	return out
}

func TestMeshDeformCLI(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := clitest2.MdefcliSphere(0.8, 12, 16)
	clitest2.MdefcliWriteGLB(t, target, "ball", sp, si, nil)
	rest := filepath.Join(dir, "cage.glb")
	bp, bi := clitest2.MdefcliBox(nil)
	clitest2.MdefcliWriteGLB(t, rest, "cage", bp, bi, nil)
	affine := func(p [3]float64) [3]float64 {
		return [3]float64{1.5*p[0] + 0.2*p[1] + 0.3, 0.8 * p[1], p[2] + 0.1*p[0] - 0.2}
	}
	deformed := filepath.Join(dir, "cage-deformed.glb")
	dp, _ := clitest2.MdefcliBox(affine)
	clitest2.MdefcliWriteGLB(t, deformed, "cage", dp, bi, nil)

	out := filepath.Join(dir, "out.glb")
	code, doc, stderr := clitest2.MdefcliRun(t, target, "-cage", rest, "-deformed", deformed, "-o", out, "-json")
	if code != clicore.ExitOK || !doc.OK || doc.File != out || doc.Bind != "mvc" || !doc.CageClosed || doc.CageTriangles != 48 || doc.CageVertices != 26 || doc.VerticesMoved == 0 || doc.VerticesOutside != 0 {
		t.Fatalf("exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
	before := mdefcliPositions(t, target)
	after := mdefcliPositions(t, out)
	if len(after) != len(before) {
		t.Fatalf("vertex count %d -> %d", len(before), len(after))
	}
	for i := range before {
		w := affine([3]float64{float64(before[i].X), float64(before[i].Y), float64(before[i].Z)})
		if d := after[i].Sub(math3d.Vec3{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2])}).Len(); d > 1e-5 {
			t.Fatalf("vertex %d off the affine map by %g", i, d)
		}
	}

	// The same run is byte-identical.
	out2 := filepath.Join(dir, "out2.glb")
	if code, _, stderr := clitest2.MdefcliRun(t, target, "-cage", rest, "-deformed", deformed, "-o", out2); code != clicore.ExitOK {
		t.Fatalf("second run exit %d: %s", code, stderr)
	}
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(out2)
	if !bytes.Equal(a, b) {
		t.Fatal("output differs between identical runs")
	}

	// A larger target pokes out of the cage, which the report counts and warns about.
	big := filepath.Join(dir, "big.glb")
	gp, gi := clitest2.MdefcliSphere(1.4, 8, 12)
	clitest2.MdefcliWriteGLB(t, big, "big", gp, gi, nil)
	code, doc, _ = clitest2.MdefcliRun(t, big, "-cage", rest, "-deformed", deformed, "-o", filepath.Join(dir, "big.obj"), "-json")
	if code != clicore.ExitOK || doc.VerticesOutside == 0 || len(doc.Warnings) == 0 {
		t.Fatalf("outside: exit %d doc %+v", code, doc)
	}
}

func TestMeshDeformCLIAnim(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := clitest2.MdefcliSphere(0.8, 8, 12)
	clitest2.MdefcliWriteGLB(t, target, "ball", sp, si, nil)
	cage := filepath.Join(dir, "cage-anim.glb")
	bp, bi := clitest2.MdefcliBox(nil)
	clitest2.MdefcliWriteGLB(t, cage, "cage", bp, bi, func(n *scene3d.Node) []scenemodel.GLBAnimation {
		return []scenemodel.GLBAnimation{{
			Name:     "lift",
			Times:    []float32{0, 1},
			Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {Y: 2}}}},
		}}
	})

	out := filepath.Join(dir, "anim.glb")
	code, doc, stderr := clitest2.MdefcliRun(t, target, "-cage", cage, "-bake-morphs", "-fps", "4", "-o", out, "-json")
	if code != clicore.ExitOK || !doc.Animated || doc.Clip != "lift" || doc.Frames != 5 || doc.MorphTargets != 5 || doc.FPS != 4 || doc.CageMoved != 26 {
		t.Fatalf("exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	targets := d.MorphTargets(0)
	if len(targets) != 5 {
		t.Fatalf("morph targets %d", len(targets))
	}
	for f, mt := range targets {
		want := 2 * float32(f) / 4
		for i, dp := range mt.Positions {
			if math.Abs(float64(dp.Y-want)) > 1e-5 || math.Abs(float64(dp.X)) > 1e-5 || math.Abs(float64(dp.Z)) > 1e-5 {
				t.Fatalf("frame %d vertex %d delta %v, want y %v", f, i, dp, want)
			}
		}
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	if len(clips) != 1 || clips[0].Animation.Name != "lift" {
		t.Fatalf("clips %+v", clips)
	}

	// The output carries morph targets, so baking onto it again is refused.
	if code, _, _ := clitest2.MdefcliRun(t, out, "-cage", cage, "-bake-morphs", "-o", filepath.Join(dir, "again.glb")); code != clicore.ExitUsage {
		t.Fatalf("rebake onto morph targets: exit %d", code)
	}
}

func TestMeshDeformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := clitest2.MdefcliSphere(0.8, 6, 8)
	clitest2.MdefcliWriteGLB(t, target, "ball", sp, si, nil)
	rest := filepath.Join(dir, "cage.glb")
	bp, bi := clitest2.MdefcliBox(nil)
	clitest2.MdefcliWriteGLB(t, rest, "cage", bp, bi, nil)
	other := filepath.Join(dir, "other.glb")
	clitest2.MdefcliWriteGLB(t, other, "cage", sp, si, nil)
	open := filepath.Join(dir, "open.glb")
	clitest2.MdefcliWriteGLB(t, open, "cage", bp, bi[24:], nil)
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{},
		{target, target},
		{target, "-deformed", rest, "-o", out},
		{target, "-cage", rest, "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-bake-morphs", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-fps", "10", "-o", out},
		{target, "-cage", rest, "-bake-morphs", "-fps", "0", "-o", out},
		{target, "-cage", rest, "-bake-morphs", "-o", filepath.Join(dir, "out.obj")},
		{target, "-cage", rest, "-bake-morphs", "-o", out},
		{target, "-cage", rest, "-deformed", other, "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-bind", "harmonic", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-strength", "1.5", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-vgroup", "bone:x", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-vgroup", "joint:Spine", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-o", filepath.Join(dir, "out.txt")},
	}
	for _, args := range cases {
		if code, _, stderr := clitest2.MdefcliRun(t, args...); code != clicore.ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}

	if code, _, stderr := clitest2.MdefcliRun(t, target, "-cage", filepath.Join(dir, "missing.glb"), "-deformed", rest, "-o", out); code != clicore.ExitFailed || !strings.Contains(stderr, "-cage: ") {
		t.Errorf("missing -cage file: exit %d, want ExitFailed; stderr=%s", code, stderr)
	}

	// An open cage binds with a warning.
	code, doc, stderr := clitest2.MdefcliRun(t, target, "-cage", open, "-deformed", open, "-o", out, "-json")
	if code != clicore.ExitOK || doc.CageClosed || len(doc.Warnings) == 0 || !strings.Contains(doc.Warnings[0], "open") {
		t.Fatalf("open cage: exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
}
