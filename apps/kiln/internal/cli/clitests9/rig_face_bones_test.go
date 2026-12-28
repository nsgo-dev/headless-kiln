package clitests9

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// faceEyeVerts is how many vertices each eye has once loaded, a corner of each triangle apiece as an OBJ without normals loads: a sphere of 12 bands of 16, and an iris cap of 10 triangles.
const faceEyeVerts = 3 * (2*16 + 2*16*10 + 10)

// TestRigFaceBones rigs the plain humanoid given loose eyeballs with -face-bones eyes,jaw,lids: each eye joint lies within 1 mm of its eyeball's centre under Head, every eyeball vertex is bound wholly to its eye, the jaw sits at the given mouth line, the lids are skipped with a warning since no lid skin hugs the eyeballs, and two rigs are the same. kiln vrm maps Jaw and the eyes to its humanoid and aims the eyes by bone, Unity's import settings map them to the avatar's optional slots, and kiln rigik -look-at turns the eyes. Rigging without the flag adds no face joint; adding eyes to that rig afterwards puts them where rigging with them does; and a head without eyeballs has its eyes skipped with a report.
func TestRigFaceBones(t *testing.T) {
	dir := t.TempDir()
	obj := clitest4.FaceHumanOBJ(t, dir)
	out, rr := clitest4.RigModel(t, dir, obj, "-face-bones", "eyes,jaw,lids", "-mouth-line", "y=1.615")
	fb := rr.FaceBones
	if fb == nil || len(fb.Eyes) != 2 || fb.Jaw == nil || fb.Jaw.Mouth != sceneface.MouthGiven || fb.Jaw.MouthY != 1.615 || fb.Jaw.Vertices == 0 {
		t.Fatalf("face bones %+v", fb)
	}
	var skipped []string
	for _, d := range rr.Diagnostics {
		if d.Code == diag.CodeRigFaceBoneSkipped {
			skipped = append(skipped, d.Field)
		}
	}
	if !slices.Equal(skipped, []string{"face-bones.lids"}) || len(fb.Lids) != 0 {
		t.Errorf("skipped %v, lids %+v; want the lids skipped", skipped, fb.Lids)
	}
	for _, name := range []string{"Jaw", "RightEye", "LeftEye"} {
		if !slices.ContainsFunc(rr.Bones, func(b sceneautorig.AutoRigBone) bool { return b.Name == name && b.Parent == "Head" }) {
			t.Errorf("the bones %+v lack %s under Head", rr.Bones, name)
		}
	}
	sc := clitest2.LoadRestScene(t, out)
	pose, surf := clitest2.OnlySkin(t, sc)
	eyes := [2]int{clitest2.JointIndex(t, pose, "RightEye"), clitest2.JointIndex(t, pose, "LeftEye")}
	bound := [2]int{}
	for s, e := range fb.Eyes {
		if e.Vertices != faceEyeVerts || e.Pupil != sceneface.PupilIris {
			t.Errorf("%s binds %d vertices (%s), want %d", e.Joint, e.Vertices, e.Pupil, faceEyeVerts)
		}
		if d := math.Sqrt(clitest2.SqDist3(jointPos(pose, eyes[s]), clitest2.FaceEyes[s])); d > 0.001 {
			t.Errorf("%s is %.2f mm from its eyeball's centre", e.Joint, d*1000)
		}
	}
	for v, p := range surf.Verts {
		for s, c := range clitest2.FaceEyes {
			if d := math.Sqrt(clitest2.SqDist3(p, c)); d > 0.99*clitest2.FaceEyeR && d < 1.035*clitest2.FaceEyeR {
				if int(surf.Joints[v][0]) != eyes[s] || surf.Weights[v][0] != 1 {
					t.Errorf("eyeball vertex %v weighs %v on %v", p, surf.Weights[v], surf.Joints[v])
				}
				bound[s]++
			}
		}
	}
	if bound != [2]int{faceEyeVerts, faceEyeVerts} {
		t.Errorf("found %v eyeball vertices, want %d each", bound, faceEyeVerts)
	}
	again, _ := clitest4.RigModel(t, t.TempDir(), obj, "-face-bones", "eyes,jaw,lids", "-mouth-line", "y=1.615")
	if a, b := clitest3.ReadFile(t, out), clitest3.ReadFile(t, again); !slices.Equal(a, b) {
		t.Error("two rigs with face bones differ")
	}

	// VRM: the humanoid's jaw and eyes, and gaze by bone.
	vrmPath := filepath.Join(dir, "eyes.vrm")
	if code, st, stderr := clitest1.RunCapture(t, "vrm", out, "-o", vrmPath, "-author", "kiln", "-json"); code != clicore.ExitOK {
		t.Fatalf("vrm: exit %d\n%s\n%s", code, st, stderr)
	}
	vd, err := gltf.Load(clitest3.ReadFile(t, vrmPath), nil)
	if err != nil {
		t.Fatal(err)
	}
	var vrm struct {
		Humanoid struct {
			HumanBones map[string]struct{ Node int } `json:"humanBones"`
		} `json:"humanoid"`
		LookAt struct {
			Type  string `json:"type"`
			Outer struct {
				Scale float64 `json:"outputScale"`
			} `json:"rangeMapHorizontalOuter"`
		} `json:"lookAt"`
	}
	if err := json.Unmarshal(vd.Extensions["VRMC_vrm"], &vrm); err != nil {
		t.Fatal(err)
	}
	for bone, node := range map[string]string{"jaw": "Jaw", "leftEye": "LeftEye", "rightEye": "RightEye"} {
		hb, ok := vrm.Humanoid.HumanBones[bone]
		if !ok || vd.Nodes[hb.Node].Name != node {
			t.Errorf("VRM humanoid %s = %+v, want node %s", bone, hb, node)
		}
	}
	if vrm.LookAt.Type != "bone" || vrm.LookAt.Outer.Scale <= 8 {
		t.Errorf("VRM lookAt %+v, want bones turning wider than a face parts template's", vrm.LookAt)
	}

	// A clip to post-process and import: the plain walk.
	if code, r := clitest3.ClipOn(t, out, "walk", "-springs", "off"); code != clicore.ExitOK {
		t.Fatalf("clip walk: exit %d %s", code, r.Error)
	}
	r := clitest4.ImstRun(t, out, "-engine", "unity")
	if r.Import.HumanBones != len(autorig.HumanoidBones)+3 {
		t.Errorf("Unity maps %d humanoid bones, want the %d bones and the jaw and eyes", r.Import.HumanBones, len(autorig.HumanoidBones))
	}
	unity := string(clitest3.ReadFile(t, strings.TrimSuffix(out, ".glb")+".import.unity.yaml"))
	for _, pair := range [][2]string{{"Jaw", "Jaw"}, {"LeftEye", "LeftEye"}, {"RightEye", "RightEye"}} {
		if !strings.Contains(unity, "boneName: "+pair[1]+"\n      humanName: "+pair[0]+"\n") {
			t.Errorf("the Unity avatar does not map %s to %s", pair[0], pair[1])
		}
	}

	looked := filepath.Join(dir, "look.glb")
	code, st, stderr := clitest1.RunCapture(t, "rigik", out, "-look-at", "1,1.7,1", "-lock-feet=false", "-o", looked, "-json")
	var ik clitintmask.RigikResult
	clitest1.DecodeOne(t, st, &ik)
	if code != clicore.ExitOK || ik.RigIKReport == nil || !slices.Equal(ik.EyesAimed, []string{"LeftEye", "RightEye"}) {
		t.Fatalf("rigik -look-at: exit %d %+v\n%s", code, ik.RigIKReport, stderr)
	}
	ld, err := gltf.Load(clitest3.ReadFile(t, looked), nil)
	if err != nil {
		t.Fatal(err)
	}
	turned := false
	for _, a := range ld.Animations {
		for _, ch := range a.Channels {
			if ch.Path == gltf.PathRotation && ld.Nodes[ch.TargetNode].Name == "LeftEye" && len(ch.Values) >= 4 {
				// Looking to the character's left turns the eye about +Y.
				turned = turned || ch.Values[1] > 0.02
			}
		}
	}
	if !turned {
		t.Error("rigik -look-at leaves the left eye unturned")
	}

	plain, pr := clitest4.RigModel(t, t.TempDir(), obj)
	if pr.FaceBones != nil || slices.ContainsFunc(pr.Bones, func(b sceneautorig.AutoRigBone) bool { return b.Name == "Jaw" || strings.HasSuffix(b.Name, "Eye") }) || len(pr.Bones) != len(autorig.HumanoidBones) {
		t.Errorf("rigging without -face-bones adds %+v, %+v", pr.FaceBones, pr.Bones)
	}
	later, lr := clitest4.RigModel(t, t.TempDir(), plain, "-face-bones", "eyes")
	if lr.FaceBones == nil || len(lr.FaceBones.Eyes) != 2 {
		t.Fatalf("eyes on the rigged model: %+v", lr.FaceBones)
	}
	lp, _ := clitest2.OnlySkin(t, clitest2.LoadRestScene(t, later))
	for s, name := range []string{"RightEye", "LeftEye"} {
		if d := math.Sqrt(clitest2.SqDist3(jointPos(lp, clitest2.JointIndex(t, lp, name)), clitest2.FaceEyes[s])); d > 0.001 {
			t.Errorf("%s added to the rigged model is %.2f mm off", name, d*1000)
		}
	}

	_, nr := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman, "-face-bones", "eyes")
	if nr.FaceBones == nil || len(nr.FaceBones.Eyes) != 0 || len(nr.FaceBones.Skipped) != 1 || nr.FaceBones.Skipped[0].Kind != sceneface.FaceBoneEyes {
		t.Errorf("a head without eyeballs: %+v", nr.FaceBones)
	}
	if !slices.ContainsFunc(nr.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeRigFaceBoneSkipped && d.Severity == diag.Warning
	}) {
		t.Errorf("no rig-face-bone-skipped warning in %+v", nr.Diagnostics)
	}
}

