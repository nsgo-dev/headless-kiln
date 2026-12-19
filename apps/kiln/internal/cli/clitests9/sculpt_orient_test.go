package clitests9

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// tposeArmSculpt is a body with a left arm held out along +X in a T-pose, the arm and forearm bones written with the given orient line.
func tposeArmSculpt(orient string) string {
	return `version: 1
name: arm
resolution: 20
smoothness: 0.03
skinBlend: 0.05
bones:
  - name: chest
    head: [0, 0.8, 0]
    tail: [0, 1.2, 0]
  - name: upperArm
    parent: chest
    head: [0.15, 1.1, 0]
    tail: [0.45, 1.1, 0]
` + orient + `
  - name: foreArm
    parent: upperArm
    head: [0.45, 1.1, 0]
    tail: [0.75, 1.1, 0]
` + orient + `
primitives:
  - shape: capsule
    a: [0, 0.8, 0]
    b: [0, 1.2, 0]
    radius: 0.12
    bone: chest
  - shape: capsule
    a: [0.12, 1.1, 0]
    b: [0.45, 1.1, 0]
    radius: 0.05
    bone: upperArm
  - shape: capsule
    a: [0.45, 1.1, 0]
    b: [0.75, 1.1, 0]
    radius: 0.04
    bone: foreArm
`
}

// TestSculptOrientBone holds orient: bone: the joint's rest axes follow the bone, so a cutscene's rotX swings the T-pose arm toward the front instead of twisting it about its length, while the rest pose, the skinned mesh and a sculpt without the key stay as they were.
func TestSculptOrientBone(t *testing.T) {
	dir := t.TempDir()
	build := func(name, orient string) string {
		t.Helper()
		src := filepath.Join(dir, name+".sculpt.yaml")
		if err := os.WriteFile(src, []byte(tposeArmSculpt(orient)), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name+".glb")
		if code, st, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", out, "-json"); code != clicore.ExitOK {
			t.Fatalf("sculpt %s: exit %d\n%s\n%s", name, code, st, stderr)
		}
		return out
	}
	world := build("world", "")
	explicit := build("explicit", "    orient: world")
	build("along", "    orient: bone")

	a, err1 := os.ReadFile(world)
	b, err2 := os.ReadFile(explicit)
	if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
		t.Fatalf("orient: world differs from leaving it out (errors %v, %v)", err1, err2)
	}

	doc, err := gltf.LoadFS(os.DirFS(dir), "along.glb")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	byName := map[string]int{}
	for i, n := range doc.Nodes {
		byName[n.Name] = i
	}
	// The upper arm's +Y runs along the bone (+X) and its +Z faces the front.
	up := doc.Nodes[byName["upperArm"]]
	rot := up.Rotation
	if got := rot.RotateVec3(math3d.Vec3{Y: 1}); !got.ApproxEqual(math3d.Vec3{X: 1}, 1e-5) {
		t.Errorf("upperArm +Y = %v, want +X", got)
	}
	if got := rot.RotateVec3(math3d.Vec3{Z: 1}); !got.ApproxEqual(math3d.Vec3{Z: 1}, 1e-5) {
		t.Errorf("upperArm +Z = %v, want +Z", got)
	}
	// The forearm, along its parent, is the identity under it, and still sits at its head.
	fore := doc.Nodes[byName["foreArm"]]
	if !fore.Rotation.ApproxEqual(math3d.QuatIdentity(), 1e-5) {
		t.Errorf("foreArm local rotation = %v, want identity under the oriented upper arm", fore.Rotation)
	}
	if p := fore.WorldMatrix.TransformPoint(math3d.Vec3{}); !p.ApproxEqual(math3d.Vec3{X: 0.45, Y: 1.1}, 1e-5) {
		t.Errorf("foreArm rest position = %v, want [0.45 1.1 0]", p)
	}
	// Each inverse bind matrix still undoes its joint's rest world matrix, so the rest pose is unchanged.
	for i, j := range doc.Skins[0].Joints {
		id := doc.Skins[0].InverseBindMatrices[i].Mul(doc.Nodes[j].WorldMatrix)
		if !id.ApproxEqual(math3d.Mat4Identity(), 1e-5) {
			t.Errorf("joint %s: IBM x world = %v, want identity", doc.Nodes[j].Name, id)
		}
	}

	// A cutscene turns the upper arm by rotX 0.8: the forearm's joint swings forward (to +Z) with orient: bone, and stays put, the arm only twisting, without.
	if err := os.WriteFile(filepath.Join(dir, "swing.animation.yaml"), []byte("type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotX\n    keys: [{time: 0, value: 0}, {time: 1, value: 0.8}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hand := func(model string) math3d.Vec3 {
		t.Helper()
		sceneBody := "version: 4\nname: Swing\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 3\n        camera:\n          fov: 40\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: hero\n        model: " + model + "\n"
		scenePath := filepath.Join(dir, strings.TrimSuffix(model, ".glb")+".scene.yaml")
		if err := os.WriteFile(scenePath, []byte(sceneBody), 0o644); err != nil {
			t.Fatal(err)
		}
		cut := filepath.Join(dir, strings.TrimSuffix(model, ".glb")+".cutscene.yaml")
		if err := os.WriteFile(cut, []byte("version: 2\nkind: timeline\nscene: "+filepath.Base(scenePath)+"\nlength: 1s\ntracks:\n  - id: swing\n    kind: animation\n    target: hero/upperArm\n    clips:\n      - {start: 0s, duration: 1s, animation: swing.animation.yaml}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
		if err != nil {
			t.Fatalf("load %s: %v %v", scenePath, err, ds)
		}
		clip, ds, err := animimport.Load(cut, sc, animimport.Options{FPS: 10})
		if err != nil || clip == nil {
			t.Fatalf("anim load %s: %v %v", cut, err, ds)
		}
		clip.Pose(time.Second)
		mdl := sc.Built.Models["hero"]
		for i, n := range mdl.Doc.Nodes {
			if n.Name == "foreArm" {
				return mdl.Nodes[i].WorldMatrix().TransformPoint(math3d.Vec3{})
			}
		}
		t.Fatalf("no foreArm node in %s", model)
		return math3d.Vec3{}
	}
	sw := hand("along.glb")
	want := math3d.Vec3{X: 0.15 + 0.3*float32(math.Cos(0.8)), Y: 1.1, Z: 0.3 * float32(math.Sin(0.8))}
	if !sw.ApproxEqual(want, 1e-4) {
		t.Errorf("orient: bone forearm after rotX 0.8 = %v, want %v (swung forward)", sw, want)
	}
	if tw := hand("world.glb"); math.Abs(float64(tw.Z)) > 1e-4 || math.Abs(float64(tw.X-0.45)) > 1e-4 {
		t.Errorf("default orient forearm after rotX 0.8 = %v, want it in place at [0.45 1.1 0] (the arm twists)", tw)
	}

	// An unknown orient is an error on its line.
	bad := filepath.Join(dir, "bad.sculpt.yaml")
	if err := os.WriteFile(bad, []byte(tposeArmSculpt("    orient: along")), 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, _ := clitest1.RunCapture(t, "sculpt", bad, "-o", filepath.Join(dir, "bad.glb"), "-json")
	if code == clicore.ExitOK || !strings.Contains(st, "unknown orient") || !strings.Contains(st, `"line": 14`) {
		t.Errorf("orient: along: exit %d, stdout=%s; want an unknown orient error on line 14", code, st)
	}
}
