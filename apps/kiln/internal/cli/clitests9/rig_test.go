package clitests9

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestRigHumanoidOBJ rigs the plain humanoid: every landmark is detected, the 17 bones of NSGo Game's core humanoid roles and the two shoulders carry those roles' names so GuessBoneMap maps each to itself, every vertex has at most four influences, kiln check finds nothing wrong with the skin, and the rig is the same at every run.
func TestRigHumanoidOBJ(t *testing.T) {
	dir := t.TempDir()
	out, rr := clitest4.RigModel(t, dir, clitest2.RigHuman)
	if len(rr.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v", rr.Diagnostics)
	}
	if len(rr.Bones) != len(autorig.HumanoidBones) || len(rr.Bones) != len(anim3d.HumanoidBones)-len(anim3d.HumanoidOptionalBones)+2 || len(rr.Landmarks) != len(autorig.LandmarkNames) || rr.MaxInfluences > 4 || rr.MaxInfluences < 2 || rr.FallbackVertices != 0 || rr.Turned || rr.OpenSurface {
		t.Fatalf("report = %+v", rr.AutoRigReport)
	}
	for _, l := range rr.Landmarks {
		if l.Source != autorig.Detected {
			t.Errorf("%s is %s", l.Name, l.Source)
		}
	}
	for _, b := range rr.Bones {
		if b.Vertices == 0 {
			t.Errorf("bone %s weighs no vertex", b.Name)
		}
	}
	doc, err := gltf.LoadFS(os.DirFS(dir), filepath.Base(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Skins) != 1 {
		t.Fatalf("%d skins", len(doc.Skins))
	}
	var names []string
	for _, j := range doc.Skins[0].Joints {
		names = append(names, doc.Nodes[j].Name)
	}
	bm, missing := anim3d.GuessBoneMap(names)
	if len(missing) != 0 {
		t.Errorf("GuessBoneMap left %v unmapped", missing)
	}
	for role, bone := range bm.Bones {
		if role != bone {
			t.Errorf("GuessBoneMap maps %s to %s", role, bone)
		}
	}

	if ds := clitest4.CheckInScene(t, out); len(ds) != 0 {
		t.Errorf("check: %+v", ds)
	}

	again, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	a, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(again)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a, b) {
		t.Error("two rigs of one mesh differ")
	}
}

type rigPoseNode struct {
	Name string     `json:"name"`
	Pos  [3]float32 `json:"pos"`
}

type rigPoseAt struct {
	T     float64       `json:"t"`
	Nodes []rigPoseNode `json:"nodes"`
}

// TestRigRetargetWalk rigs the plain humanoid, retargets the knight's Walk onto it and plays it through a scene and a cutscene. At every frame the left forearm's vertices follow the LeftLowerArm joint rigidly (each within 5 mm of where the joint's motion alone puts it), the belly follows the hips and spine and not the arms, and no triangle of the mesh stretches to more than twice its rest size; the joints match testdata/golden/rig-walk.pose.json at 1e-4 and frame 12 at 64x36 matches testdata/golden/rig-walk.png.
func TestRigRetargetWalk(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)
	rest := clitest2.LoadRestScene(t, rigged)
	rp, rs := clitest2.OnlySkin(t, rest)

	animated := filepath.Join(dir, "human-walk.glb")
	if code, st, stderr := clitest1.RunCapture(t, "retarget", "-from", clitest2.RetargetKnight, "-clip", "Walk", "-to", rigged, "-o", animated, "-json"); code != clicore.ExitOK {
		t.Fatalf("retarget: exit %d\n%s\n%s", code, st, stderr)
	}
	sceneYAML := "version: 4\nname: Walk\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 0.9\n        posZ: 2.8\n        camera:\n          fov: 40\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: hero\n        model: human-walk.glb\n"
	clitest1.WriteTestFile(t, filepath.Join(dir, "walk.scene.yaml"), sceneYAML)
	cut := clitest1.WriteTestFile(t, filepath.Join(dir, "walk.cutscene.yaml"), "version: 2\nkind: timeline\nscene: walk.scene.yaml\nlength: 800ms\ntracks:\n  - id: walk\n    kind: animation\n    target: hero\n    clips:\n      - {start: 0s, duration: 800ms, gltfClip: Walk}\n")
	sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "walk.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	clip, ds, err := animimport.Load(cut, sc, animimport.Options{FPS: 30})
	if err != nil || clip == nil || diag.HasErrors(ds) {
		t.Fatalf("load cutscene: %v %v", err, ds)
	}
	clip.Pose(0)
	pp, ps := clitest2.OnlySkin(t, sc)
	if len(ps.Verts) != len(rs.Verts) {
		t.Fatalf("%d vertices posed, %d at rest", len(ps.Verts), len(rs.Verts))
	}

	lower := clitest2.JointIndex(t, rp, "LeftLowerArm")
	var forearm, belly []int
	for v, p := range rs.Verts {
		if p[0] > 0.54 && p[0] < 0.64 && p[1] > 1.35 {
			forearm = append(forearm, v)
		}
		if math.Abs(p[0]) < 0.1 && p[1] > 1.05 && p[1] < 1.25 && p[2] > 0 {
			belly = append(belly, v)
		}
	}
	if len(forearm) < 8 || len(belly) < 8 {
		t.Fatalf("%d forearm and %d belly vertices", len(forearm), len(belly))
	}
	for _, v := range belly {
		for k, j := range rs.Joints[v] {
			if id := rp.Joints[j].ID; rs.Weights[v][k] > 0 && (strings.Contains(id, "Arm") || strings.Contains(id, "Hand")) {
				t.Errorf("belly vertex %v weighs %.3f on %s", rs.Verts[v], rs.Weights[v][k], id)
			}
		}
	}
	edge := func(vs [][3]float64, a, b int32) float64 {
		return math.Sqrt(clitest2.SqDist3(vs[a], vs[b]))
	}

	// The roles nearly every rig has, which the rig's bones are named after.
	names := slices.DeleteFunc(slices.Clone(anim3d.HumanoidBones), func(r string) bool { return slices.Contains(anim3d.HumanoidOptionalBones, r) })
	var golden []rigPoseAt
	worstForearm, worstStretch, lowest := 0.0, 0.0, 10.0
	for f := 0; f <= 24; f++ {
		at := time.Duration(f) * time.Second / 30
		clip.Pose(at)
		pp.Update()
		// Where the LeftLowerArm joint's motion from rest alone takes a rest point.
		rot := pp.JointRot[lower].Mul(rp.JointRot[lower].Conj())
		for _, v := range forearm {
			r := rs.Verts[v]
			off := math3d.Vec3{X: float32(r[0]) - rp.JointPos[lower].X, Y: float32(r[1]) - rp.JointPos[lower].Y, Z: float32(r[2]) - rp.JointPos[lower].Z}
			want := pp.JointPos[lower].Add(rot.RotateVec3(off))
			got := ps.Verts[v]
			worstForearm = math.Max(worstForearm, math.Sqrt(clitest2.SqDist3(got, [3]float64{float64(want.X), float64(want.Y), float64(want.Z)})))
			lowest = math.Min(lowest, got[1])
		}
		for _, tr := range ps.Tris {
			for e := range 3 {
				a, b := tr[e], tr[(e+1)%3]
				l0 := edge(rs.Verts, a, b)
				if l0 < 1e-4 {
					continue
				}
				r := edge(ps.Verts, a, b) / l0
				worstStretch = math.Max(worstStretch, r)
			}
		}
		if f%6 == 0 {
			pa := rigPoseAt{T: at.Seconds()}
			for _, n := range names {
				p := pp.JointPos[clitest2.JointIndex(t, pp, n)]
				pa.Nodes = append(pa.Nodes, rigPoseNode{Name: n, Pos: [3]float32{p.X + 0, p.Y + 0, p.Z + 0}})
			}
			golden = append(golden, pa)
		}
	}
	if worstForearm > 0.005 {
		t.Errorf("a left forearm vertex strays %.4f m from where LeftLowerArm carries it", worstForearm)
	}
	if lowest > 1.3 {
		t.Errorf("the left forearm stays at y >= %.3f, so the T-pose arm never came down to the knight's", lowest)
	}
	// Dropping a T-pose arm by 80 degrees folds the armpit, and a walk bends the knee; neither may show a stretched triangle.
	if worstStretch > 2 {
		t.Errorf("triangle edges stretch to %.2f times their rest length", worstStretch)
	}
	t.Logf("forearm error %.5f m, largest edge stretch %.3f", worstForearm, worstStretch)

	path := filepath.Join("testdata", "golden", "rig-walk.pose.json")
	if *clitest1.Update {
		data, err := json.Marshal(golden)
		if err != nil {
			t.Fatal(err)
		}
		// One line per frame keeps the file short and its diffs readable.
		data = []byte(strings.ReplaceAll(string(data), `},{"t"`, "},\n{\"t\"") + "\n")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (go test ./internal/cli/... -run %s -update writes it)", err, t.Name())
	}
	var want []rigPoseAt
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	var bad []string
	for i := range min(len(want), len(golden)) {
		for j := range min(len(want[i].Nodes), len(golden[i].Nodes)) {
			g, w := golden[i].Nodes[j], want[i].Nodes[j]
			for k := range 3 {
				if g.Name != w.Name || math.Abs(float64(g.Pos[k]-w.Pos[k])) > clitest1.PoseTol {
					bad = append(bad, fmt.Sprintf("t=%v %s: %v, want %s %v", golden[i].T, g.Name, g.Pos, w.Name, w.Pos))
					break
				}
			}
		}
	}
	if len(want) != len(golden) || len(bad) > 0 {
		t.Errorf("pose differs from %s beyond %g (rerun with -update if intended):\n%s", path, clitest1.PoseTol, strings.Join(bad, "\n"))
	}

	png := filepath.Join(dir, "walk.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", filepath.Join(dir, "walk.scene.yaml"), "-anim", cut, "-t", "0.4", "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d, stderr %s", code, stderr)
	}
	got := clitest1.ReadPNG(t, png)
	pixels := filepath.Join("testdata", "golden", "rig-walk.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(pixels, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, pixels, got, clitest1.PixelTolerance)
}