// TestRigFaceShapes rigs the humanoid with eyeballs with every kind of face bone and the ARKit and viseme shapes: the brows, cheeks and lips join the eyes and jaw under Head, the lower lip under Jaw, the brows and cheeks weighting skin; the output carries ARKit's 52 shapes and the 15 visemes in order beside its skin; two rigs are the same; and shapes go onto a model rigged before.
func TestRigFaceShapes(t *testing.T) {
	dir := t.TempDir()
	obj := clitest4.FaceHumanOBJ(t, dir)
	flags := []string{"-face-bones", "eyes,jaw,brows,cheeks,lips", "-mouth-line", "y=1.615", "-face-shapes", "arkit,visemes"}
	out, rr := clitest4.RigModel(t, dir, obj, flags...)
	fb := rr.FaceBones
	if fb == nil || len(fb.Eyes) != 2 || fb.Jaw == nil || len(fb.Brows) != 4 || len(fb.Cheeks) != 2 || len(fb.Lips) != 4 {
		t.Fatalf("face bones %+v", fb)
	}
	// The test head is coarse, a few vertices to each feature and none near its mouth line, so a joint may find none in its region; the brows and cheeks weigh some.
	for kind, rs := range map[string][]sceneface.FaceRegion{"brows": fb.Brows, "cheeks": fb.Cheeks, "lips": fb.Lips} {
		n := 0
		for _, r := range rs {
			n += r.Vertices
			parent := "Head"
			if r.Joint == "LowerLip" {
				parent = "Jaw"
			}
			if !slices.ContainsFunc(rr.Bones, func(b sceneautorig.AutoRigBone) bool { return b.Name == r.Joint && b.Parent == parent }) {
				t.Errorf("the bones lack %s under %s", r.Joint, parent)
			}
		}
		if n == 0 && kind != "lips" {
			t.Errorf("the %s %+v weigh no vertex", kind, rs)
		}
	}
	for _, r := range append(slices.Clone(fb.Brows), fb.Cheeks...) {
		if r.From != sceneface.PlacedEyes {
			t.Errorf("%s placed by %s, want by the eyeballs", r.Joint, r.From)
		}
	}
	want := append(slices.Clone(scenecore1.ARKitShapeNames), scenecore1.VisemeShapeNames...)
	if len(rr.Shapes) != len(want) || rr.Face == nil || rr.Face.Front != "+z" {
		t.Fatalf("%d shapes on face %+v, want %d on a face looking along +z", len(rr.Shapes), rr.Face, len(want))
	}
	doc := clitest2.LoadGLBDoc(t, out)
	skinned := false
	for _, m := range doc.Meshes {
		if names := m.TargetNames(); len(names) > 0 && !slices.Equal(names, want) {
			t.Errorf("mesh %s targets %v, want %v", m.Name, names, want)
		}
	}
	for _, n := range doc.Nodes {
		skinned = skinned || (n.Skin >= 0 && n.Mesh >= 0 && len(doc.Meshes[n.Mesh].TargetNames()) == len(want))
	}
	if !skinned {
		t.Error("no skinned mesh carries the shapes")
	}
	again, _ := clitest4.RigModel(t, t.TempDir(), obj, flags...)
	if a, b := clitest3.ReadFile(t, out), clitest3.ReadFile(t, again); !slices.Equal(a, b) {
		t.Error("two rigs with face bones and shapes differ")
	}

	plain, _ := clitest4.RigModel(t, t.TempDir(), obj)
	_, lr := clitest4.RigModel(t, t.TempDir(), plain, "-face-shapes", "arkit")
	if len(lr.Shapes) != 52 || lr.Shapes[17].Name != "jawOpen" || lr.Shapes[17].Vertices == 0 {
		t.Errorf("arkit on the rigged model: %+v", lr.Shapes)
	}
}

