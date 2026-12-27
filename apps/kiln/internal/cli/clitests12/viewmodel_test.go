package clitests12

import (
	"bytes"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// viewmodelBody is a T-posed humanoid sculpt with VRM-named arm, hand, leg and head bones, its arms clear of the torso past the shoulders.
const viewmodelBody = `version: 1
name: body
resolution: 64
smoothness: 0.03
skinBlend: 0.05
mirror: x
color: '#c8a08a'
roughness: 0.6
bones:
  - {name: Hips, head: [0, 0.95, 0], tail: [0, 1.1, 0]}
  - {name: Spine, parent: Hips, head: [0, 1.1, 0], tail: [0, 1.3, 0]}
  - {name: Chest, parent: Spine, head: [0, 1.3, 0], tail: [0, 1.45, 0]}
  - {name: Neck, parent: Chest, head: [0, 1.45, 0], tail: [0, 1.55, 0]}
  - {name: Head, parent: Neck, head: [0, 1.55, 0], tail: [0, 1.78, 0]}
  - {name: LeftShoulder, parent: Chest, head: [0.04, 1.42, 0], tail: [0.17, 1.42, 0]}
  - {name: LeftUpperArm, parent: LeftShoulder, head: [0.17, 1.42, 0], tail: [0.46, 1.42, 0]}
  - {name: LeftLowerArm, parent: LeftUpperArm, head: [0.46, 1.42, 0], tail: [0.73, 1.42, 0]}
  - {name: LeftHand, parent: LeftLowerArm, head: [0.73, 1.42, 0], tail: [0.9, 1.42, 0]}
  - {name: RightShoulder, parent: Chest, head: [-0.04, 1.42, 0], tail: [-0.17, 1.42, 0]}
  - {name: RightUpperArm, parent: RightShoulder, head: [-0.17, 1.42, 0], tail: [-0.46, 1.42, 0]}
  - {name: RightLowerArm, parent: RightUpperArm, head: [-0.46, 1.42, 0], tail: [-0.73, 1.42, 0]}
  - {name: RightHand, parent: RightLowerArm, head: [-0.73, 1.42, 0], tail: [-0.9, 1.42, 0]}
  - {name: LeftUpperLeg, parent: Hips, head: [0.1, 0.92, 0], tail: [0.1, 0.5, 0]}
  - {name: LeftLowerLeg, parent: LeftUpperLeg, head: [0.1, 0.5, 0], tail: [0.1, 0.09, 0]}
  - {name: LeftFoot, parent: LeftLowerLeg, head: [0.1, 0.09, 0], tail: [0.1, 0.03, 0.15]}
  - {name: RightUpperLeg, parent: Hips, head: [-0.1, 0.92, 0], tail: [-0.1, 0.5, 0]}
  - {name: RightLowerLeg, parent: RightUpperLeg, head: [-0.1, 0.5, 0], tail: [-0.1, 0.09, 0]}
  - {name: RightFoot, parent: RightLowerLeg, head: [-0.1, 0.09, 0], tail: [-0.1, 0.03, 0.15]}
primitives:
  - {shape: capsule, a: [0, 0.98, 0], b: [0, 1.38, 0], radius: 0.14, radiusB: 0.15, k: 0.05, bone: Spine}
  - {shape: sphere, pos: [0, 1.66, 0.01], radius: 0.11, k: 0.04, bone: Head}
  - {shape: capsule, a: [0.12, 1.42, 0], b: [0.46, 1.42, 0], radius: 0.05, radiusB: 0.045, k: 0.03, bone: LeftUpperArm, mirrorBone: RightUpperArm}
  - {shape: capsule, a: [0.46, 1.42, 0], b: [0.73, 1.42, 0], radius: 0.044, radiusB: 0.035, k: 0.02, bone: LeftLowerArm, mirrorBone: RightLowerArm}
  - {shape: ellipsoid, pos: [0.8, 1.42, 0], radii: [0.08, 0.022, 0.045], k: 0.02, bone: LeftHand, mirrorBone: RightHand}
  - {shape: capsule, a: [0.1, 0.92, 0], b: [0.1, 0.09, 0], radius: 0.06, radiusB: 0.045, k: 0.03, bone: LeftUpperLeg, mirrorBone: RightUpperLeg}
`

// viewmodelRun runs kiln viewmodel with args and returns its report and the output file.
func viewmodelRun(t *testing.T, args ...string) (clitexpack.ViewmodelResult, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "vm.glb")
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"viewmodel", "-o", out, "-json"}, args...)...)
	var res clitexpack.ViewmodelResult
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitOK || res.ViewmodelReport == nil {
		t.Fatalf("viewmodel %v: exit %d %s\n%s", args, code, res.Error, stderr)
	}
	return res, out
}

