package clitests5

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// readOut reads an output file and fails the test when any of want is missing from it or any of absent is in it.
func readOut(t *testing.T, path string, want, absent []string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		if !bytes.Contains(data, []byte(w)) {
			t.Errorf("%s has no %q", filepath.Base(path), w)
		}
	}
	for _, a := range absent {
		if bytes.Contains(data, []byte(a)) {
			t.Errorf("%s still has %q", filepath.Base(path), a)
		}
	}
	return data
}

// TestMeshAddShapeFBXUSD writes -add-shape morph targets to .fbx and .usda, which keep them, and checks .stl still refuses them.
func TestMeshAddShapeFBXUSD(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "plain.sculpt.yaml")
	clitest2.WriteFile(t, in, clitest3.ShapesSculpt[:strings.Index(clitest3.ShapesSculpt, "shapes:")])
	plain := filepath.Join(dir, "plain.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", plain); code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	twisted := filepath.Join(dir, "twisted.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "mesh", plain, "-twist", "y:40", "-o", twisted); code != clicore.ExitOK {
		t.Fatalf("kiln mesh -twist: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	for _, tc := range []struct {
		ext  string
		want []string
	}{
		{".fbx", []string{"Kaydara FBX Binary", "BlendShape", "BlendShapeChannel", "twist"}},
		{".usda", []string{`def BlendShape "twist"`, `skel:blendShapes = ["Mesh_twist"]`}},
	} {
		out := filepath.Join(dir, "shaped"+tc.ext)
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", plain, "-add-shape", "twist="+twisted, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d, stdout=%s stderr=%s", tc.ext, code, stdout, stderr)
		}
		var mr climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &mr)
		if len(mr.Shapes) != 1 || mr.Shapes[0].Name != "twist" {
			t.Errorf("%s: shapes %+v, want twist", tc.ext, mr.Shapes)
		}
		readOut(t, out, tc.want, nil)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "mesh", plain, "-add-shape", "twist="+twisted, "-o", filepath.Join(dir, "x.stl"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, "not .stl") {
		t.Errorf(".stl: exit %d, stdout=%s stderr=%s; want a usage error", code, stdout, stderr)
	}
}

// TestMeshDeformAnimFBXUSD bakes a cage clip to .fbx, which keeps every baked target and the clip playing them, and to .usda, which writes the clip as blend shape weight samples.
func TestMeshDeformAnimFBXUSD(t *testing.T) {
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
	for _, tc := range []struct {
		ext  string
		want []string
	}{
		{".fbx", []string{"BlendShapeChannel", "meshdeform_000", "meshdeform_004", "AnimStack", "lift", "DeformPercent"}},
		{".usda", []string{`def BlendShape "meshdeform_004"`, "blendShapeWeights.timeSamples", "4: [0, 0, 0, 0, 1]"}},
	} {
		out := filepath.Join(dir, "anim"+tc.ext)
		code, doc, stderr := clitest2.MdefcliRun(t, target, "-cage", cage, "-bake-morphs", "-fps", "4", "-o", out, "-json")
		if code != clicore.ExitOK || !doc.Animated || doc.Frames != 5 || doc.MorphTargets != 5 || doc.Format != tc.ext[1:] {
			t.Fatalf("%s: exit %d stderr=%s doc=%+v", tc.ext, code, stderr, doc)
		}
		readOut(t, out, tc.want, nil)
	}
	if code, _, stderr := clitest2.MdefcliRun(t, target, "-cage", cage, "-bake-morphs", "-o", filepath.Join(dir, "anim.obj")); code != clicore.ExitUsage || !strings.Contains(stderr, "not keep") {
		t.Errorf(".obj: exit %d, stderr=%s; want a usage error", code, stderr)
	}
}

// TestTransferSkinFBXUSD transfers the arm's skin and its bend clip to .fbx and .usda.
func TestTransferSkinFBXUSD(t *testing.T) {
	dir := t.TempDir()
	bodyPath := filepath.Join(dir, "body.glb")
	sleevePath := filepath.Join(dir, "sleeve.glb")
	clitest4.WriteSkinnedArmGLB(t, bodyPath)
	clitest3.WriteTestGLB(t, sleevePath, "sleeve", clitest3.InternalTestTube(0.25), nil)
	for _, tc := range []struct {
		ext  string
		want []string
	}{
		{".fbx", []string{"LimbNode", "Cluster", "BindPose", "AnimStack", "bend"}},
		{".usda", []string{"def SkelRoot", "def Skeleton", "def SkelAnimation", "primvars:skel:jointWeights", "rotations.timeSamples"}},
	} {
		out := filepath.Join(dir, "sleeve"+tc.ext)
		code, stdout, stderr := clitest1.RunCapture(t, "transfer", sleevePath, "-from", bodyPath, "-attrs", "skin", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d, stdout=%s stderr=%s", tc.ext, code, stdout, stderr)
		}
		var res cliuv.TransferResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.Skin == nil || res.Clips != 1 || res.Format != tc.ext[1:] {
			t.Fatalf("%s: result %+v", tc.ext, res)
		}
		readOut(t, out, tc.want, nil)
	}
}

// TestExportDeformOnlyFBXUSD strips the control rig's unweighted bones from .fbx and .usda outputs, keeping its swing clip, where the full export keeps them.
func TestExportDeformOnlyFBXUSD(t *testing.T) {
	dir := t.TempDir()
	clitest3.WriteControlRigGLB(t, filepath.Join(dir, "rig.glb"))
	scenePath := filepath.Join(dir, "rig.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Rig\nlayers:\n  - name: main\n    objects:\n      - id: rig\n        model: rig.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ext  string
		want []string
	}{
		{".fbx", []string{"LimbNode", "Cluster", "lower", "upper", "tip", "AnimStack", "swing"}},
		{".usda", []string{"def Skeleton", "def SkelAnimation", "translations.timeSamples", `joints = ["lower", "lower/upper", "lower/upper/tip"]`}},
	} {
		full := filepath.Join(dir, "full"+tc.ext)
		if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", full); code != clicore.ExitOK {
			t.Fatalf("%s export: exit %d\n%s\n%s", tc.ext, code, stdout, stderr)
		}
		readOut(t, full, []string{"ctrl", "ik_upper"}, nil)
		game := filepath.Join(dir, "game"+tc.ext)
		code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", game, "-deform-only", "-keep-bones", "tip", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s export -deform-only: exit %d\n%s\n%s", tc.ext, code, stdout, stderr)
		}
		var res clibakemaps.ExportResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.DeformOnly == nil || strings.Join(res.DeformOnly.Removed, ",") != "ctrl,ik_upper" || res.Animations != 1 || res.AnimationNames[0] != "swing" {
			t.Fatalf("%s: result %+v deformOnly %+v", tc.ext, res, res.DeformOnly)
		}
		readOut(t, game, tc.want, []string{"ctrl", "ik_upper"})
	}
	code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", filepath.Join(dir, "game.obj"), "-deform-only")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "not .obj") {
		t.Errorf(".obj: exit %d, stderr=%s; want a usage error", code, stderr)
	}
}