// TestFaceShapesOnTemplateHead gives the skinned template of kiln init, whose head sits on its shoulders without a neck, a face and the ARKit shapes with both commands that add them: the eyes and mouth lie on the head bone, from 1.46 m up, on the side the skeleton faces, and kiln shape check finds no shape off the head. On the template's own bare head some shapes move nothing, and both commands and the check warn of them.
func TestFaceShapesOnTemplateHead(t *testing.T) {
	dir := t.TempDir()
	run := func(doc any, args ...string) {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, append(args, "-json")...)
		if doc == nil && code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, st, stderr)
		}
		if doc != nil {
			if err := json.Unmarshal([]byte(st), doc); err != nil {
				t.Fatalf("%v: exit %d: %v\n%s\n%s", args, code, err, st, stderr)
			}
		}
	}
	type shape struct {
		Name     string
		Vertices int
	}
	type result struct {
		Shapes      []shape
		Face        sceneface.FaceLandmarks
		Diagnostics []diag.Diagnostic
	}
	has := func(ds []diag.Diagnostic, code string) bool {
		return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == code })
	}
	run(nil, "init", "-template", "skinned", dir)
	bare := string(clitest3.ReadFile(t, filepath.Join(dir, "rig.sculpt.yaml")))
	// The face is sampled finer than the template so that its nose and lips survive.
	face := strings.Replace(bare, "resolution: 64", "resolution: 160", 1) + `
  - {shape: ellipsoid, pos: [0, 1.6, 0.14], radii: [0.018, 0.03, 0.03], k: 0.012, bone: head}
  - {shape: ellipsoid, pos: [0, 1.545, 0.13], radii: [0.045, 0.008, 0.02], k: 0.006, op: subtract, bone: head}
`
	for _, m := range []struct {
		name, src string
		still     bool
	}{{"face", face, false}, {"bare", bare, true}} {
		src, model := filepath.Join(dir, m.name+".sculpt.yaml"), filepath.Join(dir, m.name+".glb")
		if err := os.WriteFile(src, []byte(m.src), 0o644); err != nil {
			t.Fatal(err)
		}
		run(nil, "sculpt", src, "-o", model)
		for _, cmd := range [][]string{{"mesh", "-add-shapes", "arkit"}, {"rig", "-face-shapes", "arkit"}} {
			out := filepath.Join(dir, m.name+"-"+cmd[0]+".glb")
			var r, c result
			run(&r, append(cmd, "-o", out, model)...)
			if len(r.Shapes) != 52 || r.Face.Front != "+z" || r.Face.Mouth < 1.46 || r.Face.Eyes < r.Face.Mouth || r.Face.Brows > 1.74 || has(r.Diagnostics, diag.CodeShapeOffHead) {
				t.Errorf("%s %s: %d shapes on face %+v, %+v; want 52 on the head", cmd[0], m.name, len(r.Shapes), r.Face, r.Diagnostics)
			}
			still := slices.ContainsFunc(r.Shapes, func(s shape) bool { return s.Vertices == 0 })
			if still != m.still || has(r.Diagnostics, diag.CodeShapeDeltas) != still {
				t.Errorf("%s %s: some shape moves nothing: %v, want %v, with a warning: %+v", cmd[0], m.name, still, m.still, r.Diagnostics)
			}
			run(&c, "shape", "check", out, "-set", "arkit")
			if has(c.Diagnostics, diag.CodeShapeOffHead) || has(c.Diagnostics, diag.CodeShapeDeltas) != still {
				t.Errorf("shape check of %s %s: %+v", cmd[0], m.name, c.Diagnostics)
			}
		}
	}
}

// TestRigFaceBonesUsage refuses face bones and shapes a rig cannot take.
func TestRigFaceBonesUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-face-bones", "nose"},
		{"-face-bones", "lids"},
		{"-face-bones", "eyes", "-template", "quadruped"},
		{"-mouth-line", "y=1.6"},
		{"-face-bones", "jaw", "-mouth-line", "1.6"},
		{"-face-bones", "brows", "-mouth-line", "y=1.6"},
		{"-face-shapes", "vrm"},
		{"-face-shapes", "arkit", "-template", "quadruped"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rig", clitest2.RigHuman}, args...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d, want usage", args, code)
		}
	}
}

// jointPos is joint i's world position in p.
func jointPos(p *scenetemple.SkinPose, i int) [3]float64 {
	j := p.JointPos[i]
	return [3]float64{float64(j.X), float64(j.Y), float64(j.Z)}
}
