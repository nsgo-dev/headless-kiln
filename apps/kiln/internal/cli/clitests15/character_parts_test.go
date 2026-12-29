package clitests15

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// paintedBody is a T-posed humanoid sculpt with VRM-named bones, its red shirt, blue trousers and skin in vertex colours.
const paintedBody = `version: 1
name: body
resolution: 48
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
  - {shape: capsule, a: [0, 0.98, 0], b: [0, 1.38, 0], radius: 0.14, radiusB: 0.15, k: 0.05, bone: Spine, color: '#b02020'}
  - {shape: sphere, pos: [0, 1.66, 0.01], radius: 0.11, k: 0.04, bone: Head}
  - {shape: capsule, a: [0.12, 1.42, 0], b: [0.46, 1.42, 0], radius: 0.05, radiusB: 0.045, k: 0.03, bone: LeftUpperArm, mirrorBone: RightUpperArm, color: '#b02020'}
  - {shape: capsule, a: [0.46, 1.42, 0], b: [0.73, 1.42, 0], radius: 0.044, radiusB: 0.035, k: 0.02, bone: LeftLowerArm, mirrorBone: RightLowerArm, color: '#b02020'}
  - {shape: ellipsoid, pos: [0.8, 1.42, 0], radii: [0.08, 0.022, 0.045], k: 0.02, bone: LeftHand, mirrorBone: RightHand}
  - {shape: capsule, a: [0.1, 0.92, 0], b: [0.1, 0.09, 0], radius: 0.06, radiusB: 0.045, k: 0.03, bone: LeftUpperLeg, mirrorBone: RightUpperLeg, color: '#203060'}
`

// walkingBody writes paintedBody with a walk clip and its footstep events to walk.glb in a new working directory.
func walkingBody(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	runOK(t, "sculpt", clitest1.WriteTestFile(t, "body.sculpt.yaml", paintedBody), "-o", "body.glb")
	runOK(t, "clip", "walk", "body.glb", "-o", "walk.glb")
	return "walk.glb"
}

// diagnosticsOf runs kiln with -json and returns what it reports; the run must succeed.
func diagnosticsOf(t *testing.T, args ...string) []diag.Diagnostic {
	t.Helper()
	var res clicore.JSONResult
	if err := json.Unmarshal([]byte(runOK(t, append(args, "-json")...)), &res); err != nil {
		t.Fatalf("kiln %s: %v", strings.Join(args, " "), err)
	}
	return res.Diagnostics
}

// withCode are the messages of the diagnostics with code.
func withCode(ds []diag.Diagnostic, code string) []string {
	var out []string
	for _, d := range ds {
		if d.Code == code {
			out = append(out, d.Severity+": "+d.Message)
		}
	}
	return out
}

func nodeNamed(t *testing.T, doc *gltf.Document, name string) int {
	t.Helper()
	i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
	if i < 0 {
		t.Fatalf("no node %q", name)
	}
	return i
}

// worldOfNode is the world matrix of node i at rest.
func worldOfNode(doc *gltf.Document, i int) math3d.Mat4 {
	m := math3d.Mat4Identity()
	for ; i >= 0; i = doc.Nodes[i].Parent {
		n := &doc.Nodes[i]
		local := n.LocalMatrix
		if !n.HasMatrix {
			local = n.Transform().ToMat4()
		}
		m = local.Mul(m)
	}
	return m
}

// TestBackArmorBehindTheWearer hangs each piece made for socket_back on the socket kiln socket -auto character places: it lies behind the chest of a character that faces +Z, not through it.
func TestBackArmorBehindTheWearer(t *testing.T) {
	walk := walkingBody(t)
	runOK(t, "socket", walk, "-auto", "character", "-o", "sockets.glb")
	for _, tc := range []struct {
		name string
		gen  []string
	}{
		{"cape", []string{"gen", "mesh", "armor", "-piece", "cape"}},
		{"armor-backpack", []string{"gen", "mesh", "armor", "-piece", "backpack"}},
	} {
		runOK(t, append(tc.gen, "-o", tc.name+".glb")...)
		runOK(t, "socket", "sockets.glb", "-attach", tc.name+".glb:socket_back", "-o", "dressed.glb")
		doc := clitest1.LoadDoc(t, "dressed.glb")
		socket := worldOfNode(doc, nodeNamed(t, doc, "socket_back")).TransformPoint(math3d.Vec3{})
		var behind, ahead float32
		for i := range doc.Nodes {
			if doc.Nodes[i].Mesh < 0 || doc.Nodes[i].Skin >= 0 {
				continue
			}
			world := worldOfNode(doc, i)
			for _, p := range doc.Meshes[doc.Nodes[i].Mesh].Primitives {
				for _, v := range p.Positions {
					z := world.TransformPoint(v).Z - socket.Z
					behind, ahead = max(behind, -z), max(ahead, z)
				}
			}
		}
		if behind < 0.15 || ahead > behind/2 {
			t.Errorf("%s reaches %.3f m behind the back and %.3f m into the wearer; want it behind", tc.name, behind, ahead)
		}
	}
}