// vmNodeIndex is the index of the node named name.
func vmNodeIndex(t *testing.T, doc *gltf.Document, name string) int {
	t.Helper()
	i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
	if i < 0 {
		t.Fatalf("no node %q", name)
	}
	return i
}

// vmPose is each node's world position and rotation with clip's rotations at key k applied (no clip: the rest pose); the viewmodel's nodes carry no scale.
func vmPose(doc *gltf.Document, clip string, k int) ([]math3d.Vec3, []math3d.Quat) {
	rot := make([]math3d.Quat, len(doc.Nodes))
	for i, n := range doc.Nodes {
		rot[i] = n.Rotation
	}
	for _, a := range doc.Animations {
		if a.Name != clip {
			continue
		}
		for _, c := range a.Channels {
			if c.Path == gltf.PathRotation {
				v := c.Values[4*k : 4*k+4]
				rot[c.TargetNode] = math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}
			}
		}
	}
	pos := make([]math3d.Vec3, len(doc.Nodes))
	wq := make([]math3d.Quat, len(doc.Nodes))
	done := make([]bool, len(doc.Nodes))
	var world func(i int)
	world = func(i int) {
		if done[i] {
			return
		}
		n := doc.Nodes[i]
		if n.Parent < 0 {
			pos[i], wq[i] = n.Translation, rot[i]
		} else {
			world(n.Parent)
			pos[i] = pos[n.Parent].Add(wq[n.Parent].RotateVec3(n.Translation))
			wq[i] = wq[n.Parent].Mul(rot[i])
		}
		done[i] = true
	}
	for i := range doc.Nodes {
		world(i)
	}
	return pos, wq
}

// vmKeys is the number of keys of clip.
func vmKeys(t *testing.T, doc *gltf.Document, clip string) int {
	t.Helper()
	for _, a := range doc.Animations {
		if a.Name == clip && len(a.Channels) > 0 {
			return len(a.Channels[0].Times)
		}
	}
	t.Fatalf("no clip %q", clip)
	return 0
}

// vmWatertight reports the welded edges of mesh m that are not shared by exactly one opposite pair of triangles.
func vmWatertight(doc *gltf.Document, m int) int {
	type key [3]int64
	weld := func(p math3d.Vec3) key {
		return key{int64(math.Round(float64(p.X) * 1e5)), int64(math.Round(float64(p.Y) * 1e5)), int64(math.Round(float64(p.Z) * 1e5))}
	}
	edges := map[[2]key]int{}
	for _, p := range doc.Meshes[m].Primitives {
		for t := 0; t+2 < len(p.Indices); t += 3 {
			for i := range 3 {
				a, b := weld(p.Positions[p.Indices[t+i]]), weld(p.Positions[p.Indices[t+(i+1)%3]])
				if a != b {
					edges[[2]key{a, b}]++
				}
			}
		}
	}
	bad := 0
	for e, n := range edges {
		if n != 1 || edges[[2]key{e[1], e[0]}] != 1 {
			bad++
		}
	}
	return bad
}