// zeroGLBWeights zeroes WEIGHTS_0 of every n-th vertex of each primitive of the GLB data, which must store them as floats, as a model with unweighted vertices would.
func zeroGLBWeights(t *testing.T, data []byte, n int) []byte {
	t.Helper()
	data = slices.Clone(data)
	jsonLen := int(binary.LittleEndian.Uint32(data[12:]))
	bin := data[20+jsonLen+8:]
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			BufferView    int `json:"bufferView"`
			ByteOffset    int `json:"byteOffset"`
			ComponentType int `json:"componentType"`
			Count         int `json:"count"`
		} `json:"accessors"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
			ByteStride int `json:"byteStride"`
		} `json:"bufferViews"`
	}
	if err := json.Unmarshal(data[20:20+jsonLen], &doc); err != nil {
		t.Fatal(err)
	}
	zeroed := 0
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			ai, ok := p.Attributes["WEIGHTS_0"]
			if !ok {
				continue
			}
			a := doc.Accessors[ai]
			if a.ComponentType != 5126 {
				t.Fatalf("WEIGHTS_0 has component type %d, want float", a.ComponentType)
			}
			bv := doc.BufferViews[a.BufferView]
			stride := max(bv.ByteStride, 16)
			for v := 0; v < a.Count; v += n {
				clear(bin[bv.ByteOffset+a.ByteOffset+v*stride:][:16])
				zeroed++
			}
		}
	}
	if zeroed == 0 {
		t.Fatal("no WEIGHTS_0 to zero")
	}
	return data
}

// TestRigTurned rigs the humanoid stored Z-up facing -Y, as Blender writes it, with -up +z -front -y: the output stands along +Y facing +Z, with the joints of the upright mesh's rig, and -landmark takes the loaded model's frame.
func TestRigTurned(t *testing.T) {
	dir := t.TempDir()
	_, upright := clitest4.RigModel(t, dir, clitest2.RigHuman)

	src, err := os.Open(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	var b strings.Builder
	sc := bufio.NewScanner(src)
	for sc.Scan() {
		var x, y, z float64
		if n, _ := fmt.Sscanf(sc.Text(), "v %g %g %g", &x, &y, &z); n == 3 {
			// Canonical (x, y, z) stored Z-up facing -Y is (x, -z, y).
			fmt.Fprintf(&b, "v %g %g %g\n", x, -z+0, y)
			continue
		}
		b.WriteString(sc.Text() + "\n")
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	lying := clitest1.WriteTestFile(t, filepath.Join(dir, "lying.obj"), b.String())
	// The left elbow moved up 2 cm, which in the stored frame is +Z.
	_, turned := clitest4.RigModel(t, dir, lying, "-up", "+z", "-front", "-y", "-landmark", "elbow.L=0.45,0,1.46")
	if !turned.Turned {
		t.Error("turned = false")
	}
	was := map[string]autorig.Landmark{}
	for _, l := range upright.Landmarks {
		was[l.Name] = autorig.Landmark{Name: l.Name, Pos: [3]float64(l.Pos)}
	}
	for _, l := range turned.Landmarks {
		p := [3]float64(l.Pos)
		if l.Name == "elbow.L" {
			if l.Source != autorig.Override || math.Sqrt(clitest2.SqDist3(p, [3]float64{0.45, 1.46, 0})) > 1e-6 {
				t.Errorf("elbow.L = %+v, want the override at (0.45, 1.46, 0)", l)
			}
			continue
		}
		if d := math.Sqrt(clitest2.SqDist3(p, was[l.Name].Pos)); d > 2*turned.VoxelSize {
			t.Errorf("%s at %v turned, %v upright (%.3f apart)", l.Name, p, was[l.Name].Pos, d)
		}
	}
}

// TestRigDiagnostics holds what kiln rig refuses and reports: a joint placed off the mesh with -landmark is skin-joint-outside, a mesh already skinned is rig-fit-failed, a bad flag or -body flags that do not go together are a usage error, and on a rigged skin with zeroed weights and with vertices shared by a hand and a foot kiln check's skin checks report skin-vertex-unweighted and skin-weight-bleed.
func TestRigDiagnostics(t *testing.T) {
	dir := t.TempDir()
	out, rr := clitest4.RigModel(t, dir, clitest2.RigHuman, "-landmark", "elbow.L=0.45,1.75,0")
	if !clitest2.HasDiagCode(rr.Diagnostics, diag.CodeSkinJointOutside) {
		t.Errorf("diagnostics = %+v, want skin-joint-outside", rr.Diagnostics)
	}
	code, st, _ := clitest1.RunCapture(t, "rig", out, "-o", filepath.Join(dir, "twice.glb"), "-json")
	var again clitintmask.RigResult
	clitest1.DecodeOne(t, st, &again)
	if code == clicore.ExitOK || !clitest2.HasDiagCode(again.Diagnostics, diag.CodeRigFitFailed) {
		t.Errorf("rigging a skinned model: exit %d, diagnostics %+v", code, again.Diagnostics)
	}
	for _, flags := range [][]string{{"-template", "biped"}, {"-template", "quadruped", "-landmark", "crotch=0,0,0"}, {"-landmark", "nose=0,0,0"}, {"-preview", "x.jpg"}, {"-view", "front"}, {"-up", "+y", "-front", "+y"}, {"-landmark", "elbow=0,0,0"}, {"-voxels", "8"}, {"-orient", "joint"}, {"-body", "-body-front", "f.png"}, {"-body-front", "f.png", "-body-back", "b.png"}, {"-body", "-body-overlay", "ov"}, {"-body", "-template", "quadruped"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rig", clitest2.RigHuman, "-o", filepath.Join(dir, "x.glb")}, flags...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d, want a usage error", flags, code)
		}
	}

	clean, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	sc := clitest2.LoadRestScene(t, clean)
	if ds := scenesubway.SkinCheckDiagnostics(sc); len(ds) != 0 {
		t.Fatalf("clean rig: %+v", ds)
	}
	var hand, foot uint16
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for i, j := range d.Skin.Joints {
			switch j.Name {
			case "LeftHand":
				hand = uint16(i)
			case "RightFoot":
				foot = uint16(i)
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil {
				continue
			}
			for v := range p.Skin.Weights {
				if v%50 == 1 {
					p.Skin.Joints[v] = [4]uint16{hand, foot, 0, 0}
					p.Skin.Weights[v] = math3d.Vec4{X: 0.5, Y: 0.5}
				}
			}
		}
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.glb")
	if err := os.WriteFile(broken, zeroGLBWeights(t, data, 50), 0o644); err != nil {
		t.Fatal(err)
	}
	ds := clitest4.CheckInScene(t, broken)
	for _, c := range []string{diag.CodeSkinVertexUnweighted, diag.CodeSkinWeightBleed} {
		if !clitest2.HasDiagCode(ds, c) {
			t.Errorf("diagnostics = %+v, want %s", ds, c)
		}
	}
	for _, d := range ds {
		if d.Code == diag.CodeSkinWeightBleed && !(strings.Contains(d.Message, "LeftHand") && strings.Contains(d.Message, "RightFoot")) {
			t.Errorf("skin-weight-bleed names other joints: %s", d.Message)
		}
	}
}

// TestRigGoblin sculpts the goblin example's body, writes it as an unskinned OBJ and rigs it: every landmark is detected, the joints land within a few centimetres of the bones the sculpt places by hand, and the face, from the chin that hangs over its short neck to the brow, weighs at least 90% on Head, so the whole face turns with the head; and -chains hair adds no chains to its bald head.
func TestRigGoblin(t *testing.T) {
	if testing.Short() {
		t.Skip("sculpts the goblin")
	}
	dir := t.TempDir()
	sculpt := func(resolution string) string {
		t.Helper()
		obj := filepath.Join(dir, "goblin"+resolution+".obj")
		if code, st, stderr := clitest1.RunCapture(t, "sculpt", filepath.Join("..", "..", "examples", "goblin", "goblin_body.sculpt.yaml"), "-resolution", resolution, "-target-tris", "6000", "-color-texture", "off", "-ao-map", "off", "-orm-map", "off", "-normal-map", "off", "-o", obj, "-json"); code != clicore.ExitOK {
			t.Fatalf("sculpt: exit %d\n%s\n%s", code, st, stderr)
		}
		return obj
	}
	obj := sculpt("64")
	rigged, rr := clitest4.RigModel(t, dir, obj)
	for _, d := range rr.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("diagnostic %+v", d)
		}
	}
	at := map[string]scenecore2.Vec{}
	for _, l := range rr.Landmarks {
		at[l.Name] = l.Pos
		if l.Source != autorig.Detected {
			t.Errorf("%s is %s", l.Name, l.Source)
		}
	}
	// The sculpt's own bones, from goblin_body.sculpt.yaml.
	for _, w := range []struct {
		name    string
		x, y    float64
		tol     float64
		onlyTop bool
	}{
		{"hips", 0, 0.41, 0.03, true},
		{"chest", 0, 0.62, 0.03, true},
		{"neck", 0, 0.70, 0.03, true},
		{"head", 0, 0.76, 0.03, true},
		{"shoulder.L", 0.155, 0.64, 0.05, false},
		{"elbow.L", 0.252, 0.525, 0.05, false},
		{"wrist.L", 0.318, 0.432, 0.08, false},
		{"hip.L", 0.088, 0.37, 0.04, false},
		{"knee.L", 0.088, 0.23, 0.04, true},
		{"ankle.L", 0.088, 0.11, 0.03, true},
	} {
		p := at[w.name]
		d := math.Hypot(p[0]-w.x, p[1]-w.y)
		if w.onlyTop {
			d = math.Abs(p[1] - w.y)
		}
		if d > w.tol {
			t.Errorf("%s at (%.3f, %.3f), want within %g of (%g, %g)", w.name, p[0], p[1], w.tol, w.x, w.y)
		}
	}
	sp, ss := clitest2.OnlySkin(t, clitest2.LoadRestScene(t, rigged))
	head := clitest2.JointIndex(t, sp, "Head")
	face := 0
	for v, p := range ss.Verts {
		// The front of the face from the chin (y = 0.706 to 0.778, z = 0.106), above its underside where it meets the throat, up past the grin (y = 0.785) to the brow, inside the ears.
		if p[2] < 0.1 || math.Abs(p[0]) > 0.06 || p[1] < 0.73 || p[1] > 0.9 {
			continue
		}
		face++
		w := float32(0)
		for k, j := range ss.Joints[v] {
			if int(j) == head {
				w += ss.Weights[v][k]
			}
		}
		if w < 0.9 {
			t.Errorf("face vertex %.3f weighs %.2f on Head", p, w)
		}
	}
	if face < 20 {
		t.Errorf("sampled %d face vertices", face)
	}

	// The goblin is bald: its big ears and the jowls under its chin, outside the skull's core, are not hair, whether or not the chin touches the chest on the grid it was sculpted on.
	for _, resolution := range []string{"58", "64", "80", "96"} {
		bald := obj
		if resolution != "64" {
			bald = sculpt(resolution)
		}
		if _, cr := clitest4.RigModel(t, dir, bald, "-chains", "hair"); len(cr.Chains) != 0 {
			t.Errorf("-chains hair on the bald goblin sculpted at %s fits %+v", resolution, cr.Chains)
		}
	}
}

// TestQuadrupedBonesProfile checks that the quadruped template's bones are NSGo Game's quadruped profile: GuessProfileBoneMap maps every role to the bone of its name, with the same parent, and the tail bones, in order, to the Tail chain.
func TestQuadrupedBonesProfile(t *testing.T) {
	p, _ := anim3d.BuiltinBoneProfile(anim3d.ProfileQuadruped)
	var names []string
	parent := map[string]string{}
	for _, b := range autorig.QuadrupedBones {
		names = append(names, b.Name)
		parent[b.Name] = b.Parent
	}
	bm, missing := anim3d.GuessProfileBoneMap(p, names)
	if len(missing) != 0 {
		t.Errorf("GuessProfileBoneMap left %v unmapped", missing)
	}
	for _, r := range p.Roles {
		if bm.Bones[r.Name] != r.Name || parent[r.Name] != r.Parent {
			t.Errorf("role %s (parent %q) maps to %q, whose parent is %q", r.Name, r.Parent, bm.Bones[r.Name], parent[r.Name])
		}
	}
	if tail := bm.Chains["Tail"]; !slices.Equal(tail, []string{"Tail1", "Tail2", "Tail3"}) {
		t.Errorf("Tail chain %v", tail)
	}
}

// TestRigQuadruped rigs autorig's test dog with the quadruped template and previews its weights: all 26 bones weigh vertices and carry a preview colour, kiln check finds nothing wrong with the skin, the 64x36 side view matches testdata/golden/rig-quadruped-weights.png, and kiln render draws the rigged model with -shading weights.
func TestRigQuadruped(t *testing.T) {
	dir := t.TempDir()
	png := filepath.Join(dir, "weights.png")
	out, rr := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "dog.obj"), "-template", "quadruped", "-preview", png, "-size", "64x36", "-view", "right")
	if len(rr.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v", rr.Diagnostics)
	}
	if rr.Template != "quadruped" || rr.Preview != png || len(rr.Bones) != len(autorig.QuadrupedBones) || len(rr.Landmarks) != len(autorig.QuadrupedLandmarkNames) || rr.MaxInfluences > 4 {
		t.Fatalf("report = %+v", rr)
	}
	colors := map[string]bool{}
	for _, b := range rr.Bones {
		if b.Vertices == 0 || b.Color == "" || colors[b.Color] {
			t.Errorf("bone %s: %d vertices, colour %q", b.Name, b.Vertices, b.Color)
		}
		colors[b.Color] = true
	}
	if ds := clitest4.CheckInScene(t, out); len(ds) != 0 {
		t.Errorf("check: %+v", ds)
	}
	got := clitest1.ReadPNG(t, png)
	pixels := filepath.Join("testdata", "golden", "rig-quadruped-weights.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(pixels, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, pixels, got, clitest1.PixelTolerance)

	if code, _, stderr := clitest1.RunCapture(t, "render", out, "-shading", "weights", "-size", "64x36", "-o", filepath.Join(dir, "render.png")); code != clicore.ExitOK {
		t.Fatalf("render -shading weights: exit %d, stderr %s", code, stderr)
	}
}

// TestRigChains rigs the clothed humanoid with -chains hair,skirt: the report lists eight skirt chains and five hair chains of three joints each, none beside the face, which an OBJ cannot mark, kiln check finds nothing wrong with the skin, though neighbouring skirt chains share the cloth between them, and still reports two feet made to share vertices; spring tracks swing a skirt chain and a hair chain from their roots to their tips; a model with a node named like a chain joint is refused with -chains but rigs without; and neither a skirt missing chains beside the hands nor hair cut away at the sides makes the chains either side of a gap count as bleeding into each other.
func TestRigChains(t *testing.T) {
	dir := t.TempDir()
	clothed := filepath.Join("..", "character", "autorig", "testdata", "clothed.obj")
	out, rr := clitest4.RigModel(t, dir, clothed, "-chains", "hair, skirt")
	if len(rr.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v", rr.Diagnostics)
	}
	count := map[string]int{}
	for _, c := range rr.Chains {
		count[c.Kind]++
		if len(c.Joints) != 3 {
			t.Errorf("chain %+v has %d joints", c, len(c.Joints))
		}
	}
	if count["skirt"] != 8 || count["hair"] != 5 || len(rr.Bones) != len(autorig.HumanoidBones)+3*13+8 || rr.Chains[0].Helper != "Skirt0_root" {
		t.Fatalf("chains %+v, %d bones", rr.Chains, len(rr.Bones))
	}
	if rr.Chains[0].Joints[0] != "Skirt0_0" || rr.Chains[8].Joints[2] != "Hair2_2" {
		t.Errorf("chains %+v, want Skirt0_0 first and Hair2_2 ending the first hair chain", rr.Chains)
	}
	if ds := clitest4.CheckInScene(t, out); len(ds) != 0 {
		t.Errorf("check: %+v", ds)
	}

	sc := clitest2.LoadRestScene(t, out)
	var left, right uint16
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for i, j := range d.Skin.Joints {
			switch j.Name {
			case "LeftFoot":
				left = uint16(i)
			case "RightFoot":
				right = uint16(i)
			}
		}
		for pi := range d.Parts {
			if s := d.Parts[pi].Skin; s != nil {
				for v := range s.Weights {
					if v%50 == 1 {
						s.Joints[v] = [4]uint16{left, right, 0, 0}
						s.Weights[v] = math3d.Vec4{X: 0.5, Y: 0.5}
					}
				}
			}
		}
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.glb")
	if err := os.WriteFile(broken, data, 0o644); err != nil {
		t.Fatal(err)
	}
	bled := false
	for _, d := range clitest4.CheckInScene(t, broken) {
		bled = bled || d.Code == diag.CodeSkinWeightBleed && strings.Contains(d.Message, "LeftFoot") && strings.Contains(d.Message, "RightFoot")
	}
	if !bled {
		t.Error("kiln check does not report the feet sharing vertices beside the skirt chains")
	}

	clitest1.WriteTestFile(t, filepath.Join(dir, "girl.scene.yaml"), fmt.Sprintf("version: 4\nname: Girl\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 4\n        camera:\n          current: true\n      - id: girl\n        model: %q\n", filepath.Base(out)))
	cut := clitest1.WriteTestFile(t, filepath.Join(dir, "swing.cutscene.yaml"), "version: 2\nkind: timeline\nscene: girl.scene.yaml\nlength: 1s\ntracks:\n  - id: skirt\n    kind: spring\n    root: girl/Skirt0_0\n    tip: girl/Skirt0_2\n    spring: {stiffness: 1.5, drag: 0.4, gravity: [0, -1, 0]}\n    clips:\n      - {start: 0s, duration: 1s}\n  - id: hair\n    kind: spring\n    root: girl/Hair2_0\n    tip: girl/Hair2_2\n    spring: {stiffness: 2, drag: 0.5, gravity: [0, -1, 0]}\n    clips:\n      - {start: 0s, duration: 1s}\n")
	code, st, _ := clitest1.RunCapture(t, "check", filepath.Join(dir, "girl.scene.yaml"), "-anim", cut, "-json")
	var checked cliassemble3.CheckResult
	clitest1.DecodeOne(t, st, &checked)
	for _, d := range checked.Diagnostics {
		if d.Severity == diag.Error {
			t.Errorf("spring check: %+v", d)
		}
	}
	if code != clicore.ExitOK {
		t.Errorf("spring check: exit %d", code)
	}

	data, err = os.ReadFile(clothed)
	if err != nil {
		t.Fatal(err)
	}
	clash := clitest1.WriteTestFile(t, filepath.Join(dir, "clash.obj"), "o Skirt0_0\n"+string(data))
	code, st, _ = clitest1.RunCapture(t, "rig", clash, "-chains", "skirt", "-o", filepath.Join(dir, "clash.glb"), "-json")
	var refused clitintmask.RigResult
	clitest1.DecodeOne(t, st, &refused)
	if code == clicore.ExitOK || !slices.ContainsFunc(refused.Diagnostics, func(d diag.Diagnostic) bool {
		return strings.Contains(d.Message, "Skirt0_0") && strings.Contains(d.Message, "rename the node")
	}) {
		t.Errorf("rig -chains skirt with a node named Skirt0_0: exit %d, diagnostics %+v", code, refused.Diagnostics)
	}
	clitest4.RigModel(t, dir, clash)

	// noBleed rigs path with -chains kinds, wants a chain short of the full ring of kind, and wants neither kiln rig nor kiln check to report skin-weight-bleed most often between two chain joints. The layered humanoid's petticoat resting on the thighs still blends a leg with a skirt chain's middle, which is reported.
	chainPair := regexp.MustCompile(`most often (?:m/)?(?:Skirt|Hair)\d+_\d and (?:m/)?(?:Skirt|Hair)\d+_\d \(`)
	noBleed := func(path, kinds, kind string, full int) {
		t.Helper()
		out, rr := clitest4.RigModel(t, dir, path, "-chains", kinds)
		n := 0
		for _, c := range rr.Chains {
			if c.Kind == kind {
				n++
			}
		}
		if n < 2 || n >= full {
			t.Errorf("%s: %d %s chains, want a ring with a gap", filepath.Base(path), n, kind)
		}
		for _, d := range append(rr.Diagnostics, clitest4.CheckInScene(t, out)...) {
			if d.Code == diag.CodeSkinWeightBleed && chainPair.MatchString(d.Message) {
				t.Errorf("%s: %+v", filepath.Base(path), d)
			}
		}
	}
	noBleed(filepath.Join("..", "character", "autorig", "testdata", "layered.obj"), "skirt", "skirt", 8)
	src, err := os.ReadFile(filepath.Join("..", "character", "autorig", "testdata", "clothed.sculpt.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// The clothed humanoid with its side hair cut away, mirrored to both sides, so only the hair at the back hangs.
	backYAML := clitest1.WriteTestFile(t, filepath.Join(dir, "backhair.sculpt.yaml"), string(src)+"  - {group: hair, op: subtract, shape: box, pos: [0.2, 1.3, 0], size: [0.26, 0.6, 0.4]}\n")
	back := filepath.Join(dir, "backhair.obj")
	if code, st, stderr := clitest1.RunCapture(t, "sculpt", backYAML, "-target-tris", "5000", "-color-texture", "off", "-ao-map", "off", "-orm-map", "off", "-normal-map", "off", "-o", back, "-json"); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s\n%s", code, st, stderr)
	}
	noBleed(back, "hair", "hair", 7)
}

// A template outfit can supply the first skirt on a model with no loose cloth of its own.
func TestRigOutfitSkirtChains(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.PlainToonRigSource(t, dir)
	_, static := clitest4.RigModel(t, dir, path, "-body", "-outfit", "skirt")
	if len(static.Chains) != 0 || static.SpringBones != nil {
		t.Fatal("skirt chains must be opt-in")
	}
	rig, r := clitest4.RigModel(t, dir, path, "-body", "-outfit", "skirt", "-chains", "skirt")
	if len(r.Chains) != 8 || r.SpringBones == nil {
		t.Fatalf("got %d skirt chains, springs %t", len(r.Chains), r.SpringBones != nil)
	}
	if r.Body.Joints != len(r.Bones) || r.Body.Joints != static.Body.Joints+32 {
		t.Fatalf("body joints %d, reported bones %d, original %d", r.Body.Joints, len(r.Bones), static.Body.Joints)
	}
	code, run := clitest3.ClipOn(t, rig, "run", "-cadence", "180")
	if code != clicore.ExitOK || run.Springs == nil || run.Springs.Chains != 8 || run.Springs.Swing < .1 || run.Springs.SkirtHits != 0 {
		t.Fatalf("run: %d %s %+v", code, run.Error, run.Springs)
	}
	doc := clitest1.LoadDoc(t, rig)
	rot := clitest1.KeyedNodes(t, doc, "run")
	weighted := map[string]bool{}
	for _, p := range scenetemple.SkinPoses(clitest2.LoadRestScene(t, rig)) {
		for _, s := range p.Surfaces {
			for v, js := range s.Joints {
				for i, j := range js {
					if s.Weights[v][i] > 0 {
						weighted[filepath.Base(p.Joints[j].ID)] = true
					}
				}
			}
		}
	}
	// The front helper lifts with the knees. A stationary rear helper needs no rotation channel.
	if !slices.Contains(rot, "Skirt0_root") {
		t.Fatal("missing thigh lift")
	}
	for _, ch := range r.Chains {
		if !slices.Contains(rot, ch.Joints[0]) || !weighted[ch.Joints[1]] {
			t.Fatalf("missing spring motion or skin weights on %+v", ch)
		}
	}
	checkSkirtRun(t, dir, rig, 30)
}

func checkSkirtRun(t *testing.T, dir, rig string, fps int) {
	t.Helper()
	scPath := clitest1.WriteTestFile(t, filepath.Join(dir, "run.scene.yaml"), fmt.Sprintf("version: 4\nname: Run\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera: {current: true}\n      - id: hero\n        model: %q\n", filepath.Base(rig)))
	cut := clitest1.WriteTestFile(t, filepath.Join(dir, "run.cutscene.yaml"), `version: 2
kind: timeline
scene: run.scene.yaml
length: 667ms
tracks:
  - id: play
    kind: animation
    target: hero
    clips:
      - {start: 0s, duration: 667ms, gltfClip: run}
`)
	code, out, msg := clitest1.RunCapture(t, "check", scPath, "-anim", cut, "-fps", fmt.Sprint(fps), "-anim-contacts", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check: %d %s", code, msg)
	}
	var checked cliassemble3.CheckResult
	clitest1.DecodeOne(t, out, &checked)
	if c := checked.AnimContacts; c == nil || c.Frames != fps*2/3 || len(c.SkinIntersections)+len(c.SkinCollapses) > 0 {
		t.Fatalf("skirt playback: %+v", c)
	}

}

func TestRigDressedJump(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.PlainToonRigSource(t, dir)
	if code, _, _ := clitest1.RunCapture(t, "rig", path, "-compact-fingers"); code != clicore.ExitUsage {
		t.Fatalf("compact fingers without body: %d", code)
	}
	for _, compact := range []bool{false, true} {
		args := []string{"-body", "-outfit", "skirt", "-chains", "skirt"}
		if compact {
			args = append(args, "-compact-fingers")
		}
		rig, r := clitest4.RigModel(t, dir, path, args...)
		if compact {
			for _, p := range scenetemple.SkinPoses(clitest2.LoadRestScene(t, rig)) {
				names := map[string]bool{}
				for _, j := range p.Joints {
					names[filepath.Base(j.ID)] = true
				}
				for _, side := range []string{"Left", "Right"} {
					if !names[side+"ThumbMetacarpal"] || !names[side+"IndexProximal"] || names[side+"ThumbProximal"] || names[side+"IndexDistal"] {
						t.Fatalf("unexpected compact hand: %v", names)
					}
				}
				for _, s := range p.Surfaces {
					for v, js := range s.Joints {
						for i, j := range js {
							if s.Weights[v][i] == 0 {
								continue
							}
							for k, prev := range js[:i] {
								if j == prev && s.Weights[v][k] > 0 {
									t.Fatalf("duplicate influence %d at vertex %d", j, v)
								}
							}
						}
					}
				}
			}
			if r.Body.Joints != 64 || len(r.Bones) != 64 || len(r.Chains) != 8 {
				t.Fatalf("compact: %d joints, %d bones, %d chains", r.Body.Joints, len(r.Bones), len(r.Chains))
			}
			if code, _, msg := clitest1.RunCapture(t, "check", rig, "-max-bones", "64"); code != clicore.ExitOK {
				t.Fatalf("bone budget: %d %s", code, msg)
			}
		}
		code, jump := clitest3.ClipOn(t, rig, "jump", "-fps", "60")
		if code != clicore.ExitOK || jump.Springs == nil || jump.Springs.SkirtHits != 0 || jump.Gait.PlantError > 1e-5 {
			t.Fatalf("jump %d: %s %+v", code, jump.Error, jump.Springs)
		}
		dur := fmt.Sprintf("%gs", jump.Gait.Duration)
		scenePath := clitest1.WriteTestFile(t, filepath.Join(dir, "jump.scene.yaml"), fmt.Sprintf("version: 4\nname: Jump\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera: {current: true}\n      - id: hero\n        model: %q\n", filepath.Base(rig)))
		cut := clitest1.WriteTestFile(t, filepath.Join(dir, "jump.cutscene.yaml"), fmt.Sprintf(`version: 2
kind: timeline
scene: jump.scene.yaml
length: %[1]s
tracks:
  - id: play
    kind: animation
    target: hero
    clips:
      - {start: 0s, duration: %[1]s, gltfClip: jump}
`, dur))
		code, out, msg := clitest1.RunCapture(t, "check", scenePath, "-anim", cut, "-fps", "60", "-anim-contacts", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("check: %d %s", code, msg)
		}
		var checked cliassemble3.CheckResult
		clitest1.DecodeOne(t, out, &checked)
		if c := checked.AnimContacts; c == nil || c.Frames < 60 || len(c.SkinCollapses)+len(c.SkinIntersections) > 0 {
			t.Fatalf("jump playback compact=%t: %+v", compact, c)
		}
	}
}

func TestRigCompactSkirt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join("..", "character", "autorig", "testdata", "clothed.obj")
	if code, _, _ := clitest1.RunCapture(t, "rig", path, "-compact-hair", "-chains", "skirt"); code != clicore.ExitUsage {
		t.Fatalf("compact hair without hair chains: %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rig", path, "-compact-skirt", "-chains", "hair"); code != clicore.ExitUsage {
		t.Fatalf("compact skirt without skirt chains: %d", code)
	}
	// Separate the bob from the body so the skin mask leaves the five hair chains intact.
	sc := clitest2.LoadRestScene(t, path)
	for _, d := range sc.Built.Drawables {
		body := d.Parts[0]
		hair := body
		body.Material.Name, hair.Material.Name = "skin", "hair"
		hair.MeshID++
		hair.MaterialID++
		indices := body.Mesh.Indices
		body.Mesh.Indices, hair.Mesh.Indices = nil, nil
		for tri := range slices.Chunk(indices, 3) {
			dst := &body
			// The sculpt uses a 10 cm inner hair shell around the ellipsoid head.
			p := body.Mesh.Positions[tri[0]]
			if p.Y > 1.29 && (p.X*p.X+p.Z*p.Z > 0.095*0.095 || p.Y > 1.6) {
				dst = &hair
			}
			dst.Mesh.Indices = append(dst.Mesh.Indices, tri...)
		}
		d.Parts[0] = body
		d.Parts = append(d.Parts, hair)
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err = scenefbx.WriteGLBToon(data, map[string]scenefbx.ToonLook{"skin": {Part: "skin", Toon: scenefbx.ToonBands{Bands: 3}}, "hair": {Part: "hair", Toon: scenefbx.ToonBands{Bands: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	bob := filepath.Join(dir, "bob.glb")
	if err := os.WriteFile(bob, data, 0644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source      string
		extra       []string
		hair, bones int
	}{
		{path, nil, 5, len(autorig.HumanoidBones) + 31},
		{bob, []string{"-body", "-compact-fingers", "-outfit", "skirt"}, 7, 69},
		{bob, []string{"-body", "-compact-fingers", "-compact-hair", "-outfit", "skirt"}, 5, 63},
		{clitest4.PlainToonRigSource(t, dir), []string{"-body", "-compact-fingers", "-outfit", "skirt"}, 0, 48},
	} {
		flags := append([]string{"-compact-skirt", "-chains", "hair,skirt"}, tc.extra...)
		rig, r := clitest4.RigModel(t, dir, tc.source, flags...)
		if len(r.Chains) != 4+tc.hair || len(r.Bones) != tc.bones || r.SpringBones == nil {
			t.Fatalf("got %d chains, %d bones, springs %t", len(r.Chains), len(r.Bones), r.SpringBones != nil)
		}
		if tc.bones == 63 {
			if code, _, msg := clitest1.RunCapture(t, "check", rig, "-max-bones", "64"); code != clicore.ExitOK {
				t.Fatalf("compact budget: %s", msg)
			}
		}
		var helpers []string
		for _, ch := range r.Chains {
			if ch.Kind == "skirt" {
				helpers = append(helpers, ch.Helper)
			}
		}
		if !slices.Equal(helpers, []string{"Skirt1_root", "Skirt3_root", "Skirt5_root", "Skirt7_root"}) {
			t.Fatalf("skirt helpers: %v", helpers)
		}
		if ds := clitest4.CheckInScene(t, rig); len(ds) != 0 {
			t.Errorf("check: %+v", ds)
		}
		code, run := clitest3.ClipOn(t, rig, "run", "-fps", "60")
		if code != clicore.ExitOK || run.Springs == nil || run.Springs.Chains != len(r.Chains) || (tc.source == bob && run.Springs.HairHits != 0) || run.Springs.Swing < .1 || run.Springs.SkirtHits != 0 {
			t.Fatalf("run %d: %s %+v", code, run.Error, run.Springs)
		}
		if tc.bones == 63 {
			checkSkirtRun(t, dir, rig, 60)
		}
	}
}

// TestRigBodyKeepSurface rigs a toon model with the template body's skeleton and weights but keeps its own surface: the joints the body adds (UpperChest, fingers, toes) join the skin and the skin's vertices take them, while no drawable, triangle or material is added or removed.
func TestRigBodyKeepSurface(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.PlainToonRigSource(t, dir)
	rigged, base := clitest4.RigModel(t, dir, path)
	plain := filepath.Join(dir, "plain-only.glb")
	if err := os.Rename(rigged, plain); err != nil {
		t.Fatal(err)
	}
	kept, r := clitest4.RigModel(t, dir, path, "-body", "-body-keep-surface")
	if r.Body == nil || r.Body.Added == 0 || r.Body.Reweighted == 0 || r.Body.Quads != 0 || r.Body.Replaced != 0 || len(r.Bones) != len(base.Bones)+r.Body.Added {
		t.Fatalf("body %+v, bones %d from %d", r.Body, len(r.Bones), len(base.Bones))
	}
	tris := func(glb string) (n, parts int) {
		for _, d := range clitest2.LoadRestScene(t, glb).Built.Drawables {
			for _, p := range d.Parts {
				n += len(p.Mesh.Indices) / 3
				parts++
			}
		}
		return
	}
	a, ap := tris(plain)
	if b, bp := tris(kept); a != b || ap != bp {
		t.Fatalf("kept surface has %d triangles in %d parts, the plain rig %d in %d", b, bp, a, ap)
	}
	weighted := map[string]bool{}
	for _, p := range scenetemple.SkinPoses(clitest2.LoadRestScene(t, kept)) {
		for _, s := range p.Surfaces {
			for v, js := range s.Joints {
				for i, j := range js {
					if s.Weights[v][i] > 0 {
						weighted[filepath.Base(p.Joints[j].ID)] = true
					}
				}
			}
		}
	}
	for _, j := range []string{"UpperChest", "LeftIndex", "RightToes"} {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(weighted)), func(name string) bool { return strings.HasPrefix(name, j) }) {
			t.Errorf("no vertex weighs on %s; weighted %v", j, weighted)
		}
	}
	for _, flags := range [][]string{{"-body-keep-surface"}, {"-body", "-body-keep-surface", "-outfit", "skirt"}, {"-body", "-body-keep-surface", "-cloth-from", "mesh"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rig", path, "-o", filepath.Join(dir, "bad.glb")}, flags...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d, want a usage error", flags, code)
		}
	}
}

func TestRigBodyTemplateHands(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.ToonRigSource(t, dir, scenefbx.ToonLook{Part: "skin", Toon: scenefbx.ToonBands{Bands: 3}, Outline: &scenefbx.ToonOutline{Color: "#603020", Width: 1.2}})
	kept, r := clitest4.RigModel(t, dir, path, "-body", "-body-keep-surface", "-body-hands", "template")
	// The hands' outline is scaled by their vertex colours' alpha: none on the weld's loop, thinner on the fingers, whole on the back of the hand.
	var hands0 *scenemodel.Part
	for _, d := range clitest2.LoadRestScene(t, kept).Built.Drawables {
		if d.Node != nil && d.Node.Name == "BodyHands" {
			hands0 = &d.Parts[0]
		}
	}
	if hands0 == nil || hands0.Material.OutlineWidthSource.VertexChannel != scenemodel.ColorChannelA || len(hands0.VertexColors) != len(hands0.Mesh.Positions) {
		t.Fatal("the template hands' outline is not scaled by their vertex colours")
	}
	var none, finger, whole int
	for _, c := range hands0.VertexColors {
		switch {
		case c.W < 0.01:
			none++
		case math.Abs(float64(c.W)-0.7) < 0.01:
			finger++
		case c.W > 0.99:
			whole++
		}
	}
	if none == 0 || finger == 0 || whole == 0 {
		t.Errorf("hand outline widths: %d none, %d at 0.7, %d whole; want none on the weld, the whole width on the palm and 0.7 on the fingers", none, finger, whole)
	}
	if r.Body == nil || r.Body.Hands != 2 || r.Body.Replaced == 0 {
		t.Fatalf("body %+v, want both hands replaced", r.Body)
	}
	hands := map[string]int{}
	for _, p := range scenetemple.SkinPoses(clitest2.LoadRestScene(t, kept)) {
		for _, s := range p.Surfaces {
			if s.Name != "BodyHands" {
				continue
			}
			// The hands meet the wrist without slivers, whose outline hull the toon look turns inside out into dark flecks along the weld.
			for _, tr := range s.Tris {
				a, b, c := s.Verts[tr[0]], s.Verts[tr[1]], s.Verts[tr[2]]
				var ab, ac, bc [3]float64
				for i := range 3 {
					ab[i], ac[i], bc[i] = b[i]-a[i], c[i]-a[i], c[i]-b[i]
				}
				n := [3]float64{ab[1]*ac[2] - ab[2]*ac[1], ab[2]*ac[0] - ab[0]*ac[2], ab[0]*ac[1] - ab[1]*ac[0]}
				l := func(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }
				if long := max(l(ab), l(ac), l(bc)); long > 0 && l(n)/long < 1e-5 {
					t.Errorf("template hands' triangle %v is a sliver %g m thin", tr, l(n)/long)
					break
				}
			}
			for v, js := range s.Joints {
				for i, j := range js {
					if s.Weights[v][i] > 0 {
						hands[filepath.Base(p.Joints[j].ID)]++
					}
				}
			}
		}
	}
	for _, j := range []string{"LeftHand", "RightHand", "LeftIndexDistal", "RightThumbProximal", "LeftLittleIntermediate"} {
		if hands[j] == 0 {
			t.Errorf("no vertex of the template hands weighs on %s; weighted %v", j, hands)
		}
	}
	for _, b := range r.Bones {
		if b.Name == "LeftHand" || b.Name == "RightHand" {
			for _, p := range r.Bones {
				if p.Name == b.Parent && p.Tail != b.Head {
					t.Errorf("%s's tail %v does not end at %s's head %v", p.Name, p.Tail, b.Name, b.Head)
				}
			}
		}
	}
	for _, flags := range [][]string{{"-body", "-body-hands", "template"}, {"-body", "-body-keep-surface", "-body-hands", "mitten"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rig", path, "-o", filepath.Join(dir, "bad.glb")}, flags...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d, want a usage error", flags, code)
		}
	}
}

// TestRigAnimeChibiBody verifies rigging a chibi figure with -body -body-template anime-chibi
// and checks rigcheck -humanoid -strict, check -pbr-ranges, and flag usage errors.
func TestRigAnimeChibiBody(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.ChibiRigSource(t, dir, true)

	for _, flags := range [][]string{{"-body-template", "anime-chibi"}, {"-body", "-body-template", "unknown-body"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rig", path, "-o", filepath.Join(dir, "bad.glb")}, flags...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d, want usage error", flags, code)
		}
	}

	rigged, rr := clitest4.RigModel(t, dir, path, "-body", "-body-template", "anime-chibi")
	if rr.Body == nil || rr.Body.Joints < 52 || rr.MaxInfluences > 4 {
		t.Fatalf("chibi body rig report = %+v (body=%+v)", rr.AutoRigReport, rr.Body)
	}
	// Verify kiln rigcheck -humanoid -strict passes with full humanoid coverage.
	code, out, stderr := clitest1.RunCapture(t, "rigcheck", rigged, "-humanoid", "-strict", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rigcheck -humanoid -strict: exit %d\n%s\n%s", code, out, stderr)
	}
	var rc struct {
		Status           animbvh.RigCheckStatus       `json:"status"`
		Joints           int                          `json:"joints"`
		HumanoidCoverage *animbvh.RigHumanoidCoverage `json:"humanoidCoverage"`
	}
	clitest1.DecodeOne(t, out, &rc)
	if rc.Status != animbvh.RigCheckStatusOK || rc.HumanoidCoverage == nil || rc.HumanoidCoverage.CoreMapped != rc.HumanoidCoverage.CoreTotal {
		t.Errorf("rigcheck = %+v, want status=ok and full core humanoid coverage", rc)
	}
	// Verify kiln check -pbr-ranges passes cleanly.
	code, out, stderr = clitest1.RunCapture(t, "check", rigged, "-pbr-ranges", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check -pbr-ranges: exit %d\n%s\n%s", code, out, stderr)
	}
	var chk clicore.JSONResult
	clitest1.DecodeOne(t, out, &chk)
	if diag.HasErrors(chk.Diagnostics) {
		t.Errorf("check -pbr-ranges diagnostics = %+v", chk.Diagnostics)
	}
}

// TestRigRemapCompactSkeleton exercises kiln rig -remap end-to-end on a chibi VRM + skirt-chain
// rig with facial morph targets, folding it to a compact 13-joint skeleton and verifying
// determinism, rigcheck -strict, and preservation of primitives, materials, and morph targets.
func TestRigRemapCompactSkeleton(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.ChibiRigSource(t, dir, true)
	rigged, _ := clitest4.RigModel(t, dir, path, "-body", "-body-template", "anime-chibi", "-outfit", "skirt", "-chains", "skirt")

	// Add facial morph targets so we confirm -remap preserves them byte-for-byte.
	faced := filepath.Join(dir, "chibi-faced.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rigged, "-add-shapes", "visemes", "-o", faced, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes visemes: exit %d\n%s\n%s", code, st, stderr)
	}

	remapPath := clitest1.WriteTestFile(t, filepath.Join(dir, "kaji13.remap.yaml"), `version: 1
skinName: Kaji13
unmapped: inherit
identityRotation: true
joints:
  - name: coat
    pivotFrom: Hips
    sources: [Hips, Spine]
  - name: head
    parent: coat
    pivotFrom: Head
    sources: [Neck, Head, "Hair*"]
  - name: mantle
    parent: coat
    pivotFrom: Chest
    sources: [Chest, UpperChest, LeftShoulder, RightShoulder]
  - name: armL
    parent: coat
    pivotFrom: LeftUpperArm
    sources: [LeftUpperArm]
  - name: cuffL
    parent: armL
    pivotFrom: LeftLowerArm
    sources: [LeftLowerArm, LeftHand, "Left*Thumb*", "Left*Index*", "Left*Middle*", "Left*Ring*", "Left*Little*"]
  - name: armR
    parent: coat
    pivotFrom: RightUpperArm
    sources: [RightUpperArm]
  - name: cuffR
    parent: armR
    pivotFrom: RightLowerArm
    sources: [RightLowerArm, RightHand, "Right*Thumb*", "Right*Index*", "Right*Middle*", "Right*Ring*", "Right*Little*"]
  - name: legL
    parent: coat
    pivotFrom: LeftUpperLeg
    sources: [LeftUpperLeg]
  - name: bootL
    parent: legL
    pivotFrom: LeftLowerLeg
    sources: [LeftLowerLeg, LeftFoot, LeftToes]
  - name: legR
    parent: coat
    pivotFrom: RightUpperLeg
    sources: [RightUpperLeg]
  - name: bootR
    parent: legR
    pivotFrom: RightLowerLeg
    sources: [RightLowerLeg, RightFoot, RightToes]
  - name: sashL
    parent: coat
    pivotFrom: Skirt1_root
    sources: ["Skirt[0-3]_*"]
  - name: sashR
    parent: coat
    pivotFrom: Skirt5_root
    sources: ["/^Skirt[4-7]_/"]
`)

	// -remap cannot be combined with -map-out.
	if code, _, _ := clitest1.RunCapture(t, "rig", faced, "-remap", remapPath, "-map-out", filepath.Join(dir, "m.yaml"), "-o", filepath.Join(dir, "bad.glb")); code != clicore.ExitUsage {
		t.Errorf("rig -remap -map-out: exit %d, want usage error", code)
	}

	out1 := filepath.Join(dir, "kaji13-a.glb")
	code, st, stderr := clitest1.RunCapture(t, "rig", faced, "-remap", remapPath, "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rig -remap: exit %d\n%s\n%s", code, st, stderr)
	}
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if rr.Remap == nil || rr.Remap.TargetJoints != 13 || rr.Remap.MaxInfluences > 4 || !rr.Remap.IdentityRotation {
		t.Fatalf("remap report = %+v", rr.Remap)
	}

	// Deterministic second run.
	out2 := filepath.Join(dir, "kaji13-b.glb")
	if code, st, stderr := clitest1.RunCapture(t, "rig", faced, "-remap", remapPath, "-o", out2, "-json"); code != clicore.ExitOK {
		t.Fatalf("rig -remap second run: exit %d\n%s\n%s", code, st, stderr)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b1, b2) {
		t.Error("two kiln rig -remap runs differ")
	}

	// Morph targets and multiple materials must survive remapping.
	srcJSON := clitest3.GlbDocJSON(t, faced)
	dstJSON := clitest3.GlbDocJSON(t, out1)
	if len(dstJSON["materials"].([]any)) != len(srcJSON["materials"].([]any)) {
		t.Errorf("materials count changed: got %d, want %d", len(dstJSON["materials"].([]any)), len(srcJSON["materials"].([]any)))
	}
	countMorphs := func(doc map[string]any) int {
		n := 0
		for _, m := range doc["meshes"].([]any) {
			for _, p := range m.(map[string]any)["primitives"].([]any) {
				if ts, ok := p.(map[string]any)["targets"].([]any); ok {
					n += len(ts)
				}
			}
		}
		return n
	}
	if got, want := countMorphs(dstJSON), countMorphs(srcJSON); got == 0 || got != want {
		t.Errorf("morph targets = %d, want %d (>0)", got, want)
	}

	// Validate remapped GLB with kiln rigcheck -strict.
	code, st, stderr = clitest1.RunCapture(t, "rigcheck", out1, "-strict", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rigcheck -strict on remapped GLB: exit %d\n%s\n%s", code, st, stderr)
	}
	var rc struct {
		Status              animbvh.RigCheckStatus  `json:"status"`
		Joints              int                     `json:"joints"`
		MaxActiveInfluences int                     `json:"maxActiveInfluences"`
		Issues              []animbvh.RigCheckIssue `json:"issues"`
	}
	clitest1.DecodeOne(t, st, &rc)
	if rc.Status != animbvh.RigCheckStatusOK || rc.Joints != 13 || rc.MaxActiveInfluences > 4 {
		t.Errorf("rigcheck remapped = %+v, want status=ok, joints=13, maxActiveInfluences<=4", rc)
	}
}

// TestWornSkin holds that kiln check takes the joints a glow in front of a body bends with for right when the scene has that body around them, and for outside its mesh when it has not.
func TestWornSkin(t *testing.T) {
	dir := t.TempDir()
	const bones = "bones:\n- {name: root, head: [0, 0.1, 0], tail: [0, 1, 0]}\n- {name: head, parent: root, head: [0, 1, 0], tail: [0, 1.9, 0]}\n"
	for name, shape := range map[string]string{"body": "a: [0, 0.2, 0], b: [0, 1.8, 0], radius: 0.25", "glow": "a: [0, 0.4, 0.3], b: [0, 1.6, 0.3], radius: 0.05"} {
		in := clitest1.WriteTestFile(t, filepath.Join(dir, name+".sculpt.yaml"), "version: 1\nname: "+name+"\nresolution: 32\n"+bones+"primitives:\n- {shape: capsule, "+shape+"}\n")
		if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, name+".glb")); code != clicore.ExitOK {
			t.Fatalf("sculpt %s: %s%s", name, stdout, stderr)
		}
	}
	const scene = "version: 4\nname: worn\nlayers:\n  - name: main\n    objects:\n      - {id: sun, rotX: -1, light: {kind: directional}}\n      - {id: cam, y: 1, posZ: 5, camera: {fov: 45, current: true}}\n      - {id: glow, model: glow.glb}\n"
	for body, want := range map[string]bool{"": true, "      - {id: body, model: body.glb}\n": false, "      - {id: body, model: body.glb, x: 1}\n": true, "      - {id: twin, model: glow.glb}\n": true} {
		_, stdout, stderr := clitest1.RunCapture(t, "check", clitest1.WriteTestFile(t, filepath.Join(dir, "worn.scene.yaml"), scene+body))
		if got := strings.Contains(stdout, string(diag.CodeSkinJointOutside)); got != want {
			t.Errorf("with %q skin-joint-outside is %v, want %v:\n%s%s", body, got, want, stdout, stderr)
		}
	}
}