// meanColor is the mean vertex colour of the primitives of the mesh of node i, and whether they all have one.
func meanColor(doc *gltf.Document, i int) (math3d.Vec4, bool) {
	var sum math3d.Vec4
	n := 0
	for _, p := range doc.Meshes[doc.Nodes[i].Mesh].Primitives {
		if len(p.Colors0) != len(p.Positions) {
			return sum, false
		}
		for _, c := range p.Colors0 {
			sum = math3d.Vec4{X: sum.X + c.X, Y: sum.Y + c.Y, Z: sum.Z + c.Z, W: sum.W + c.W}
			n++
		}
	}
	f := 1 / float32(max(n, 1))
	return math3d.Vec4{X: sum.X * f, Y: sum.Y * f, Z: sum.Z * f, W: sum.W * f}, n > 0
}

// TestViewmodelKeepsVertexColors: the arms cut from a painted body keep their sleeves and skin, the caps on the cuts too, and a painted weapon its colours.
func TestViewmodelKeepsVertexColors(t *testing.T) {
	walk := walkingBody(t)
	runOK(t, "sculpt", clitest1.WriteTestFile(t, "club.sculpt.yaml", "version: 1\nname: club\nresolution: 32\ncolor: '#208020'\nprimitives:\n  - {shape: capsule, a: [0, 0, 0], b: [0, 0.3, 0], radius: 0.02}\n  - {shape: sphere, pos: [0, 0.35, 0], radius: 0.05, color: '#806020'}\n"), "-o", "club.glb")
	runOK(t, "viewmodel", walk, "-weapon", "club.glb", "-o", "vm.glb")
	doc := clitest1.LoadDoc(t, "vm.glb")
	arms, weapon := 0, 0
	for i := range doc.Nodes {
		if doc.Nodes[i].Mesh < 0 {
			continue
		}
		c, ok := meanColor(doc, i)
		if doc.Nodes[i].Skin >= 0 {
			arms++
			if !ok || c.X < 2*c.Y || c.X < 2*c.Z {
				t.Errorf("the arms' mean vertex colour is %v (all coloured: %v), want the red sleeves'", c, ok)
			}
			continue
		}
		weapon++
		if !ok || c.Y < 2*c.Z {
			t.Errorf("the weapon's mean vertex colour is %v (all coloured: %v), want its green and brown", c, ok)
		}
	}
	if arms == 0 || weapon == 0 {
		t.Errorf("%d arm and %d weapon meshes", arms, weapon)
	}
}

// TestCrowdNamesVertexColors: crowd tells which vertex colours it varied, keeps the one -lock-materials names, and says so when a colour named is none of the model's.
func TestCrowdNamesVertexColors(t *testing.T) {
	walk := walkingBody(t)
	out := runOK(t, "crowd", walk, "-count", "2", "-palette", "medieval", "-lock-materials", "#c8a08a", "-o", "town")
	if !strings.Contains(out, "vertex colours of ") || !strings.Contains(out, "#c8a08a") || !strings.Contains(out, " locked") {
		t.Errorf("crowd printed no locked skin:\n%s", out)
	}
	if ds := diagnosticsOf(t, "crowd", walk, "-count", "1", "-hue-jitter", "60", "-lock-materials", "#00ff00", "-o", "town2"); len(withCode(ds, diag.CodeCrowdLockUnmatched)) != 1 {
		t.Errorf("a colour that locks nothing: %+v", ds)
	}
}

// TestVRMDropsClipsAloud: a VRM avatar holds no clips, which kiln vrm says by name, and the commands that look at a model take the .vrm as it is.
func TestVRMDropsClipsAloud(t *testing.T) {
	walk := walkingBody(t)
	ds := withCode(diagnosticsOf(t, "vrm", walk, "-author", "me", "-o", "body.vrm"), diag.CodeModelDroppedContent)
	if len(ds) != 1 || !strings.Contains(ds[0], "walk") {
		t.Errorf("dropped clips: %v, want walk named", ds)
	}
	if ds := withCode(diagnosticsOf(t, "vrm", "body.glb", "-author", "me", "-o", "still.vrm"), diag.CodeModelDroppedContent); len(ds) != 0 {
		t.Errorf("a rig without clips: %v", ds)
	}
	runOK(t, "render", "body.vrm", "-size", "32x32", "-device", "cpu", "-o", "r.png")
	runOK(t, "views", "body.vrm", "-size", "24x24", "-device", "cpu", "-o", "v.png")
	runOK(t, "inspect", "body.vrm")
}