func TestViewmodelFromRiggedHumanoid(t *testing.T) {
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, "body.sculpt.yaml"), viewmodelBody)
	body := filepath.Join(dir, "body.glb")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", filepath.Join(dir, "body.sculpt.yaml"), "-o", body); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s", code, stderr)
	}
	res, out := viewmodelRun(t, body, "-reload")
	rep := res.ViewmodelReport
	if rep.Source != "model" || rep.SeamLoops != 2 || rep.OpenEdges != 0 {
		t.Fatalf("source %s, %d seams, %d open edges; want model, 2, 0", rep.Source, rep.SeamLoops, rep.OpenEdges)
	}
	doc, err := gltf.Load(clitest3.ReadFile(t, out), nil)
	if err != nil {
		t.Fatal(err)
	}

	// Only the arms remain, re-rooted under the camera bone.
	allowed := []string{authormeshislands.ViewmodelCameraBone, "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand"}
	skin := doc.Skins[0]
	if doc.Nodes[skin.Joints[0]].Name != authormeshislands.ViewmodelCameraBone || doc.Nodes[skin.Joints[0]].Parent >= 0 || doc.Nodes[skin.Joints[0]].Camera < 0 {
		t.Fatalf("joint 0 is %q, want the root camera bone", doc.Nodes[skin.Joints[0]].Name)
	}
	var names []string
	for _, j := range skin.Joints {
		names = append(names, doc.Nodes[j].Name)
		if !slices.Contains(allowed, doc.Nodes[j].Name) {
			t.Errorf("joint %q is not part of the arms", doc.Nodes[j].Name)
		}
		p := j
		for doc.Nodes[p].Parent >= 0 {
			p = doc.Nodes[p].Parent
		}
		if p != skin.Joints[0] {
			t.Errorf("joint %q is not under the camera bone", doc.Nodes[j].Name)
		}
	}
	if len(names) != len(allowed) {
		t.Errorf("joints %v, want %v", names, allowed)
	}
	if !slices.Equal(names, rep.Joints) {
		t.Errorf("report joints %v, skin joints %v", rep.Joints, names)
	}

	// The cut arms are closed.
	if bad := vmWatertight(doc, 0); bad > 0 {
		t.Errorf("%d arm edges are open or not shared by two opposite triangles", bad)
	}

	// The socket rides on the right hand.
	sock := vmNodeIndex(t, doc, authormeshislands.ViewmodelSocket)
	if p := doc.Nodes[sock].Parent; p < 0 || doc.Nodes[p].Name != "RightHand" {
		t.Fatalf("socket parent %d, want RightHand", p)
	}
	sight, ik, hand := vmNodeIndex(t, doc, authormeshislands.ViewmodelSight), vmNodeIndex(t, doc, authormeshislands.ViewmodelLeftIK), vmNodeIndex(t, doc, "LeftHand")

	// Aiming puts the sight on the camera's forward axis with the barrel pointing ahead.
	for k := range vmKeys(t, doc, "ads") {
		pos, rot := vmPose(doc, "ads", k)
		if s := pos[sight]; math.Hypot(float64(s.X), float64(s.Y)) > 1e-3 || s.Z > -0.1 {
			t.Fatalf("ads key %d: sight at %v, want on -Z", k, s)
		}
		if fwd := rot[sock].RotateVec3(math3d.Vec3{Z: 1}); fwd.Z > -0.999 {
			t.Fatalf("ads key %d: barrel along %v, want -Z", k, fwd)
		}
	}
	if rep.ADSSightError > 1e-6 {
		t.Errorf("ads sight error %g", rep.ADSSightError)
	}

	// The left hand holds the grip in every frame but the reload's, and the clips that loop end where they start.
	for _, c := range rep.Clips {
		if c.RightError > 1e-3 || (c.Name != "reload" && c.LeftError > 1e-3) {
			t.Errorf("%s: hands off their targets by %g (right) and %g (left)", c.Name, c.RightError, c.LeftError)
		}
		n := vmKeys(t, doc, c.Name)
		if n != c.Frames {
			t.Errorf("%s: %d keys, report says %d", c.Name, n, c.Frames)
		}
		for k := range n {
			pos, _ := vmPose(doc, c.Name, k)
			if d := pos[hand].Sub(pos[ik]).Len(); c.Name != "reload" && d > 2e-3 {
				t.Fatalf("%s key %d: left hand %.4f m from its IK target", c.Name, k, d)
			}
		}
		if c.Loop {
			p0, q0 := vmPose(doc, c.Name, 0)
			p1, q1 := vmPose(doc, c.Name, n-1)
			for i := range p0 {
				if p0[i] != p1[i] || q0[i] != q1[i] {
					t.Fatalf("%s does not loop at node %q", c.Name, doc.Nodes[i].Name)
				}
			}
		}
	}
	if got := len(rep.Clips); got != 5 {
		t.Errorf("%d clips, want idle, walk, ads_in, ads and reload", got)
	}
}