// TestCreatureSocketsInTheFile: the sockets and hitboxes kiln gen mesh creature reports are in the .glb it writes, where kiln socket and an engine find them, and a cave's and a campfire's too.
func TestCreatureSocketsInTheFile(t *testing.T) {
	t.Chdir(t.TempDir())
	type socket struct {
		Name     string     `json:"name"`
		ID       string     `json:"id"`
		Position [3]float64 `json:"position"`
		Forward  [3]float64 `json:"forward"`
	}
	for _, typ := range []string{"quadruped", "spider", "slime", "golem", "wyvern", "mimic", "skeleton-minion", "floating-eye"} {
		file := typ + ".glb"
		var res struct {
			Sockets  []socket          `json:"sockets"`
			Hitboxes []json.RawMessage `json:"hitboxes"`
		}
		if err := json.Unmarshal([]byte(runOK(t, "gen", "mesh", "creature", "-type", typ, "-o", file, "-json")), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Sockets) == 0 || len(res.Hitboxes) == 0 {
			t.Fatalf("%s: the report has %d sockets and %d hitboxes", typ, len(res.Sockets), len(res.Hitboxes))
		}
		doc := clitest1.LoadDoc(t, file)
		for _, s := range res.Sockets {
			m := worldOfNode(doc, nodeNamed(t, doc, s.Name))
			want := math3d.Vec3{X: float32(s.Position[0]), Y: float32(s.Position[1]), Z: float32(s.Position[2])}
			if at := m.TransformPoint(math3d.Vec3{}); at.Sub(want).Len() > 1e-4 {
				t.Errorf("%s: %s at %v, want %v", typ, s.Name, at, want)
			}
			forward := math3d.Vec3{X: float32(s.Forward[0]), Y: float32(s.Forward[1]), Z: float32(s.Forward[2])}
			if got := m.TransformDir(math3d.Vec3{Z: 1}); got.Sub(forward).Len() > 1e-3 {
				t.Errorf("%s: %s faces %v, want %v", typ, s.Name, got, forward)
			}
		}
		var extras struct {
			Hitboxes []json.RawMessage `json:"kiln_hitboxes"`
		}
		for i := range doc.Nodes {
			if doc.Nodes[i].Mesh >= 0 && len(doc.Nodes[i].Extras) > 0 {
				if err := json.Unmarshal(doc.Nodes[i].Extras, &extras); err != nil {
					t.Fatal(err)
				}
			}
		}
		if len(extras.Hitboxes) != len(res.Hitboxes) {
			t.Errorf("%s: %d hitboxes in the file, want %d", typ, len(extras.Hitboxes), len(res.Hitboxes))
		}
	}

	for _, gen := range [][]string{{"mesh", "cave"}, {"kit", "camp", "-piece", "campfire"}, {"kit", "camp", "-piece", "cooking-pot"}} {
		var res struct {
			Sockets []socket `json:"sockets"`
		}
		if err := json.Unmarshal([]byte(runOK(t, append(append([]string{"gen"}, gen...), "-o", "place.glb", "-json")...)), &res); err != nil {
			t.Fatal(err)
		}
		doc := clitest1.LoadDoc(t, "place.glb")
		if len(res.Sockets) == 0 {
			t.Fatalf("%v reports no sockets", gen)
		}
		for _, s := range res.Sockets {
			if s.Name == "" {
				s.Name = "socket_" + s.ID
			}
			want := math3d.Vec3{X: float32(s.Position[0]), Y: float32(s.Position[1]), Z: float32(s.Position[2])}
			if at := worldOfNode(doc, nodeNamed(t, doc, s.Name)).TransformPoint(math3d.Vec3{}); at.Sub(want).Len() > 1e-3 {
				t.Errorf("%v: %s at %v, want %v", gen, s.Name, at, want)
			}
		}
	}
	if out := runOK(t, "socket", filepath.Clean("quadruped.glb"), "-list"); !strings.Contains(out, "socket") {
		t.Errorf("kiln socket -list finds none:\n%s", out)
	}
}