func TestViewmodelTemplateWeaponDeterministic(t *testing.T) {
	dir := t.TempDir()
	weapon := filepath.Join(dir, "gun.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "dagger", "-o", weapon); code != clicore.ExitOK {
		t.Fatalf("weapon: exit %d\n%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "socket", "-add", "socket_grip::0,0.02,0", "-add", "socket_foregrip::0,-0.01,0.12", "-add", "socket_sight::0,0.09,0.05", "-o", weapon, weapon); code != clicore.ExitOK {
		t.Fatalf("socket: exit %d\n%s", code, stderr)
	}
	res, out := viewmodelRun(t, "-weapon", weapon, "-shoulders")
	rep := res.ViewmodelReport
	if rep.Source != "template" || rep.Weapon == nil || rep.Weapon.LeftGrip != "socket_foregrip" || rep.Weapon.SightNode != "socket_sight" {
		t.Fatalf("report %+v", rep)
	}
	if want := [3]float64{0, 0.07, 0.05}; rep.Sight != want {
		t.Errorf("sight %v, want %v from the weapon's nodes", rep.Sight, want)
	}
	if !slices.Contains(rep.Joints, "LeftShoulder") || slices.Contains(rep.Joints, "Head") {
		t.Errorf("joints %v, want the shoulder stubs and no head", rep.Joints)
	}
	doc, err := gltf.Load(clitest3.ReadFile(t, out), nil)
	if err != nil {
		t.Fatal(err)
	}
	if bad := vmWatertight(doc, 0); bad > 0 || rep.SeamLoops != 2 {
		t.Errorf("%d open arm edges, %d seams", bad, rep.SeamLoops)
	}
	w := vmNodeIndex(t, doc, authormeshislands.ViewmodelWeaponNode)
	// NSGo Game draws nothing below a socket node, so the weapon hangs beside the socket, where the socket is.
	sock := vmNodeIndex(t, doc, authormeshislands.ViewmodelSocket)
	if p := doc.Nodes[w].Parent; p != doc.Nodes[sock].Parent || doc.Nodes[p].Name != "RightHand" || doc.Nodes[w].Mesh < 0 {
		t.Fatalf("weapon node under %q", doc.Nodes[p].Name)
	}
	if got, want := doc.Nodes[w].Transform(), doc.Nodes[sock].Transform(); got != want {
		t.Errorf("weapon at %+v, want the socket's %+v", got, want)
	}
	// The left hand reaches the weapon's foregrip: its IK target is the grip less the palm offset.
	for _, c := range rep.Clips {
		if c.RightError > 1e-3 || c.LeftError > 1e-3 {
			t.Errorf("%s: hands off by %g and %g", c.Name, c.RightError, c.LeftError)
		}
	}
	if cam := doc.Cameras[doc.Nodes[0].Camera]; math.Abs(float64(cam.YFOV)-authormeshislands.DefaultViewmodelFOV*math.Pi/180) > 1e-6 {
		t.Errorf("camera yfov %g", cam.YFOV)
	}
	if !strings.Contains(strings.Join(rep.EngineNotes, " "), "shadow") {
		t.Errorf("engine notes %v say nothing of shadows", rep.EngineNotes)
	}
	_, again := viewmodelRun(t, "-weapon", weapon, "-shoulders")
	if !bytes.Equal(clitest3.ReadFile(t, out), clitest3.ReadFile(t, again)) {
		t.Error("two runs wrote different files")
	}
}
